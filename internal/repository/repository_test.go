package repository_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/Rubashevskiy/RestLoggerServer/internal/config"
	"github.com/Rubashevskiy/RestLoggerServer/internal/db"
	"github.com/Rubashevskiy/RestLoggerServer/internal/model"
	"github.com/Rubashevskiy/RestLoggerServer/internal/repository"
	"github.com/google/uuid"
	"github.com/ilyakaznacheev/cleanenv"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)


var (
	testRepo *repository.LogRepository
	// Уникальный ID для тестов, чтобы не пересекаться с реальными данными в БД
	testAppID = "test_repo_" + uuid.New().String()[:8]
)

func TestMain(m *testing.M) {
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
	// Инициализация LogRepository
	testRepo, err = repository.NewLogRepository(testPool)
	if err != nil {
		panic(err)
	}
	defer testRepo.Close()
	// Выполняем тесты
	code := m.Run()
	// Очистка тестовых данных
	testPool.Exec(context.Background(), "DELETE FROM logs.app_logs WHERE app_id LIKE $1 || '%'", testAppID)
	// Выход
	os.Exit(code)
}

func TestLogRepository_Save_V1_SimpleInsert(t *testing.T) {
	ctx := context.Background()
	req := model.PushRequest{
		AppID:    testAppID,
		Protocol: 1,
		Payload:  map[string]any{"event": "login", "status": "ok"},
		Metadata: map[string]any{"ip": "127.0.0.1"},
	}

	// Сохраняем дважды. V1 не должен схлопывать записи.
	err := testRepo.Push(ctx, req)
	assert.NoError(t, err)
	err = testRepo.Push(ctx, req)
	assert.NoError(t, err)

	logs, err := testRepo.GetMessages(ctx, model.GetMessagesParams{AppID: testAppID})
	assert.NoError(t, err)
	assert.Len(t, logs, 2, "V1 должен создавать новую запись на каждый вызов")
}

func TestLogRepository_Save_V2_Collapse(t *testing.T) {
	ctx := context.Background()
	appV2 := testAppID + "_v2"
	
	req := model.PushRequest{
		AppID:    appV2,
		Protocol: 2,
		Payload:  map[string]any{"sensor": "temp", "val": 25},
		Metadata: map[string]any{"version": "1.0"},
	}

	// 1. Первая вставка
	err := testRepo.Push(ctx, req)
	require.NoError(t, err)

	// 2. Вторая вставка такого же Payload (должен сработать ON CONFLICT)
	req.Metadata = map[string]any{"version": "1.1"}
	err = testRepo.Push(ctx, req)
	assert.NoError(t, err)

	logs, err := testRepo.GetMessages(ctx, model.GetMessagesParams{AppID: appV2})
	assert.NoError(t, err)
	
	assert.Len(t, logs, 1, "V2 должен схлопывать записи с одинаковым payload")
	assert.Equal(t, int64(2), logs[0].UpdCnt, "Счетчик обновлений должен быть 2")
	assert.Equal(t, "1.1", logs[0].Metadata["version"], "Метаданные должны обновиться")
}

func TestLogRepository_Filters(t *testing.T) {
	ctx := context.Background()
	appFilter := testAppID + "_filter"

	// Подготовка данных
	testRepo.Push(ctx, model.PushRequest{AppID: appFilter, Protocol: 1, Payload: map[string]any{"level": "error"}})
	testRepo.Push(ctx, model.PushRequest{AppID: appFilter, Protocol: 1, Payload: map[string]any{"level": "info"}})

	t.Run("JSONB Filter", func(t *testing.T) {
		params := model.GetMessagesParams{
			AppID:      appFilter,
			JSONFilter: map[string]any{"level": "error"},
		}
		logs, err := testRepo.GetMessages(ctx, params)
		assert.NoError(t, err)
		assert.Len(t, logs, 1)
		assert.Equal(t, "error", logs[0].Payload["level"])
	})

	t.Run("Date Range Filter", func(t *testing.T) {
		from := time.Now().Add(-1 * time.Minute)
		to := time.Now().Add(1 * time.Minute)
		params := model.GetMessagesParams{
			AppID:    appFilter,
			FromDTTM: &from,
			ToDTTM:   &to,
		}
		logs, err := testRepo.GetMessages(ctx, params)
		assert.NoError(t, err)
		assert.GreaterOrEqual(t, len(logs), 2)
	})
}

func TestLogRepository_MarkRead(t *testing.T) {
	ctx := context.Background()
	app := testAppID + "_mark_read"

	// 1. Подготовка данных: вставляем 3 записи
	// 2 с сенсором temp, 1 с humidity
	data := []map[string]any{
		{"sensor": "temp", "val": 20},
		{"sensor": "temp", "val": 22},
		{"sensor": "humidity", "val": 50},
	}

	for _, payload := range data {
		err := testRepo.Push(ctx, model.PushRequest{
			AppID:    app,
			Protocol: 1,
			Payload:  payload,
		})
		require.NoError(t, err)
		time.Sleep(2 * time.Millisecond) // для разницы в UpdatedAt
	}

	// Получаем UUID одной записи для теста по ID
	allLogs, _ := testRepo.GetMessages(ctx, model.GetMessagesParams{AppID: app})
	require.Len(t, allLogs, 3)
	targetUUID := allLogs[0].UUID

	// 2. Тестовые сценарии
	tests := []struct {
		name      string
		params    model.MarkReadParams
		wantUnread int // Сколько должно остаться непрочитанных всего
	}{
		{
			name: "Пометить одну запись по UUID",
			params: model.MarkReadParams{
				AppID:    app,
				UidsList: []uuid.UUID{targetUUID},
			},
			wantUnread: 2,
		},
		{
			name: "Пометить записи по JSON-фильтру (sensor: temp)",
			params: model.MarkReadParams{
				AppID:      app,
				JSONFilter: map[string]any{"sensor": "temp"},
			},
			wantUnread: 0, // Т.к. одну пометили выше, а оставшиеся 2 были 'temp' и 'humidity'
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := testRepo.MarkAsRead(ctx, tt.params)
			assert.NoError(t, err)

			// Проверка: сколько осталось непрочитанных
			unread, err := testRepo.GetMessages(ctx, model.GetMessagesParams{
				AppID:      app,
				OnlyUnread: true,
			})
			assert.NoError(t, err)
			assert.Len(t, unread, tt.wantUnread)
		})
	}
}