package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	models "github.com/Rubashevskiy/RestLoggerServer/internal/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type LogRepository struct {
	pool *pgxpool.Pool 
}

func NewLogRepository(pool *pgxpool.Pool) (*LogRepository, error) {
	if pool == nil {
		return nil, fmt.Errorf("database connection pool cannot be nil")
	}
	return &LogRepository{pool: pool}, nil
}

// scanLog — инкапсулированный хелпер. 
func scanLog(row pgx.CollectableRow) (models.AppLog, error) {
	var l models.AppLog
	err := row.Scan(
		&l.UUID,
		&l.AppID,
		&l.Payload,
		&l.Metadata,
		&l.UpdatedAt,
		&l.UpdCnt,
		&l.ReadFlg,
		&l.Protocol,
	)
	return l, err
}

// Save — универсальный метод для v1 и v2
func (r *LogRepository) Save(ctx context.Context, appID string, protocol int16, payload, metadata map[string]any) error {
	// Гарантируем, что JSON не будет nil для NOT NULL полей
	if payload == nil { payload = make(map[string]any) }
	if metadata == nil { metadata = make(map[string]any) }

	var query string
	if protocol == 2 {
		// v2: Схлопывание через ON CONFLICT
		query = `
			INSERT INTO logs.app_logs (app_id, payload, metadata, v_protocol, updated_at, upd_cnt, read_flg)
			VALUES ($1, $2, $3, $4, NOW(), 1, false)
			ON CONFLICT (app_id, md5((payload::jsonb)::text), v_protocol) WHERE v_protocol = 2
			DO UPDATE SET 
				metadata = EXCLUDED.metadata,
				updated_at = EXCLUDED.updated_at,
				upd_cnt = logs.app_logs.upd_cnt + 1,
				read_flg = false`
	} else {
		// v1: Простая вставка
		query = `
			INSERT INTO logs.app_logs (app_id, payload, metadata, v_protocol, updated_at, upd_cnt, read_flg)
			VALUES ($1, $2, $3, $4, NOW(), 1, false)`
	}

	_, err := r.pool.Exec(ctx, query, appID, payload, metadata, protocol)
	return err
}

func (r *LogRepository) GetMessages(ctx context.Context, p models.GetMessagesParams) ([]models.AppLog, error) {
    var query strings.Builder
    var args []any
    argID := 1

    // Базовый запрос
    query.WriteString(`SELECT uuid, app_id, payload, metadata, updated_at, upd_cnt, read_flg, v_protocol 
                       FROM logs.app_logs WHERE 1=1`)

	if p.AppID != "" {
		query.WriteString(fmt.Sprintf(" AND app_id = $%d", argID))
		args = append(args, p.AppID); argID++
	}
	if p.OnlyUnread {
		query.WriteString(" AND read_flg = false")
	}
	if len(p.JSONFilter) > 0 {
		fb, _ := json.Marshal(p.JSONFilter)
		query.WriteString(fmt.Sprintf(" AND payload @> $%d", argID))
		args = append(args, fb); argID++
	}
    // По умолчанию ставим DESC (новые сверху), если не указано иное
    sortDir := "DESC"
    if p.SortAsc {
      sortDir = "ASC"
    }

    // Используем явное указание поля updated_at 
    query.WriteString(fmt.Sprintf(" ORDER BY updated_at %s", sortDir))

    // Лимит выдачи
    if p.Limit > 0 {
        query.WriteString(fmt.Sprintf(" LIMIT $%d", argID))
        args = append(args, p.Limit)
    }

    // Выполнение запроса
	rows, err := r.pool.Query(ctx, query.String(), args...)
	if err != nil {
		return nil, err
	}
	
	return pgx.CollectRows(rows, scanLog)
}

// MarkAsRead — массовая пометка о прочтении по списку UUID
func (r *LogRepository) MarkAsRead(ctx context.Context, uuids []uuid.UUID) error {
	query := `UPDATE logs.app_logs SET read_flg = true WHERE uuid = ANY($1)`
	_, err := r.pool.Exec(ctx, query, uuids)
	return err
}

// DeleteLogs — массовое удаление по списку UUID
func (r *LogRepository) DeleteLogs(ctx context.Context, uuids []uuid.UUID) error {
	query := `DELETE FROM logs.app_logs WHERE uuid = ANY($1)`
	_, err := r.pool.Exec(ctx, query, uuids)
	return err
}

// Ping проверяет доступность БД (полезно для Healthcheck эндпоинта)
func (r *LogRepository) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second) // Таймаут на проверку
	defer cancel()
	
	return r.pool.Ping(ctx)
}

// Close корректно завершает работу пула соединений
func (r *LogRepository) Close() {
	if r.pool != nil {
		r.pool.Close()
	}
}