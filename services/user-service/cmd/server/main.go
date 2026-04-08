package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"time"

	"user_persona/internal/platform/db"
	"user_persona/internal/platform/envfile"
	"user_persona/internal/platform/httpserver"
	"user_persona/internal/platform/logging"
	"user_persona/internal/platform/metrics"
	"user_persona/internal/platform/ready"
	userconfig "user_persona/services/user-service/internal/config"
	"user_persona/services/user-service/internal/httpapi"
	"user_persona/services/user-service/internal/repository"
	"user_persona/services/user-service/internal/service"
)

func main() {
	if err := envfile.Load(".env"); err != nil {
		log.Fatal(err)
	}
	rootCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	cfg := userconfig.Load()
	logger := logging.New("user-service")
	registry := metrics.NewRegistry()

	database, err := db.OpenMySQL(cfg.MySQLDSN)
	if err != nil {
		log.Fatal(err)
	}
	defer database.Close()

	repo := repository.NewUserRepository(database)
	appService := service.NewUserService(repo)
	handler := httpapi.NewHandler(appService, registry)
	rootMux := http.NewServeMux()
	rootMux.Handle("/readyz", ready.NewHandler("user-service", 2*time.Second, map[string]ready.Check{
		"mysql": ready.DBCheck(database),
	}))
	rootMux.Handle("/", handler.Routes())

	if err := httpserver.Serve(rootCtx, logger, "user-service", cfg.HTTPAddr, rootMux, 5*time.Second); err != nil {
		log.Fatal(err)
	}
}
