package main

import (
	"log"
	"net/http"

	"user_persona/internal/platform/db"
	"user_persona/internal/platform/envfile"
	"user_persona/internal/platform/logging"
	"user_persona/internal/platform/metrics"
	userconfig "user_persona/services/user-service/internal/config"
	"user_persona/services/user-service/internal/httpapi"
	"user_persona/services/user-service/internal/repository"
	"user_persona/services/user-service/internal/service"
)

func main() {
	if err := envfile.Load(".env"); err != nil {
		log.Fatal(err)
	}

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

	logger.Info("starting user-service", "addr", cfg.HTTPAddr)
	if err := http.ListenAndServe(cfg.HTTPAddr, handler.Routes()); err != nil {
		log.Fatal(err)
	}
}
