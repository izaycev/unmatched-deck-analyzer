// Package config загружает настройки umatch из переменных окружения и файла .env.
//
// Все параметры описаны в .env.example. Переменные окружения имеют приоритет
// над .env, а .env — над значениями по умолчанию.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Version — версия программы; попадает в User-Agent.
const Version = "0.1.0"

// MaxRatePerSec — жёсткий верхний предел скорости запросов, чтобы не нагружать сайт
// даже при ошибке в настройках.
const MaxRatePerSec = 5.0

// Config — все настройки программы.
type Config struct {
	BaseURL          string        // адрес сайта
	UserAgent        string        // User-Agent для HTTP-запросов
	Contact          string        // контакт для User-Agent (необязательно)
	RatePerSec       float64       // запросов в секунду (по умолчанию 1)
	MaxRetries       int           // повторов при ошибках
	HTTPTimeout      time.Duration // таймаут одного запроса
	DataDir          string        // каталог данных
	DatabaseURL      string        // строка подключения PostgreSQL
	DBMaxConns       int           // максимум соединений пула
	DBMinConns       int           // минимум соединений пула
	OfficialDir      string        // дополнения к официальным колодам (data/official)
	OutDir           string        // каталог для отчётов и выгрузок
	LogDir           string        // каталог логов
	LogLevel         string        // debug | info | warn | error
	ChromePath       string        // путь к Chrome/Chromium для recon (пусто — искать автоматически)
	PerPage          int           // колод на странице списка при сборе
	HTTPAddr         string        // адрес для HTTP API (например, ":8080")
	HTTPReadTimeout  time.Duration // таймаут чтения HTTP-запроса
	HTTPWriteTimeout time.Duration // таймаут записи HTTP-ответа
	HTTPIdleTimeout  time.Duration // таймаут неактивности соединения
}

// Default возвращает настройки по умолчанию.
func Default() Config {
	return Config{
		BaseURL:          "https://unmatched.cards",
		UserAgent:        "Unmatched-Deck-Analyzer/" + Version + " (personal Unmatched fan-deck balance analysis; max 1 req/s)",
		RatePerSec:       1.0,
		MaxRetries:       5,
		HTTPTimeout:      120 * time.Second,
		DataDir:          "data",
		DatabaseURL:      "postgres://umatch:umatch@127.0.0.1:5432/umatch?sslmode=disable",
		DBMaxConns:       20,
		DBMinConns:       5,
		OfficialDir:      filepath.Join("data", "official"),
		OutDir:           "out",
		LogDir:           "logs",
		LogLevel:         "info",
		PerPage:          50,
		HTTPAddr:         ":8080",
		HTTPReadTimeout:  10 * time.Second,
		HTTPWriteTimeout: 10 * time.Second,
		HTTPIdleTimeout:  120 * time.Second,
	}
}

// Load читает .env (если файл существует) и переменные окружения UMATCH_*.
func Load(envFile string) (Config, error) {
	if envFile != "" {
		if _, err := os.Stat(envFile); err == nil {
			// godotenv.Load не перезаписывает уже заданные переменные окружения.
			if err := godotenv.Load(envFile); err != nil {
				return Config{}, fmt.Errorf("чтение %s: %w", envFile, err)
			}
		}
	}
	return FromEnv(os.Getenv)
}

// FromEnv собирает конфигурацию из функции чтения переменных (удобно для тестов).
func FromEnv(getenv func(string) string) (Config, error) {
	c := Default()
	var errs []error

	str := func(key string, dst *string) {
		if v := strings.TrimSpace(getenv(key)); v != "" {
			*dst = v
		}
	}
	str("UMATCH_BASE_URL", &c.BaseURL)
	str("UMATCH_USER_AGENT", &c.UserAgent)
	str("UMATCH_CONTACT", &c.Contact)
	str("UMATCH_DATA_DIR", &c.DataDir)
	str("UMATCH_OUT_DIR", &c.OutDir)
	str("UMATCH_LOG_DIR", &c.LogDir)
	str("UMATCH_LOG_LEVEL", &c.LogLevel)
	str("UMATCH_CHROME_PATH", &c.ChromePath)
	str("UMATCH_HTTP_ADDR", &c.HTTPAddr)

	// Пути по умолчанию зависят от каталога данных.
	c.DatabaseURL = "postgres://umatch:umatch@127.0.0.1:5432/umatch?sslmode=disable"
	str("UMATCH_DATABASE_URL", &c.DatabaseURL)

	if v := strings.TrimSpace(getenv("UMATCH_RATE")); v != "" {
		f, err := strconv.ParseFloat(v, 64)
		if err != nil {
			errs = append(errs, fmt.Errorf("UMATCH_RATE: %w", err))
		} else {
			c.RatePerSec = f
		}
	}
	if v := strings.TrimSpace(getenv("UMATCH_MAX_RETRIES")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("UMATCH_MAX_RETRIES: %w", err))
		} else {
			c.MaxRetries = n
		}
	}
	if v := strings.TrimSpace(getenv("UMATCH_PER_PAGE")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("UMATCH_PER_PAGE: %w", err))
		} else {
			c.PerPage = n
		}
	}
	if v := strings.TrimSpace(getenv("UMATCH_DB_MAX_CONNS")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("UMATCH_DB_MAX_CONNS: %w", err))
		} else {
			c.DBMaxConns = n
		}
	}
	if v := strings.TrimSpace(getenv("UMATCH_DB_MIN_CONNS")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("UMATCH_DB_MIN_CONNS: %w", err))
		} else {
			c.DBMinConns = n
		}
	}
	if v := strings.TrimSpace(getenv("UMATCH_HTTP_TIMEOUT")); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("UMATCH_HTTP_TIMEOUT: %w", err))
		} else {
			c.HTTPTimeout = d
		}
	}
	if v := strings.TrimSpace(getenv("UMATCH_HTTP_READ_TIMEOUT")); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("UMATCH_HTTP_READ_TIMEOUT: %w", err))
		} else {
			c.HTTPReadTimeout = d
		}
	}
	if v := strings.TrimSpace(getenv("UMATCH_HTTP_WRITE_TIMEOUT")); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("UMATCH_HTTP_WRITE_TIMEOUT: %w", err))
		} else {
			c.HTTPWriteTimeout = d
		}
	}
	if v := strings.TrimSpace(getenv("UMATCH_HTTP_IDLE_TIMEOUT")); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("UMATCH_HTTP_IDLE_TIMEOUT: %w", err))
		} else {
			c.HTTPIdleTimeout = d
		}
	}

	if err := c.Validate(); err != nil {
		errs = append(errs, err)
	}
	return c, errors.Join(errs...)
}

// Validate проверяет допустимость значений.
func (c Config) Validate() error {
	var errs []error
	if c.DatabaseURL == "" {
		errs = append(errs, fmt.Errorf("UMATCH_DATABASE_URL не задан"))
	}
	if c.DBMaxConns < 1 {
		errs = append(errs, fmt.Errorf("UMATCH_DB_MAX_CONNS должен быть положительным числом"))
	}
	if c.DBMinConns < 0 || c.DBMinConns > c.DBMaxConns {
		errs = append(errs, fmt.Errorf("UMATCH_DB_MIN_CONNS должен быть в диапазоне [0; UMATCH_DB_MAX_CONNS]"))
	}
	if !strings.HasPrefix(c.BaseURL, "http://") && !strings.HasPrefix(c.BaseURL, "https://") {
		errs = append(errs, fmt.Errorf("UMATCH_BASE_URL должен начинаться с http(s)://, получено %q", c.BaseURL))
	}
	if c.RatePerSec <= 0 || c.RatePerSec > MaxRatePerSec {
		errs = append(errs, fmt.Errorf("UMATCH_RATE должен быть в диапазоне (0; %.0f], получено %v", MaxRatePerSec, c.RatePerSec))
	}
	if c.MaxRetries < 0 || c.MaxRetries > 20 {
		errs = append(errs, fmt.Errorf("UMATCH_MAX_RETRIES должен быть в диапазоне [0; 20], получено %d", c.MaxRetries))
	}
	if c.PerPage < 1 || c.PerPage > 200 {
		errs = append(errs, fmt.Errorf("UMATCH_PER_PAGE должен быть в диапазоне [1; 200], получено %d", c.PerPage))
	}
	if c.HTTPTimeout < time.Second {
		errs = append(errs, fmt.Errorf("UMATCH_HTTP_TIMEOUT слишком мал: %v", c.HTTPTimeout))
	}
	if c.HTTPReadTimeout < time.Second {
		errs = append(errs, fmt.Errorf("UMATCH_HTTP_READ_TIMEOUT слишком мал: %v", c.HTTPReadTimeout))
	}
	if c.HTTPWriteTimeout < time.Second {
		errs = append(errs, fmt.Errorf("UMATCH_HTTP_WRITE_TIMEOUT слишком мал: %v", c.HTTPWriteTimeout))
	}
	if c.HTTPIdleTimeout < time.Second {
		errs = append(errs, fmt.Errorf("UMATCH_HTTP_IDLE_TIMEOUT слишком мал: %v", c.HTTPIdleTimeout))
	}
	return errors.Join(errs...)
}

// FullUserAgent — User-Agent с контактом, если он задан.
func (c Config) FullUserAgent() string {
	if c.Contact == "" {
		return c.UserAgent
	}
	return c.UserAgent + " contact: " + c.Contact
}

// TrimmedBaseURL — адрес сайта без завершающего слеша.
func (c Config) TrimmedBaseURL() string {
	return strings.TrimRight(c.BaseURL, "/")
}
