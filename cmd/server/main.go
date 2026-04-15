package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Rubashevskiy/RestLoggerServer/internal/config"
	"github.com/Rubashevskiy/RestLoggerServer/internal/db"
	"github.com/Rubashevskiy/RestLoggerServer/internal/handlers"
	"github.com/Rubashevskiy/RestLoggerServer/internal/repository"
	"github.com/gin-gonic/gin"
)

func main() {
	// 1. Инициализация конфига и времени старта
	cfg := config.Load()
	startTime := time.Now()

	// 2. Настройка режима Gin (debug/release) из конфига
	if cfg.App.Env == "prod" {
		gin.SetMode(gin.ReleaseMode)
	}

	// 3. Базовый контекст для всего приложения (отмена по Ctrl+C)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// 4. Инициализация БД (передаем ctx и весь конфиг)
	// Создаем временный контекст на 10 сек для проверки связи при старте
	initCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	pool, err := db.NewPool(initCtx, *cfg)
	if err != nil {
		log.Fatalf("CRITICAL: database init failed: %v", err)
	}
	defer pool.Close()

	// 5. Инициализация репозитория
	repo, err := repository.NewLogRepository(pool)
	if err != nil {
		log.Fatalf("CRITICAL: repository init failed: %v", err)
	}
	defer repo.Close()

	handler, err := handlers.NewLogHandler(repo)
	if err != nil {
		log.Fatalf("CRITICAL: handler init failed: %v", err)
	}

	//  Настройка роутера
	router := gin.Default()

	// Детальный HealthCheck
	router.GET("/system/healthcheck", func(c *gin.Context) {
		handler.HealthCheck(c, startTime, router, cfg)
	})
	// Push логов в базу
	router.POST("/api/log/push", handler.PushLog)
	// Получение логов из базы
	router.POST("/api/log/read", handler.GetMessages)
	// Пометка о прочтении логов
	router.POST("/api/log/confirm", handler.MarkAsRead)

	// 7. Настройка и запуск сервера
	srv := &http.Server{
		Addr:         cfg.App.Port,
		Handler:      router,
		ReadTimeout:  cfg.HTTP.ReadTimeout,
		WriteTimeout: cfg.HTTP.WriteTimeout,
		IdleTimeout:  cfg.HTTP.IdleTimeout,
	}

	go func() {
		log.Printf("INFO: Starting %s v%s on %s (Mode: %s)", cfg.App.Name, cfg.App.Version, cfg.App.Port, cfg.App.Env)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("FATAL: listen error: %s\n", err)
		}
	}()

	// Graceful Shutdown
	<-ctx.Done()
	log.Println("INFO: Shutting down gracefully...")

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), cfg.HTTP.ShutdownTime)
	defer cancelShutdown()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Fatalf("ERROR: Server forced to shutdown: %v", err)
	}

	log.Println("INFO: Server exited properly")
}