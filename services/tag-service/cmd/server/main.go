package main

import (
	"context"
	"log"
	"net/http"

	"user_persona/internal/platform/broker"
	"user_persona/internal/platform/db"
	"user_persona/internal/platform/envfile"
	"user_persona/internal/platform/logging"
	"user_persona/internal/platform/metrics"
	tagconfig "user_persona/services/tag-service/internal/config"
	"user_persona/services/tag-service/internal/httpapi"
	"user_persona/services/tag-service/internal/repository"
	"user_persona/services/tag-service/internal/rules"
	"user_persona/services/tag-service/internal/service"
)

func main() {
	if err := envfile.Load(".env"); err != nil {
		log.Fatal(err)
	}

	cfg := tagconfig.Load()
	logger := logging.New("tag-service")
	registry := metrics.NewRegistry()

	database, err := db.OpenMySQL(cfg.MySQLDSN)
	if err != nil {
		log.Fatal(err)
	}
	defer database.Close()

	publisher, err := broker.NewPublisher(cfg.RabbitMQURL, cfg.Exchange)
	if err != nil {
		log.Fatal(err)
	}
	defer publisher.Close()

	consumer, err := broker.NewConsumer(cfg.RabbitMQURL, cfg.Exchange, cfg.QueueSmsMessageCreated, cfg.SmsMessageRoutingKey)
	if err != nil {
		log.Fatal(err)
	}
	defer consumer.Close()

	repo := repository.NewRepository(database)
	engine := rules.NewEngine()
	appService := service.NewTagService(repo, publisher, engine, registry, cfg.UserTagChangedRoutingKey, cfg.MaintenanceInterval)
	handler := httpapi.NewHandler(appService, registry)

	if cfg.EnableConsumer {
		go appService.RunConsumer(context.Background(), consumer, logger)
	}
	if cfg.EnableMaintenanceLoop {
		go appService.RunMaintenanceLoop(context.Background(), logger)
	}

	logger.Info("starting tag-service", "addr", cfg.HTTPAddr)
	if err := http.ListenAndServe(cfg.HTTPAddr, handler.Routes()); err != nil {
		log.Fatal(err)
	}
}
