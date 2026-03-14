package db_tests

import (
	"context"
	"os"
	"testing"
	"time"

	models "github.com/Rubashevskiy/RestLoggerServer/internal/models"
	repository "github.com/Rubashevskiy/RestLoggerServer/internal/repository"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)


func setupTestRepo(t *testing.T) (*repository.LogRepository) {
	dsn := os.Getenv("PG_CONNECT")

	pool, err := repository.NewPostgresDB(dsn)
	require.NoError(t, err, "Не удалось подключиться к тестовой БД")

    ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
    defer cancel()
	// Очистка таблицы перед каждым запуском тестов для изоляции
	_, err = pool.Exec(ctx, "TRUNCATE TABLE logs.app_logs RESTART IDENTITY CASCADE")
	require.NoError(t, err)

	repo, err := repository.NewLogRepository(pool)
	require.NoError(t, err)
	return repo
}

func TestLogRepository_AllCases(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	defer repo.Close()

	// 1. Тест сохранения V1 (Без сжатия)
	t.Run("Save_V1_AlwaysNewRow", func(t *testing.T) {
		appID := "v1-app"
		payload := map[string]any{"msg": "hello"}
		
		err := repo.Save(ctx, appID, 1, payload, nil)
		assert.NoError(t, err)
		err = repo.Save(ctx, appID, 1, payload, nil) // Повтор
		assert.NoError(t, err)

		msgs, _ := repo.GetMessages(ctx, models.GetMessagesParams{AppID: appID})

		assert.Equal(t, 2, len(msgs), "V1 не должен схлопывать записи")
	})

	// 2. Тест сохранения V2 (Сжатие/Upsert)
	t.Run("Save_V2_CollapseLogic", func(t *testing.T) {
		appID := "v2-app"
		payload := map[string]any{"event": "click"}
		meta1 := map[string]any{"ver": "1.0"}
		meta2 := map[string]any{"ver": "2.0"}

		repo.Save(ctx, appID, 2, payload, meta1)
		repo.Save(ctx, appID, 2, payload, meta2) // Тот же payload

		msgs, _ := repo.GetMessages(ctx, models.GetMessagesParams{AppID: appID})
		assert.Equal(t, 1, len(msgs), "V2 должен схлопнуть записи")
		assert.Equal(t, int64(2), msgs[0].UpdCnt)
		assert.Equal(t, "2.0", msgs[0].Metadata["ver"])
	})

	// 3. Тест фильтрации JSON (оператор @>)
	t.Run("Filter_JSON_Content", func(t *testing.T) {
		appID := "json-app"
		repo.Save(ctx, appID, 1, map[string]any{"type": "audit", "level": "info"}, nil)
		repo.Save(ctx, appID, 1, map[string]any{"type": "audit", "level": "warn"}, nil)

		params := models.GetMessagesParams{
			AppID:      appID,
			JSONFilter: map[string]any{"level": "warn"},
		}
		msgs, _ := repo.GetMessages(ctx, params)
		assert.Equal(t, 1, len(msgs))
		assert.Equal(t, "warn", msgs[0].Payload["level"])
	})

	// 4. Тест лимита и сортировки
	t.Run("Limit_And_Sort", func(t *testing.T) {
		appID := "sort-app"
		for i := 1; i <= 3; i++ {
			repo.Save(ctx, appID, 1, map[string]any{"idx": i}, nil)
			time.Sleep(10 * time.Millisecond)
		}

		// Последние 2 записи (3 и 2), новые сверху (DESC)
		msgs, _ := repo.GetMessages(ctx, models.GetMessagesParams{AppID: appID, Limit: 2, SortAsc: false})
		assert.Equal(t, 2, len(msgs))
		assert.Equal(t, float64(3), msgs[0].Payload["idx"])
	})

	// 5. Тест MarkAsRead и Unread Filter
	t.Run("MarkAsRead_Lifecycle", func(t *testing.T) {
		appID := "read-app"
		repo.Save(ctx, appID, 1, map[string]any{"id": "x"}, nil)
		repo.Save(ctx, appID, 1, map[string]any{"id": "y"}, nil)

		msgs, _ := repo.GetMessages(ctx, models.GetMessagesParams{AppID: appID})
		idToRead := []uuid.UUID{msgs[0].UUID}

		err := repo.MarkAsRead(ctx, idToRead)
		assert.NoError(t, err)

		unread, _ := repo.GetMessages(ctx, models.GetMessagesParams{AppID: appID, OnlyUnread: true})
		assert.Equal(t, 1, len(unread))
		assert.Equal(t, "x", unread[0].Payload["id"])
	})

	// 6. Тест удаления
	t.Run("Delete_Logs", func(t *testing.T) {
		appID := "del-app"
		repo.Save(ctx, appID, 1, map[string]any{"id": 1}, nil)
		msgs, _ := repo.GetMessages(ctx, models.GetMessagesParams{AppID: appID})
		
		err := repo.DeleteLogs(ctx, []uuid.UUID{msgs[0].UUID})
		assert.NoError(t, err)

		left, _ := repo.GetMessages(ctx, models.GetMessagesParams{AppID: appID})
		assert.Equal(t, 0, len(left))
	})
	// 6. Тест все записи без параметроа
	t.Run("All_Logs", func(t *testing.T) {
		msgs, _ := repo.GetMessages(ctx, models.GetMessagesParams{})
		assert.Equal(t, 10, len(msgs))
	})
}