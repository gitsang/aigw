package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server    ServerConfig    `yaml:"server"`
	Database  DatabaseConfig  `yaml:"database"`
	Security  SecurityConfig  `yaml:"security"`
	Health    HealthConfig    `yaml:"health"`
	Gateway   GatewayConfig   `yaml:"gateway"`
	ModelsDev ModelsDevConfig `yaml:"modelsdev"`
	Web       WebConfig       `yaml:"web"`
	LSP       LSPConfig       `yaml:"lsp"`

	LegacyRouting *GatewayConfig `yaml:"routing,omitempty"`
}

type ServerConfig struct {
	Address      string        `yaml:"address"`
	AdminToken   string        `yaml:"admin_token"`
	ReadTimeout  time.Duration `yaml:"read_timeout"`
	WriteTimeout time.Duration `yaml:"write_timeout"`
	IdleTimeout  time.Duration `yaml:"idle_timeout"`
	CORSOrigins  []string      `yaml:"cors_origins"`
}

type DatabaseConfig struct {
	URL      string `yaml:"url"`
	MaxConns int32  `yaml:"max_conns"`
	MinConns int32  `yaml:"min_conns"`
	Migrate  bool   `yaml:"migrate"`
}

type SecurityConfig struct {
	EncryptionKey string `yaml:"encryption_key"`
}

type HealthConfig struct {
	Interval    time.Duration `yaml:"interval"`
	Timeout     time.Duration `yaml:"timeout"`
	Concurrency int           `yaml:"concurrency"`
}

type GatewayConfig struct {
	RequestTimeout time.Duration `yaml:"request_timeout"`
	MaxBodyBytes   int64         `yaml:"max_body_bytes"`
}

type WebConfig struct {
	Dir string `yaml:"dir"`
}

type LSPConfig struct {
	CELBinary string `yaml:"cel_binary"`
}

type ModelsDevConfig struct {
	URL string        `yaml:"url"`
	TTL time.Duration `yaml:"ttl"`
}

func Default() Config {
	return Config{
		Server: ServerConfig{
			Address:      ":8080",
			AdminToken:   "change-me",
			ReadTimeout:  30 * time.Second,
			WriteTimeout: 0,
			IdleTimeout:  120 * time.Second,
			CORSOrigins:  []string{"http://localhost:5173", "http://localhost:8080"},
		},
		Database: DatabaseConfig{
			URL:      "postgres://aigw:aigw@localhost:5432/aigw?sslmode=disable",
			MaxConns: 20,
			MinConns: 2,
			Migrate:  true,
		},
		Security: SecurityConfig{EncryptionKey: "aigw-development-key-change-me"},
		Health:   HealthConfig{Interval: time.Minute, Timeout: 10 * time.Second, Concurrency: 8},
		Gateway: GatewayConfig{
			// 0 means "no gateway-wide deadline": the provider's timeout_ms is the
			// only limit on an upstream call.
			RequestTimeout: 0,
			MaxBodyBytes:   32 << 20,
		},
		ModelsDev: ModelsDevConfig{
			URL: "https://models.dev/api.json",
			TTL: 6 * time.Hour,
		},
		Web: WebConfig{Dir: "./web/build"},
		LSP: LSPConfig{CELBinary: "cells"},
	}
}

func Load(path string) (Config, error) {
	cfg := Default()
	if path != "" {
		b, err := os.ReadFile(path)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				return cfg, fmt.Errorf("read config: %w", err)
			}
		} else {
			var keys map[string]any
			if err := yaml.Unmarshal(b, &keys); err != nil {
				return cfg, fmt.Errorf("parse config: %w", err)
			}
			if err := yaml.Unmarshal(b, &cfg); err != nil {
				return cfg, fmt.Errorf("parse config: %w", err)
			}
			_, hasGateway := keys["gateway"]
			if !hasGateway && cfg.LegacyRouting != nil {
				if cfg.LegacyRouting.RequestTimeout > 0 {
					cfg.Gateway.RequestTimeout = cfg.LegacyRouting.RequestTimeout
				}
				if cfg.LegacyRouting.MaxBodyBytes > 0 {
					cfg.Gateway.MaxBodyBytes = cfg.LegacyRouting.MaxBodyBytes
				}
			}
		}
	}
	applyEnv(&cfg)
	if cfg.Server.Address == "" {
		return cfg, errors.New("server.address must not be empty")
	}
	if cfg.Database.URL == "" {
		return cfg, errors.New("database.url must not be empty")
	}
	if cfg.Health.Interval <= 0 {
		return cfg, errors.New("health.interval must be positive")
	}
	if cfg.Health.Timeout <= 0 {
		cfg.Health.Timeout = 10 * time.Second
	}
	if cfg.Health.Concurrency <= 0 {
		cfg.Health.Concurrency = 8
	}
	if cfg.Gateway.MaxBodyBytes <= 0 {
		cfg.Gateway.MaxBodyBytes = 32 << 20
	}
	if cfg.ModelsDev.TTL <= 0 {
		cfg.ModelsDev.TTL = 6 * time.Hour
	}
	return cfg, nil
}

func applyEnv(cfg *Config) {
	setString := func(key string, dst *string) {
		if v, ok := os.LookupEnv(key); ok {
			*dst = v
		}
	}
	setDuration := func(key string, dst *time.Duration) {
		if v, ok := os.LookupEnv(key); ok {
			if d, err := time.ParseDuration(v); err == nil {
				*dst = d
			}
		}
	}
	setInt := func(key string, dst *int) {
		if v, ok := os.LookupEnv(key); ok {
			if n, err := strconv.Atoi(v); err == nil {
				*dst = n
			}
		}
	}
	setString("AIGW_SERVER_ADDRESS", &cfg.Server.Address)
	setString("AIGW_ADMIN_TOKEN", &cfg.Server.AdminToken)
	setString("AIGW_DATABASE_URL", &cfg.Database.URL)
	setString("AIGW_ENCRYPTION_KEY", &cfg.Security.EncryptionKey)
	setString("AIGW_WEB_DIR", &cfg.Web.Dir)
	setDuration("AIGW_HEALTH_INTERVAL", &cfg.Health.Interval)
	setDuration("AIGW_HEALTH_TIMEOUT", &cfg.Health.Timeout)
	setInt("AIGW_HEALTH_CONCURRENCY", &cfg.Health.Concurrency)
	setDuration("AIGW_REQUEST_TIMEOUT", &cfg.Gateway.RequestTimeout)
	setString("AIGW_MODELSDEV_URL", &cfg.ModelsDev.URL)
	setString("AIGW_LSP_CEL_BINARY", &cfg.LSP.CELBinary)
	setDuration("AIGW_MODELSDEV_TTL", &cfg.ModelsDev.TTL)
	if v, ok := os.LookupEnv("AIGW_CORS_ORIGINS"); ok {
		var origins []string
		for _, p := range strings.Split(v, ",") {
			if p = strings.TrimSpace(p); p != "" {
				origins = append(origins, p)
			}
		}
		cfg.Server.CORSOrigins = origins
	}
}
