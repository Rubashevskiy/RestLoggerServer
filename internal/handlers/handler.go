package handlers

import (
	"fmt"
	"log"
	"net/http"
	"runtime"
	"time"

	"github.com/Rubashevskiy/RestLoggerServer/internal/model"
	"github.com/Rubashevskiy/RestLoggerServer/internal/repository"
	"github.com/Rubashevskiy/RestLoggerServer/internal/config"
	"github.com/gin-gonic/gin"
)

type LogHandler struct {
	repo *repository.LogRepository
}

func NewLogHandler(repo *repository.LogRepository) (*LogHandler, error) {
	if repo == nil {
		return nil, fmt.Errorf("repository cannot be nil")
	}
	return &LogHandler{repo: repo}, nil
}

// PushLog обрабатывает POST /api/log/push - Вставка записей в базу
func (h *LogHandler) PushLog(c *gin.Context) {
	var input model.PushRequest
	// Быстрый парсинг JSON тела запроса
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid json format: " + err.Error()})
		return
	}
	// Сохранение через репозиторий
	if err := h.repo.Push(c.Request.Context(), input); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save log"})
		return
	}
	c.Status(http.StatusCreated)
}

// GetMessages обрабатывает POST /api/log/read - Получение записей из базу
func (h *LogHandler) GetMessages(c *gin.Context) {
	var params model.GetMessagesParams
	// Быстрый парсинг JSON тела запроса
	if err := c.ShouldBindJSON(&params); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid json format: " + err.Error()})
		return
	}
	// Вызов бизнес-логики выборки
	logs, err := h.repo.GetMessages(c.Request.Context(), params)
	if err != nil {
		log.Printf("ERROR: GetMessages failed: %v\n", err) 
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch logs"})
		return
	}
	c.JSON(http.StatusOK, logs)
}

// MarkAsRead POST /api/log/confirm - Пометка записей о прочтении по UUID 
func (h *LogHandler) MarkAsRead(c *gin.Context) {
	var params model.MarkReadParams
	// Быстрый парсинг JSON тела запроса
	if err := c.ShouldBindJSON(&params); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid json format: " + err.Error()})
		return
	}

	// Вызов бизнес-логики выборки
	err := h.repo.MarkAsRead(c.Request.Context(), params)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch logs"})
		return
	}
	c.Status(http.StatusOK)
}

func (h *LogHandler) HealthCheck(c *gin.Context, start time.Time, engine *gin.Engine, cfg *config.Config) {
    // 1. Считаем Uptime (округляем до секунды для красоты)
    uptime := time.Since(start).Round(time.Second).String()

    // 2. Данные памяти
    var m runtime.MemStats
    runtime.ReadMemStats(&m)

    // 3. Статус БД (прокидываем контекст запроса)
    dbStatus := "OK"
    if err := h.repo.Ping(c.Request.Context()); err != nil {
        dbStatus = "Error: " + err.Error()
    }

    // 4. Описания роутов
    routeDescs := map[string]string{
        "/api/log/push":    "Прием новых логов",
        "/api/log/read":    "Получение логов",
        "/api/log/confirm": "Подтверждение прочтения",
        "/system/healthcheck": "Текущий статус системы",
    }

    // Собираем список роутов динамически
    type Endpoint struct {
        Method      string `json:"method"`
        Path        string `json:"path"`
        Description string `json:"description"`
    }
    
    var endpoints []Endpoint
    for _, r := range engine.Routes() {
        desc, ok := routeDescs[r.Path]
        if !ok { desc = "Нет описания" }
        
        endpoints = append(endpoints, Endpoint{
            Method:      r.Method,
            Path:        r.Path,
            Description: desc,
        })
    }

    // Итоговый JSON
    c.JSON(http.StatusOK, gin.H{
        "app_info": gin.H{
        	"name":    cfg.App.Name,
        	"version": cfg.App.Version,
        	"uptime":  uptime,
        },
        "status": gin.H{
            "database": dbStatus,
        },
        "memory": gin.H{
            "allocated_mb": m.Alloc / 1024 / 1024,
            "heap_objects": m.HeapObjects,
        },
        "endpoints": endpoints,
    })
}