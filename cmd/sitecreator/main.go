// Package main is the single process entry point for SiteCreator.
package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/iotames/easyadmin"
	"github.com/iotames/sitecreator/apps/factory"
	"github.com/iotames/sitecreator/lib/agent"
)

func main() {
	app := easyadmin.New().Use(factory.New(agent.NewRegistry()))
	if err := app.Run(context.Background()); err != nil {
		slog.Error("SiteCreator stopped with an error", "error", err)
		os.Exit(1)
	}
}
