package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/51open-net/stocknest/internal/app"
	"github.com/51open-net/stocknest/internal/config"
)

var (
	version   = "unknown"
	buildTime = "unknown"
	gitCommit = "unknown"
)

const serviceTimeZone = "Asia/Shanghai"

func main() {
	if err := setServiceTimeZone(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := newRootCommand().ExecuteContext(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func setServiceTimeZone() error {
	location, err := time.LoadLocation(serviceTimeZone)
	if err != nil {
		return fmt.Errorf("load service time zone %q: %w", serviceTimeZone, err)
	}
	time.Local = location
	return nil
}

func runServe(ctx context.Context, configPath string, stdout io.Writer) error {
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}
	logger := newLogger(stdout, cfg.Log.Level)
	logger.Info("starting stocknest", "version", version, "build_time", buildTime, "git_commit", gitCommit)
	application, err := app.New(cfg, app.BuildInfo{Version: version, BuildTime: buildTime, GitCommit: gitCommit}, logger)
	if err != nil {
		return err
	}
	return application.Run(ctx)
}

func newLogger(output io.Writer, level string) *slog.Logger {
	var slogLevel slog.Level
	switch strings.ToLower(level) {
	case "debug":
		slogLevel = slog.LevelDebug
	case "warn":
		slogLevel = slog.LevelWarn
	case "error":
		slogLevel = slog.LevelError
	default:
		slogLevel = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(output, &slog.HandlerOptions{Level: slogLevel}))
}
