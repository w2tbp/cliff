// Package config 读取 cliff 的运行配置：环境变量为主，命令行参数由 cli 覆盖。
package config

import (
	"net"
	"os"
	"strconv"
	"time"
)

type Config struct {
	Addr                  string
	DataDir               string
	DatabaseURL           string
	RegistrationOpen      bool
	TransportEncryption   bool
	AuthAttemptsPerWindow int
	SessionTTL            time.Duration
	MaxUploadBytes        int64
}

func FromEnv() Config {
	bind := envOr("CLIFF_BIND_ADDRESS", "127.0.0.1")
	port := envOr("SERVER_PORT", "8080")
	return Config{
		Addr:                  net.JoinHostPort(bind, port),
		DataDir:               envOr("CLIFF_DATA_DIR", "./data"),
		DatabaseURL:           os.Getenv("CLIFF_DATABASE_URL"),
		RegistrationOpen:      envBool("CLIFF_REGISTRATION_OPEN", false),
		TransportEncryption:   envBool("CLIFF_TRANSPORT_ENCRYPTION", true),
		AuthAttemptsPerWindow: 10,
		SessionTTL:            12 * time.Hour,
		MaxUploadBytes:        20 << 20,
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return b
}
