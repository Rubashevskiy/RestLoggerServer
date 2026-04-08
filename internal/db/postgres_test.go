package db_test

import (
	"context"
	"testing"
	"time"

	"github.com/Rubashevskiy/RestLoggerServer/internal/config"
	"github.com/Rubashevskiy/RestLoggerServer/internal/db"
	"github.com/ilyakaznacheev/cleanenv"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)


func TestNewPool(t *testing.T) {
	ctx := context.Background()

	t.Run("1. Пустая строка подключения", func(t *testing.T) {
		cfg := config.Config{} // DSN пустой по умолчанию
		pool, err := db.NewPool(ctx, cfg)
		assert.Nil(t, pool)
		assert.Error(t, err)
	})

	t.Run("2. Некорректный формат строки (ParseConfig error)", func(t *testing.T) {
		cfg := config.Config{}
		cfg.DB.DSN = "postgres://user:pass@/invalid%invalid"
		
		pool, err := db.NewPool(ctx, cfg)
		
		assert.Nil(t, pool)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "unable to parse DSN")
	})

	t.Run("3. База недоступна (Ping error)", func(t *testing.T) {
		// Используем короткий таймаут, чтобы тест не висел долго
		shortCtx, cancel := context.WithTimeout(ctx, 1*time.Second)
		defer cancel()

		cfg := config.Config{}
		cfg.DB.DSN = "postgres://none:none@localhost:9999/none"
		cfg.DB.ConnectTimeout = 1 * time.Second

		pool, err := db.NewPool(shortCtx, cfg)
		
		assert.Nil(t, pool)
		assert.Error(t, err)
	})

	t.Run("4. Успешное подключение", func(t *testing.T) {
		var cfg config.Config
		err := cleanenv.ReadConfig("../config/testdata/.env", &cfg)
		require.NoError(t, err)
		pool, err := db.NewPool(ctx, cfg)
		
		require.NoError(t, err)
		require.NotNil(t, pool)
		defer pool.Close()
				
		err = pool.Ping(ctx)
		assert.NoError(t, err)
	})
}

