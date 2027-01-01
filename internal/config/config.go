package config

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/caarlos0/env/v8"
	"github.com/go-sql-driver/mysql"
	"github.com/pelletier/go-toml/v2"
	"github.com/samber/do/v2"
	"github.com/subosito/gotenv"
	"golang.org/x/sync/errgroup"
	"gorm.io/gorm"
)

const envPrefix = "STOCKNEST_"

type Config struct {
	Admin    Endpoint `toml:"admin" envPrefix:"ADMIN_"`
	Server   Server   `toml:"server" envPrefix:"SERVER_"`
	Web      Web      `toml:"web" envPrefix:"WEB_"`
	Log      Log      `toml:"log" envPrefix:"LOG_"`
	Auth     Auth     `toml:"auth" envPrefix:"AUTH_"`
	Database Database `toml:"database" envPrefix:"DATABASE_"`
	Market   Market   `toml:"market" envPrefix:"MARKET_"`
}

type Market struct {
	MonitorAdmins      []string `toml:"monitor_admins" env:"MONITOR_ADMINS"`
	DelayMinutes       int      `toml:"delay_minutes" env:"DELAY_MINUTES"`
	StaleMinutes       int      `toml:"stale_minutes" env:"STALE_MINUTES"`
	MinuteSync         bool     `toml:"minute_sync" env:"MINUTE_SYNC"`
	FutuAPIKey         string   `toml:"futu_api_key" env:"FUTU_API_KEY" json:"-"`
	FutuPrivateKey     string   `toml:"futu_private_key" env:"FUTU_PRIVATE_KEY" json:"-"`
	FutuPrivateKeyFile string   `toml:"futu_private_key_file" env:"FUTU_PRIVATE_KEY_FILE" json:"-"`
}

// Init 依赖注册
func (c Config) Init(i do.Injector) {
	do.ProvideValue(i, c)

	logger, _ := do.Invoke[*slog.Logger](i)
	dbClient, _ := NewDatabaseClient(c.Database, logger, c.Log.SlowThresholdDuration)
	do.Provide(i, func(i do.Injector) (*DatabaseClient, error) {
		return dbClient, nil
	})
	do.Provide(i, func(i do.Injector) (*gorm.DB, error) {
		return dbClient.DB, nil
	})

	// do.Provide(i, NewCacheClient)
	// do.Provide(i, NewRedis)
}

// CheckReady 检查数据库、Redis连接
func (c Config) CheckReady(i do.Injector) error {
	group, ctx := errgroup.WithContext(context.Background())
	group.Go(func() error {
		return checkDatabaseReady(ctx, i)
	})
	// group.Go(func() error {
	// 	return checkRedisReady(ctx, i)
	// 	return nil
	// })
	return group.Wait()
}

// Endpoint configures the listening address of an HTTP service.
type Endpoint struct {
	Host string `toml:"host" env:"HOST"`
	Port int    `toml:"port" env:"PORT"`
}

func (e Endpoint) Addr() string {
	return net.JoinHostPort(e.Host, strconv.Itoa(e.Port))
}

type Server struct {
	Shutdown        string        `toml:"shutdown_timeout" env:"SHUTDOWN_TIMEOUT"`
	ShutdownTimeout time.Duration `toml:"-"`
}

type Web struct {
	StaticDir string `toml:"static_dir" env:"STATIC_DIR"`
}

type Log struct {
	Level                 string        `toml:"level" env:"LEVEL"`
	Format                string        `toml:"format" env:"FORMAT"`
	SlowThreshold         string        `toml:"slow_threshold" env:"SLOW_THRESHOLD"`
	SlowThresholdDuration time.Duration `toml:"-"`
}

type Auth struct {
	Session    string        `toml:"session_timeout" env:"SESSION_TIMEOUT"`
	SessionTTL time.Duration `toml:"-"`
}

type Database struct {
	Host                    string        `toml:"host" env:"HOST"`
	Port                    int           `toml:"port" env:"PORT"`
	Username                string        `toml:"username" env:"USERNAME"`
	Password                string        `toml:"password" env:"PASSWORD" json:"-"`
	Name                    string        `toml:"name" env:"NAME"`
	MaxIdleConns            int           `toml:"max_idle_conns" env:"MAX_IDLE_CONNS"`
	MaxOpenConns            int           `toml:"max_open_conns" env:"MAX_OPEN_CONNS"`
	ConnMaxLifetime         string        `toml:"conn_max_lifetime" env:"CONN_MAX_LIFETIME"`
	ConnMaxLifetimeDuration time.Duration `toml:"-"`
}

func (d Database) DSN() string {
	dsn := mysql.NewConfig()
	dsn.User = d.Username
	dsn.Passwd = d.Password
	dsn.Net = "tcp"
	dsn.Addr = net.JoinHostPort(d.Host, strconv.Itoa(d.Port))
	dsn.DBName = d.Name
	dsn.ParseTime = true
	dsn.Loc = time.Local
	dsn.Params = map[string]string{"charset": "utf8mb4"}
	return dsn.FormatDSN()
}

func Load(path string) (Config, error) {
	if strings.TrimSpace(path) == "" {
		return Config{}, errors.New("config path is required")
	}

	contents, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}

	cfg := Config{Market: Market{MinuteSync: true, DelayMinutes: 3, StaleMinutes: 5}}
	if err := toml.Unmarshal(contents, &cfg); err != nil {
		return Config{}, fmt.Errorf("decode config: %w", err)
	}
	applyDefaults(&cfg)

	environment, err := loadEnvironment(".env")
	if err != nil {
		return Config{}, err
	}
	if err := env.ParseWithOptions(&cfg, env.Options{Prefix: envPrefix, Environment: environment}); err != nil {
		return Config{}, fmt.Errorf("parse environment: %w", err)
	}
	if cfg.Server.Shutdown != "" {
		cfg.Server.ShutdownTimeout, err = time.ParseDuration(cfg.Server.Shutdown)
		if err != nil {
			return Config{}, fmt.Errorf("parse server.shutdown_timeout: %w", err)
		}
	}
	if cfg.Auth.Session != "" {
		cfg.Auth.SessionTTL, err = time.ParseDuration(cfg.Auth.Session)
		if err != nil {
			return Config{}, fmt.Errorf("parse auth.session_timeout: %w", err)
		}
	}
	if cfg.Database.ConnMaxLifetime != "" {
		cfg.Database.ConnMaxLifetimeDuration, err = time.ParseDuration(cfg.Database.ConnMaxLifetime)
		if err != nil {
			return Config{}, fmt.Errorf("parse database.conn_max_lifetime: %w", err)
		}
	}
	if cfg.Log.SlowThreshold != "" {
		cfg.Log.SlowThresholdDuration, err = time.ParseDuration(cfg.Log.SlowThreshold)
		if err != nil {
			return Config{}, fmt.Errorf("parse log.slow_threshold: %w", err)
		}
	}
	if cfg.Market.DelayMinutes < 1 || cfg.Market.StaleMinutes <= cfg.Market.DelayMinutes {
		return Config{}, errors.New("market.stale_minutes must exceed positive market.delay_minutes")
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func applyDefaults(cfg *Config) {
	if cfg.Auth.Session == "" {
		cfg.Auth.Session = "12h"
	}
	if cfg.Log.Format == "" {
		cfg.Log.Format = "json"
	}
	if cfg.Log.SlowThreshold == "" {
		cfg.Log.SlowThreshold = "500ms"
	}
	if cfg.Database.Host == "" {
		cfg.Database.Host = "127.0.0.1"
	}
	if cfg.Database.Port == 0 {
		cfg.Database.Port = 3306
	}
	if cfg.Database.Username == "" {
		cfg.Database.Username = "root"
	}
	if cfg.Database.Name == "" {
		cfg.Database.Name = "stocknest"
	}
	if cfg.Database.MaxIdleConns == 0 {
		cfg.Database.MaxIdleConns = 2
	}
	if cfg.Database.MaxOpenConns == 0 {
		cfg.Database.MaxOpenConns = 10
	}
	if cfg.Database.ConnMaxLifetime == "" {
		cfg.Database.ConnMaxLifetime = "30m"
	}
}

func loadEnvironment(dotenvPath string) (map[string]string, error) {
	environment := make(map[string]string)
	dotenv, err := gotenv.Read(dotenvPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("load dotenv: %w", err)
	}
	for _, item := range os.Environ() {
		key, value, ok := strings.Cut(item, "=")
		if ok {
			environment[key] = value
		}
	}
	if dotenv == nil {
		return environment, nil
	}
	maps.Copy(dotenv, environment)
	return dotenv, nil
}

func (c Config) Validate() error {
	if c.Admin.Port < 1 || c.Admin.Port > 65535 {
		return errors.New("admin.port must be between 1 and 65535")
	}
	if strings.TrimSpace(c.Admin.Host) == "" {
		return errors.New("admin.host is required")
	}
	if c.Server.ShutdownTimeout <= 0 {
		return errors.New("server.shutdown_timeout must be positive")
	}
	switch strings.ToLower(c.Log.Level) {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("unsupported log.level %q", c.Log.Level)
	}
	switch strings.ToLower(strings.TrimSpace(c.Log.Format)) {
	case "", "json", "text":
	default:
		return fmt.Errorf("unsupported log.format %q", c.Log.Format)
	}
	if c.Log.SlowThresholdDuration < 0 {
		return errors.New("log.slow_threshold must not be negative")
	}
	if c.Auth.SessionTTL <= 0 {
		return errors.New("auth.session_timeout must be positive")
	}
	if strings.TrimSpace(c.Database.Host) == "" {
		return errors.New("database.host is required")
	}
	if c.Database.Port < 1 || c.Database.Port > 65535 {
		return errors.New("database.port must be between 1 and 65535")
	}
	if strings.TrimSpace(c.Database.Username) == "" {
		return errors.New("database.username is required")
	}
	if strings.TrimSpace(c.Database.Name) == "" {
		return errors.New("database.name is required")
	}
	if c.Database.MaxIdleConns < 0 {
		return errors.New("database.max_idle_conns must not be negative")
	}
	if c.Database.MaxOpenConns <= 0 {
		return errors.New("database.max_open_conns must be positive")
	}
	if c.Database.MaxIdleConns > c.Database.MaxOpenConns {
		return errors.New("database.max_idle_conns must not exceed max_open_conns")
	}
	if c.Database.ConnMaxLifetimeDuration < 0 {
		return errors.New("database.conn_max_lifetime must not be negative")
	}
	return nil
}
