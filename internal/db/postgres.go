package db

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Rubashevskiy/RestLoggerServer/internal/config"
)

// NewPool создает пул соединений с PostgreSQL, используя настройки из конфига и контекст
func NewPool(ctx context.Context, cfg config.Config) (*pgxpool.Pool, error) {
	// 1. Парсим строку подключения (DSN)
	pgxCfg, err := pgxpool.ParseConfig(cfg.DB.DSN)
	if err != nil {
		return nil, fmt.Errorf("unable to parse DSN: %w", err)
	}

	// 2. Настраиваем лимиты и таймауты пула из конфига
	// Эти параметры защищают БД от перегрузки и очищают "битые" соединения
	pgxCfg.MaxConns = cfg.DB.MaxConns
	pgxCfg.MinConns = cfg.DB.MinConns
	pgxCfg.MaxConnLifetime = cfg.DB.MaxConnLifetime
	pgxCfg.MaxConnIdleTime = cfg.DB.MaxConnIdleTime
	
	// Таймаут на установку ОДНОГО физического соединения
	pgxCfg.ConnConfig.ConnectTimeout = cfg.DB.ConnectTimeout

	// 3. Создаем пул объектов
	// Используем ctx. Если контекст отменится (например, по таймауту в main), создание пула прервется.
	pool, err := pgxpool.NewWithConfig(ctx, pgxCfg)
	if err != nil {
		return nil, fmt.Errorf("failed to create pool: %w", err)
	}

	// 4. Обязательно проверяем реальную связь с БД (Ping)
	if err := pool.Ping(ctx); err != nil {
		pool.Close() // Закрываем пул, если пинг не прошел
		return nil, fmt.Errorf("database ping failed: %w", err)
	}

	return pool, nil
}