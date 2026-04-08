package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/Rubashevskiy/RestLoggerServer/internal/config"
	"github.com/Rubashevskiy/RestLoggerServer/internal/db"
	"github.com/Rubashevskiy/RestLoggerServer/internal/handlers"
	"github.com/Rubashevskiy/RestLoggerServer/internal/model"
	"github.com/Rubashevskiy/RestLoggerServer/internal/repository"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/ilyakaznacheev/cleanenv"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	testHandlers *handlers.LogHandler
	testRouter *gin.Engine
	testAppID = "test_handlers__" + uuid.New().String()[:8]
)

// Функция для отправки данных в handler
func performRequest(method, path string, body []byte) (int, []byte) {
    // 1. Создаем рекордер и запрос
    w := httptest.NewRecorder()
    req, _ := http.NewRequest(method, path, bytes.NewBuffer(body))
    // 2. Устанавливаем заголовок
    req.Header.Set("Content-Type", "application/json")
    // 3. Прогоняем запрос через роутер
    testRouter.ServeHTTP(w, req) 
    return w.Code, w.Body.Bytes()
}

// Функция для извлечения логов по фильтру
func GetLogs(data model.GetMessagesParams) ([]model.AppLog, error) {
	byte_data, _ := json.Marshal(data)
	code, resp_byte := performRequest("POST", "/api/log/read", byte_data)
	if code != http.StatusOK {
		return nil, fmt.Errorf("http error %d", code)
	}
	var logs []model.AppLog
	if err := json.Unmarshal(resp_byte, &logs); err != nil {
		return nil, fmt.Errorf("Json data request error %s\n", err.Error())
	}
	return logs, nil
}

func SendLog(data model.PushRequest) (error) {
	byte_data, _ := json.Marshal(data)
	code, _ := performRequest("POST", "/api/log/push", byte_data)
	if code != http.StatusCreated {
		return fmt.Errorf("http error %d", code)
	}
	return nil
}

func SetMarkRead(data model.MarkReadParams) (error) {
	byte_data, _ := json.Marshal(data)
	code, _ := performRequest("POST", "/api/log/confirm", byte_data)
	if code != http.StatusOK {
		return fmt.Errorf("http error %d", code)
	}
	return nil
}


func TestMain(m *testing.M) {
	// Создать подключение
	ctx := context.Background()
	var cfg config.Config
	err := cleanenv.ReadConfig("../config/testdata/.env", &cfg)
	if err != nil {
		panic(err)
	}
	testPool, err := db.NewPool(ctx, cfg)
	if err != nil {
		panic(err)
	}
	// Создаем репозиторий
	testRepo, err := repository.NewLogRepository(testPool)
	if err != nil {
		panic(err)
	}
	defer testRepo.Close()
	// Создаем хандлер
	testHandlers, _ = handlers.NewLogHandler(testRepo)
	// Gin в режим тестирования
	gin.SetMode(gin.TestMode)
	// Создаем Route и связываем с handler
	testRouter = gin.New()
    testRouter.POST("/api/log/push", testHandlers.PushLog)
	testRouter.POST("/api/log/read", testHandlers.GetMessages)
	testRouter.POST("/api/log/confirm", testHandlers.MarkAsRead)
	// Выполняем тесты
	code := m.Run()
	// Очистка тестовых данных
	testPool.Exec(context.Background(), "DELETE FROM logs.app_logs WHERE app_id LIKE $1 || '%'", testAppID)
	// Завершение
	os.Exit(code)
}

func TestHandler_Push_V1_Parallel(t *testing.T) {
	// Тест на вставку n строк по протоколу v1 данные не должны схлопываться (Паралельная вставка)
	App := testAppID + "_parallel_v1X"
	// Количество горутин
    const goroutines = 100
    var wg sync.WaitGroup
    wg.Add(goroutines)
	// Отправка данных
    for i := range goroutines {
        go func(iteration int) {
            defer wg.Done()
			// Подготовка и отпрака данных
			data := model.PushRequest{
				AppID: App, 
				Protocol: 1, 
				Payload:  map[string]any{"sensor": "temp", "val": 25}, 
				Metadata: map[string]any{"version": "1.0", "id": iteration},
			}
			assert.NoError(t, SendLog(data), "Ошибка при вставке данных")
        }(i)
    }
    wg.Wait()
	// Проверка вставленных данных по фильтру
	logs, err := GetLogs(model.GetMessagesParams{AppID: App,})	
	assert.NoError(t, err, "Ошибка получения данных")
	assert.Equal(t, len(logs), goroutines, "Количество логов должна совпадать с числом горутин")
}

func TestHandler_Push_V2_Parallel(t *testing.T) {
	// Тест на вставку n строк по протоколу v2 данные должны схлопываться (Паралельная вставка)
	App := testAppID + "_parallel_v2"
	// Подготовка данных для первой втавки для проверки изменяемости 
	data := model.PushRequest{
		AppID:    App,
		Protocol: 2,
		Payload:  map[string]any{"sensor": "temp", "val": 25},
		Metadata: map[string]any{"version": "1.0", "id": 9999},
	}
	// Отправка данных
	assert.NoError(t, SendLog(data), "Ошибка при вставке данных")
	// Количество вставок и горутин
    const goroutines = 100
    var wg sync.WaitGroup
    wg.Add(goroutines)
	// Вставка данных в паралели по протоколу V2 (Изменения ожидаются только Metadata)
    for i := range goroutines {
        go func(iteration int) {
            defer wg.Done()
			data := model.PushRequest{
				AppID:    App,
				Protocol: 2,
				Payload:  map[string]any{"sensor": "temp", "val": 25},
				Metadata: map[string]any{"version": "1.0", "id": iteration},
			}
			// Отправка данных
			assert.NoError(t, SendLog(data), "Ошибка на итерации %d", iteration)
        }(i)
    }
    wg.Wait()
	// Проверка вставленных данных по фильтру
	logs, err := GetLogs(model.GetMessagesParams{AppID: App,})	
	require.NoError(t, err, "Ошибка получения данных")
	require.Equal(t, len(logs), 1, "Должна быть всего одна запись")
	assert.NotEqual(t, logs[0].Metadata["id"], "9999", "Метаданные должны обновиться")
	assert.Equal(t, logs[0].UpdCnt, int64(goroutines+1), "Количество обновлений должно совпадать")
}

func TestHandler_Filter(t *testing.T) {
	app := testAppID + "_filter"

	// 1. Вставка синтетики
	push := func(sensor string, val int) {
		err := SendLog(model.PushRequest{
			AppID: app, Protocol: 1,
			Payload: map[string]any{"sensor": sensor, "val": val},
			Metadata: map[string]any{"version": "1.0"},
		})
		require.NoError(t, err)
		time.Sleep(2 * time.Millisecond) // Гарантируем разницу в UpdatedAt
	}

	for i := range 12 {
		if i%2 == 0 { push("humidity", 50+i) } else { push("temp", 18+i) }
	}

	// 2. Табличный тест для проверок получения логов
	tests := []struct {
		name(string)
		params model.GetMessagesParams
		wantLen int
	}{
		{"Все записи", model.GetMessagesParams{AppID: app}, 12},
		{"Фильтр temp", model.GetMessagesParams{AppID: app, JSONFilter: map[string]any{"sensor": "temp"}}, 6},
		{"Фильтр temp + Limit", model.GetMessagesParams{AppID: app, JSONFilter: map[string]any{"sensor": "temp"}, Limit: 2}, 2},
		{"Фильтр humidity", model.GetMessagesParams{AppID: app, JSONFilter: map[string]any{"sensor": "humidity"}}, 6},
		{"Фильтр humidity + Limit", model.GetMessagesParams{AppID: app, JSONFilter: map[string]any{"sensor": "humidity"}, Limit: 4}, 4},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logs, err := GetLogs(tt.params)
			assert.NoError(t, err)
			assert.Equal(t, tt.wantLen, len(logs))
		})
	}

	// 2. Табличный тест с проверкой сортировки
	t.Run("Фильтр и сортировка ASC/DESC", func(t *testing.T) {
		cases := []struct {
			name      string
			params    model.GetMessagesParams
			wantLen   int
			checkSort func(t *testing.T, logs []model.AppLog)
		}{
			{
				name:    "По умолчанию DESC (Новые в начале)",
				params:  model.GetMessagesParams{AppID: app, Limit: 2},
				wantLen: 2,
				checkSort: func(t *testing.T, logs []model.AppLog) {
					assert.True(t, logs[0].UpdatedAt.After(logs[1].UpdatedAt), "Первая должна быть новее")
				},
			},
			{
				name:    "Сортировка ASC (Новые в конце)",
				params:  model.GetMessagesParams{AppID: app, SortAsc: true, Limit: 2},
				wantLen: 2,
				checkSort: func(t *testing.T, logs []model.AppLog) {
					assert.True(t, logs[1].UpdatedAt.After(logs[0].UpdatedAt), "Последняя должна быть новее")
				},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				logs, err := GetLogs(tc.params)
				assert.NoError(t, err)
				assert.Len(t, logs, tc.wantLen)
				if tc.checkSort != nil && len(logs) > 1 {
					tc.checkSort(t, logs)
				}
			})
		}
	})
	// 3. Проверка временных интервалов и подтверждения (вынесено отдельно, так как нужна логика)
    t.Run("Пометка прочтения строго в интервале From/To", func(t *testing.T) {
    // Получаем список для определения границ
    	allTemp, _ := GetLogs(model.GetMessagesParams{AppID: app, JSONFilter: map[string]any{"sensor": "temp"}})
    	require.Len(t, allTemp, 6)

    	// Берем 3 записи из середины (например, со 2-й по 4-ю)
    	toDTTM := allTemp[1].UpdatedAt
    	fromDTTM := allTemp[3].UpdatedAt

    	// Вызываем пометку только для этого интервала
    	markParams := model.MarkReadParams{
        	AppID:      app,
        	JSONFilter: map[string]any{"sensor": "temp"},
        	FromDTTM:   &fromDTTM, // Теперь используем оба поля
        	ToDTTM:     &toDTTM,
    	}
    
    	err := SetMarkRead(markParams)
    	assert.NoError(t, err)

    	// Проверяем: если из 6 записей мы пометили 3 в середине, 
    	// то должно остаться ровно 3 непрочитанных (1 новая и 2 самые старые)
    	unread, _ := GetLogs(model.GetMessagesParams{
        	AppID:      app, 
        	JSONFilter: map[string]any{"sensor": "temp"}, 
        	OnlyUnread: true,
    	})
    	assert.Equal(t, 3, len(unread), "Должно остаться 3 непрочитанных (вне интервала)")
  	})
}

