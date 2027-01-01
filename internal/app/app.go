package app

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	"github.com/samber/do/v2"

	"github.com/51open-net/stocknest/internal/config"
	"github.com/51open-net/stocknest/internal/module/market"
	marketservice "github.com/51open-net/stocknest/internal/module/market/service"
	userservice "github.com/51open-net/stocknest/internal/module/user/service"
	"github.com/51open-net/stocknest/internal/server"
)

type BuildInfo struct {
	Version   string
	BuildTime string
	GitCommit string
}

type App struct {
	server      *server.Group
	injector    do.Injector
	monitor     func(context.Context)
	syncMinutes func(context.Context)
	syncKLines  func(context.Context)
}

func New(cfg config.Config, _ BuildInfo, logger *slog.Logger) (app *App, err error) {
	injector := do.New()
	defer func() {
		if err != nil {
			injector.Shutdown()
			return
		}
	}()

	// Services and the database resolve the logger from the injector so that
	// every layer writes to the same configured handler and level.
	do.ProvideValue(injector, logger)
	cfg.Init(injector)
	err = cfg.CheckReady(injector)
	if err != nil {
		return
	}

	// service 注册
	do.Provide(injector, userservice.New)
	do.Provide(injector, marketservice.New)

	handler, err := server.Route(injector, logger.With("server", "admin"))
	if err != nil {
		return nil, err
	}
	app = &App{
		injector: injector,
		server: server.NewGroup([]server.Endpoint{
			{Name: "admin", Addr: cfg.Admin.Addr(), Handler: handler},
		}, cfg.Server.ShutdownTimeout, logger),
	}
	markets := do.MustInvoke[market.Service](injector)
	app.monitor = func(ctx context.Context) { markets.RunMonitor(ctx, cfg.Market.MinuteSync) }
	app.syncKLines = func(ctx context.Context) { markets.RunKLineSync(ctx) }
	if cfg.Market.MinuteSync {
		app.syncMinutes = func(ctx context.Context) { markets.RunMinuteSync(ctx) }
	}
	return
}

func (a *App) Run(ctx context.Context) error {
	workerCtx, cancel := context.WithCancel(ctx)
	var workers sync.WaitGroup
	if a.monitor != nil {
		workers.Go(func() { a.monitor(workerCtx) })
	}
	if a.syncKLines != nil {
		workers.Go(func() { a.syncKLines(workerCtx) })
	}
	if a.syncMinutes != nil {
		workers.Go(func() { a.syncMinutes(workerCtx) })
	}
	runErr := a.server.Run(ctx)
	cancel()
	workers.Wait()
	shutdownReport := a.injector.Shutdown()
	if len(shutdownReport.Errors) == 0 {
		return runErr
	}
	return errors.Join(runErr, shutdownReport)
}
