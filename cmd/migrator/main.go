package main

import (
	"flag"
	"log"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/lib/pq"
	"github.com/ilyakaznacheev/cleanenv"
)

//#PG_CONNECTX=postgres://sys_log:04Sys_l0g1086@192.168.1.60/trade_db?sslmode=disable
type MigrConfig struct {
	DSN  string `env:"DSN_MIGR" env-required:"true"`
	Path string `env:"PATH_MIGR" env-required:"true"`
}

func main() {
	var cfg MigrConfig
	if err := cleanenv.ReadConfig("./internal/config/testdata/.env", &cfg); err != nil {
		_ = cleanenv.ReadEnv(&cfg)
	}

	if cfg.DSN == "" || cfg.Path == "" {
		log.Fatal("Config not found")
	}

	// Объявляем все флаги в начале
	command := flag.String("command", "up", "up, down or force")
	version := flag.Int("version", 0, "version to force (used with -command=force)")
	flag.Parse()

	m, err := migrate.New(cfg.Path, cfg.DSN)
	if err != nil {
		log.Fatalf("Ошибка инициализации: %v", err)
	}

	switch *command {
	case "up":
		if err := m.Up(); err != nil && err != migrate.ErrNoChange {
			log.Fatalf("Ошибка Up: %v", err)
		}
		log.Println("Миграции успешно применены")
	case "down":
		if err := m.Down(); err != nil && err != migrate.ErrNoChange {
			log.Fatalf("Ошибка Down: %v", err)
		}
		log.Println("Откат выполнен")
	case "force":
		if err := m.Force(*version); err != nil {
			log.Fatalf("Ошибка Force: %v", err)
		}
		log.Printf("Состояние dirty снято. Установлена версия: %v", *version)
	default:
		log.Fatalf("Неизвестная команда: %s", *command)
	}
}