package config

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/spf13/viper"
)

type Config struct {
	Server   ServerConfig
	Database DatabaseConfig
	JWT      JWTConfig
}

type ServerConfig struct{ Port int }
type DatabaseConfig struct{ DSN string }
type JWTConfig struct {
	Secret      string
	ExpireHours int `mapstructure:"expire_hours"`
}

var AppConfig Config

func InitConfig() {
	cfg, err := loadConfig("config", ".")
	if err != nil {
		log.Fatal(err)
	}
	AppConfig = cfg
}

func loadConfig(dirs ...string) (Config, error) {
	v := viper.New()
	v.SetDefault("server.port", 8080)
	v.SetDefault("jwt.expire_hours", 24)
	for _, name := range []string{"config.yaml", "config.local.yaml"} {
		for _, dir := range dirs {
			path := filepath.Join(dir, name)
			if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
				continue
			}
			v.SetConfigFile(path)
			if err := v.MergeInConfig(); err != nil {
				return Config{}, errors.New("cannot read or parse " + path)
			}
			break
		}
	}
	for key, env := range map[string]string{
		"database.dsn": "MEETINGNOW_DATABASE_DSN",
		"jwt.secret":   "MEETINGNOW_JWT_SECRET",
		"server.port":  "MEETINGNOW_SERVER_PORT",
	} {
		if value, ok := os.LookupEnv(env); ok {
			v.Set(key, value)
		}
	}
	var cfg Config
	cfg.Database.DSN = strings.TrimSpace(v.GetString("database.dsn"))
	dsn, err := mysql.ParseDSN(cfg.Database.DSN)
	if err != nil || strings.TrimSpace(dsn.DBName) == "" {
		return Config{}, errors.New("MEETINGNOW_DATABASE_DSN must be a MySQL DSN with a database name")
	}
	cfg.Server.Port, err = strconv.Atoi(v.GetString("server.port"))
	if err != nil || cfg.Server.Port < 1 || cfg.Server.Port > 65535 {
		return Config{}, errors.New("MEETINGNOW_SERVER_PORT must be between 1 and 65535")
	}
	cfg.JWT.Secret = v.GetString("jwt.secret")
	cfg.JWT.ExpireHours, err = strconv.Atoi(v.GetString("jwt.expire_hours"))
	if err != nil {
		return Config{}, errors.New("jwt.expire_hours must be an integer")
	}
	return cfg, cfg.JWT.Validate()
}

func (cfg JWTConfig) Validate() error {
	if len(strings.TrimSpace(cfg.Secret)) < 32 {
		return errors.New("MEETINGNOW_JWT_SECRET must contain at least 32 bytes")
	}
	if cfg.ExpireHours <= 0 || cfg.ExpireHours > int((1<<63-1)/time.Hour) {
		return errors.New("jwt.expire_hours must be a positive representable duration in hours")
	}
	return nil
}
