package model

import (
	"time"
	"github.com/google/uuid"
)

// AppLog - Структура лога БД
type AppLog struct {
	UUID      uuid.UUID      `db:"upd_uuid"   json:"uuid"`
	AppID     string         `db:"app_id"     json:"app_id"`
	Payload   map[string]any `db:"payload"    json:"payload"`
	Metadata  map[string]any `db:"metadata"   json:"metadata"`
	UpdatedAt time.Time      `db:"updated_at" json:"updated_at"`
	UpdCnt    int64          `db:"upd_cnt"    json:"upd_cnt"`
	ReadFlg   bool           `db:"read_flg"   json:"read_flg"`
	Protocol  int16          `db:"v_protocol" json:"protocol"`
}

// GetMessagesParams — структура для передачи фильтров из контроллера
type GetMessagesParams struct {
	AppID      string         `json:"app_id" binding:"required"`
	JSONFilter map[string]any `json:"filter"`
	FromDTTM   *time.Time     `json:"from_dttm"` 
	ToDTTM     *time.Time     `json:"to_dttm"`
	OnlyUnread bool           `json:"unread"`
	SortAsc    bool           `json:"sort_asc"`
	Limit      int            `json:"limit" binding:"omitempty,min=1,max=1000"`
}
																		
// Структура Handler для записи лога в БД
type PushRequest struct {
	AppID    string         `json:"app_id"   binding:"required,min=3,max=50"`
	Protocol int16          `json:"protocol" binding:"required,oneof=1 2"`
	Payload  map[string]any `json:"payload"  binding:"required"`
	Metadata map[string]any `json:"metadata"`
}

// Структура для пометки о прочтении (массово или точечно)
type MarkReadParams struct {
	AppID      string         `json:"app_id" binding:"required"`
	UidsList   []uuid.UUID    `json:"uids_list,omitempty"`
	JSONFilter map[string]any `json:"filter,omitempty"`
	FromDTTM   *time.Time     `json:"from_dttm,omitempty"`
	ToDTTM     *time.Time     `json:"to_dttm,omitempty"`
}