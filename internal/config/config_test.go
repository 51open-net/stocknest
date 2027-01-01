package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
)

func TestLoadAppliesEnvironmentOverrides(t *testing.T) {
	path := writeConfig(t)
	t.Setenv("STOCKNEST_ADMIN_PORT", "9090")
	t.Setenv("STOCKNEST_ADMIN_HOST", "::1")
	t.Setenv("STOCKNEST_SERVER_SHUTDOWN_TIMEOUT", "3s")
	t.Setenv("STOCKNEST_AUTH_SESSION_TIMEOUT", "24h")
	t.Setenv("STOCKNEST_LOG_LEVEL", "debug")
	t.Setenv("STOCKNEST_MARKET_MINUTE_SYNC", "false")
	t.Setenv("STOCKNEST_MARKET_FUTU_API_KEY", "test-api-key")
	t.Setenv("STOCKNEST_MARKET_FUTU_PRIVATE_KEY_FILE", "/tmp/futu-private.pem")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Admin.Addr() != "[::1]:9090" || cfg.Server.ShutdownTimeout != 3*time.Second {
		t.Fatalf("admin = %#v, server = %#v", cfg.Admin, cfg.Server)
	}
	if cfg.Auth.SessionTTL != 24*time.Hour {
		t.Fatalf("session timeout = %v, want 24h", cfg.Auth.SessionTTL)
	}
	if cfg.Log.Level != "debug" {
		t.Fatalf("log level = %q, want debug", cfg.Log.Level)
	}
	if cfg.Market.MinuteSync {
		t.Fatal("minute sync override ignored")
	}
	if cfg.Market.FutuAPIKey != "test-api-key" || cfg.Market.FutuPrivateKeyFile != "/tmp/futu-private.pem" {
		t.Fatal("futu API key override ignored")
	}
}

func TestMonitorSettings(t *testing.T) {
	path := writeConfig(t)
	t.Setenv("STOCKNEST_MARKET_MONITOR_ADMINS", "alice,bob")
	cfg, err := Load(path)
	if err != nil || len(cfg.Market.MonitorAdmins) != 2 || cfg.Market.MonitorAdmins[1] != "bob" || cfg.Market.DelayMinutes != 3 || cfg.Market.StaleMinutes != 5 {
		t.Fatal(cfg.Market, err)
	}
	t.Setenv("STOCKNEST_MARKET_DELAY_MINUTES", "5")
	if _, err := Load(path); err == nil {
		t.Fatal("accepted inconsistent monitor thresholds")
	}
}

func TestLoadAppliesDefaults(t *testing.T) {
	cfg, err := Load(writeConfig(t))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Auth.SessionTTL != 12*time.Hour {
		t.Fatalf("auth = %#v", cfg.Auth)
	}
	if !cfg.Market.MinuteSync {
		t.Fatal("minute sync should default to enabled")
	}
	if cfg.Database.Host != "127.0.0.1" || cfg.Database.Port != 3306 || cfg.Database.Name != "stocknest" {
		t.Fatalf("database = %#v", cfg.Database)
	}
}

func TestDatabaseDSN(t *testing.T) {
	database := Database{Host: "db.internal", Port: 3306, Username: "stocknest", Password: "p@ss/word", Name: "stocknest"}
	parsed, err := mysql.ParseDSN(database.DSN())
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Addr != "db.internal:3306" || parsed.DBName != "stocknest" || parsed.User != "stocknest" || parsed.Passwd != "p@ss/word" {
		t.Fatalf("dsn = %#v", parsed)
	}
}

func TestLoadRequiresConfigPath(t *testing.T) {
	if _, err := Load(""); err == nil || !strings.Contains(err.Error(), "config path is required") {
		t.Fatalf("Load() error = %v", err)
	}
}

func TestValidateRejectsInvalidEndpoint(t *testing.T) {
	for _, tt := range []struct {
		addr  Endpoint
		field string
	}{
		{Endpoint{Host: " ", Port: 8080}, "admin.host"},
		{Endpoint{Host: "127.0.0.1", Port: 0}, "admin.port"},
		{Endpoint{Host: "127.0.0.1", Port: 65536}, "admin.port"},
	} {
		cfg := Config{Admin: tt.addr}
		if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), tt.field) {
			t.Errorf("Validate(%+v) error = %v, want %s", tt.addr, err, tt.field)
		}
	}
}

func writeConfig(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	contents := []byte(`[admin]
host = "127.0.0.1"
port = 8080

[server]
shutdown_timeout = "5s"

[web]
static_dir = ""

[log]
level = "info"
`)
	if err := os.WriteFile(path, contents, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLogSettings(t *testing.T) {
	path := writeConfig(t)
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Log.Format != "json" || cfg.Log.SlowThresholdDuration != 500*time.Millisecond {
		t.Fatalf("log = %#v", cfg.Log)
	}

	t.Setenv("STOCKNEST_LOG_FORMAT", "text")
	t.Setenv("STOCKNEST_LOG_SLOW_THRESHOLD", "2s")
	cfg, err = Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Log.Format != "text" || cfg.Log.SlowThresholdDuration != 2*time.Second {
		t.Fatalf("log = %#v", cfg.Log)
	}

	t.Setenv("STOCKNEST_LOG_FORMAT", "xml")
	if _, err := Load(path); err == nil {
		t.Fatal("accepted an unsupported log format")
	}
}
