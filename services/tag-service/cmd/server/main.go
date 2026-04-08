package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"time"

	"user_persona/internal/platform/broker"
	"user_persona/internal/platform/db"
	"user_persona/internal/platform/envfile"
	"user_persona/internal/platform/httpserver"
	"user_persona/internal/platform/logging"
	"user_persona/internal/platform/metrics"
	"user_persona/internal/platform/ready"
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
	rootCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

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
	appService := service.NewTagService(
		repo,
		publisher,
		engine,
		registry,
		cfg.UserTagChangedRoutingKey,
		cfg.MaintenanceInterval,
		cfg.RebuildTaskTimeout,
		cfg.RebuildTaskMaxRetries,
		cfg.BatchRebuildDefaultLimit,
	)
	handler := httpapi.NewHandler(appService, registry)
	rootMux := http.NewServeMux()
	rootMux.Handle("/readyz", ready.NewHandler("tag-service", 2*time.Second, map[string]ready.Check{
		"mysql":    ready.DBCheck(database),
		"rabbitmq": ready.RabbitMQCheck(cfg.RabbitMQURL, 2*time.Second),
	}))
	rootMux.Handle("/", handler.Routes())

	if cfg.EnableConsumer {
		go appService.RunConsumer(rootCtx, consumer, logger)
	}
	if cfg.EnableMaintenanceLoop {
		go appService.RunMaintenanceLoop(rootCtx, logger)
	}
	if cfg.EnableRebuildTaskLoop {
		go appService.RunRebuildTaskLoop(rootCtx, logger)
	}

	if err := httpserver.Serve(rootCtx, logger, "tag-service", cfg.HTTPAddr, rootMux, 5*time.Second); err != nil {
		log.Fatal(err)
	}
}
