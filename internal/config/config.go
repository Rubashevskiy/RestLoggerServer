package config

import (
	"log"
	"time"
	"github.com/ilyakaznacheev/cleanenv"
)

type Config struct {
	App struct {
		Name    string `env:"APP_NAME" env-default:"LogService"`
		Version string `env:"APP_VERSION" env-default:"1.0.0"`
		Env     string `env:"APP_ENV" env-default:"dev"`
		Port    string `env:"APP_PORT" env-default:":8080"`
	} `yaml:"app"`
	DB struct {
		DSN             string        `env:"DSN_LOG" env-required:"true"`
		MaxConns        int32         `env:"DB_MAX_CONNS" env-default:"10"`
		MinConns        int32         `env:"DB_MIN_CONNS" env-default:"2"`
		MaxConnLifetime time.Duration `env:"DB_MAX_LIFETIME" env-default:"1h"`
		MaxConnIdleTime time.Duration `env:"DB_MAX_IDLE" env-default:"30m"`
		ConnectTimeout  time.Duration `env:"DB_CONNECT_TIMEOUT" env-default:"5s"`
	} `yaml:"db"`
	HTTP struct {
		ReadTimeout  time.Duration `env:"HTTP_READ_TIMEOUT" env-default:"5s"`
		WriteTimeout time.Duration `env:"HTTP_WRITE_TIMEOUT" env-default:"10s"`
		IdleTimeout  time.Duration `env:"HTTP_IDLE_TIMEOUT" env-default:"60s"`
		ShutdownTime time.Duration `env:"HTTP_SHUTDOWN_TIME" env-default:"5s"`
	} `yaml:"http"`
}

func Load() *Config {
	var cfg Config
	// Читаем из .env если он есть, иначе берем из переменных окружения системы
	if err := cleanenv.ReadConfig(".env", &cfg); err != nil {
		// Если файла нет, пробуем прочитать только ENV
		_ = cleanenv.ReadEnv(&cfg)
	}
	// Если DSN пустой (env-required не сработал), завершаем работу
	if cfg.DB.DSN == "" {
		log.Fatal("DSN_LOG is required")
	}
	return &cfg
}