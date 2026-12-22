// Package main is the single process entry point and composition root for SiteCreator.
package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"time"

	"github.com/iotames/easyadmin"
	"github.com/iotames/easyadmin/kernel/module"
	"github.com/iotames/sitecreator/apps/factory"
	"github.com/iotames/sitecreator/lib/agent"
)

func run(ctx context.Context) (runErr error) {
	toolRegistry := agent.NewRegistry()
	toolRegistry.Freeze()
	executorRegistry := agent.NewExecutorRegistry()

	supervisor, err := agent.NewExecutorSupervisor(executorRegistry)
	if err != nil {
		return err
	}
	if err := supervisor.Start(ctx); err != nil {
		return err
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		runErr = errors.Join(runErr, supervisor.Stop(shutdownCtx))
	}()

	app := easyadmin.New().UseFactory(func(deps easyadmin.RuntimeDeps) (module.Module, error) {
		return factory.NewWithRuntime(toolRegistry, executorRegistry, deps.DB, deps.Tasks)
	})
	return app.Run(ctx)
}

func main() {
	if err := run(context.Background()); err != nil {
		slog.Error("SiteCreator stopped with an error", "error", err)
		os.Exit(1)
	}
}
