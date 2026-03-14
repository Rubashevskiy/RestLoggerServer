package models

import (
	"time"
	"github.com/google/uuid"
)

type AppLog struct {
	UUID            uuid.UUID      `db:"uuid"`
	AppID           string         `db:"app_id"`
	Payload         map[string]any `db:"payload"`    // jsonb -> map
	Metadata        map[string]any `db:"metadata"`   // jsonb -> map
	UpdatedAt       time.Time      `db:"updated_at"`
	UpdCnt          int64          `db:"upd_cnt"`
	ReadFlg         bool           `db:"read_flg"`
	Protocol        int16          `db:"v_protocol"`
}

// GetMessagesParams — структура для передачи фильтров из контроллера
type GetMessagesParams struct {
	AppID      string         `json:"app_id"`
	OnlyUnread bool           `json:"unread"`
	JSONFilter map[string]any `json:"filter"`
	SortAsc    bool           `json:"sort_asc"`
	Limit      int            `json:"limit"`
}