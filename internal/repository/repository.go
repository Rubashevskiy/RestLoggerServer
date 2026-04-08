package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Rubashevskiy/RestLoggerServer/internal/model"
)

type LogRepository struct {
	pool *pgxpool.Pool 
}

func NewLogRepository(pool *pgxpool.Pool) (*LogRepository, error) {
	if pool == nil {
		return nil, fmt.Errorf("db pool empty")
	}
	return &LogRepository{pool: pool}, nil
}


// Save — универсальный метод для v1 и v2
func (r *LogRepository) Push(ctx context.Context, data model.PushRequest) error {
	// Гарантируем, что JSON не будет nil для NOT NULL полей
	if data.Payload == nil { data.Payload = make(map[string]any) }
	if data.Metadata == nil { data.Metadata = make(map[string]any) }

	var query string
	if data.Protocol == 2 {
		// v2: Схлопывание через ON CONFLICT
		query = `
    		INSERT INTO logs.app_logs (app_id, payload, metadata, v_protocol, updated_at, upd_cnt, read_flg)
    		VALUES ($1, $2, $3, $4, NOW(), 1, false)
    		ON CONFLICT (app_id, md5(payload::text)) 
    		WHERE v_protocol = 2
    		DO UPDATE SET 
				upd_uuid = gen_random_uuid(),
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

	_, err := r.pool.Exec(ctx, query, data.AppID, data.Payload, data.Metadata, data.Protocol)
	if err != nil {
		fmt.Println(err.Error())
	}
	return err
}

func (r *LogRepository) GetMessages(ctx context.Context, p model.GetMessagesParams) ([]model.AppLog, error) {
    var query strings.Builder
    var args []any
    
    // 1. Базовый запрос
    query.WriteString(`
        SELECT upd_uuid, app_id, payload, metadata, updated_at, upd_cnt, read_flg, v_protocol 
        FROM logs.app_logs 
        WHERE app_id = $1`)
    
    args = append(args, p.AppID)
    argID := 2 // Начинаем со 2, так как $1 — это AppID

    // 2. Фильтр прочитанных
    if p.OnlyUnread {
        query.WriteString(" AND read_flg = false")
    }

    // 3. JSONB Filter (оператор @> очень эффективен с GIN-индексом)
    if len(p.JSONFilter) > 0 {
        fb, err := json.Marshal(p.JSONFilter)
        if err == nil {
            query.WriteString(fmt.Sprintf(" AND payload @> $%d", argID))
            args = append(args, fb)
            argID++
        }
    }

    // 4. Временные интервалы (работаем с указателями из структуры)
    if p.FromDTTM != nil && !p.FromDTTM.IsZero() {
        query.WriteString(fmt.Sprintf(" AND updated_at >= $%d", argID))
        args = append(args, *p.FromDTTM)
        argID++
    }
    if p.ToDTTM != nil && !p.ToDTTM.IsZero() {
        query.WriteString(fmt.Sprintf(" AND updated_at <= $%d", argID))
        args = append(args, *p.ToDTTM)
        argID++
    }

    // 5. Сортировка
    sortDir := "DESC"
    if p.SortAsc {
        sortDir = "ASC"
    }
    query.WriteString(fmt.Sprintf(" ORDER BY updated_at %s", sortDir))

    // 6. Лимит (защита от перегрузки)
    limit := 100 // Дефолт
    if p.Limit > 0 {
        limit = p.Limit
    }
    query.WriteString(fmt.Sprintf(" LIMIT $%d", argID))
    args = append(args, limit)

    // 7. Выполнение
    rows, err := r.pool.Query(ctx, query.String(), args...)
    if err != nil {
        return nil, fmt.Errorf("query execution: %w", err)
    }
    // pgx.CollectRows сам закроет rows и вернет [] если данных нет
    return pgx.CollectRows(rows, pgx.RowToStructByName[model.AppLog])
}

// MarkAsRead — массовая пометка о прочтении
func (r *LogRepository) MarkAsRead(ctx context.Context, p model.MarkReadParams) error {
	// Если не передано ни одного фильтра (кроме AppID), 
	// лучше прервать операцию, чтобы случайно не пометить прочитанным ВЕСЬ AppID.
	if len(p.UidsList) == 0 && len(p.JSONFilter) == 0 && p.FromDTTM == nil && p.ToDTTM == nil {
		return fmt.Errorf("no filters provided for MarkAsRead")
	}

	var query strings.Builder
	var args []any

	// 1. Базовый запрос
	// Обновляем флаг и дату изменения. 
	// WHERE 1=1 убираем, так как app_id у нас всегда первый ($1)
	query.WriteString(`
		UPDATE logs.app_logs 
		SET read_flg = true, 
		    updated_at = NOW(), 
		    upd_cnt = upd_cnt + 1 
		WHERE app_id = $1`)
	
	args = append(args, p.AppID)
	argID := 2

	// 2. Фильтр по списку UUID
	// pgx отлично понимает слайс uuid.UUID как массив Postgres
	if len(p.UidsList) > 0 {
		query.WriteString(fmt.Sprintf(" AND upd_uuid = ANY($%d)", argID))
		args = append(args, p.UidsList)
		argID++
	}

	// 3. JSONB Filter
	if len(p.JSONFilter) > 0 {
		fb, err := json.Marshal(p.JSONFilter)
		if err == nil {
			query.WriteString(fmt.Sprintf(" AND payload @> $%d", argID))
			args = append(args, fb)
			argID++
		}
	}

	// 4. Временные интервалы (работаем с указателями *time.Time)
	if p.FromDTTM != nil && !p.FromDTTM.IsZero() {
		query.WriteString(fmt.Sprintf(" AND updated_at >= $%d", argID))
		args = append(args, *p.FromDTTM)
		argID++
	}

	if p.ToDTTM != nil && !p.ToDTTM.IsZero() {
		query.WriteString(fmt.Sprintf(" AND updated_at <= $%d", argID))
		args = append(args, *p.ToDTTM)
		argID++
	}

	// 5. Выполнение
	_, err := r.pool.Exec(ctx, query.String(), args...)
	if err != nil {
		return fmt.Errorf("execute update: %w", err)
	}
	return nil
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