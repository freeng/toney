package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"time"

	"user_persona/internal/platform/broker"
	"user_persona/internal/platform/cache"
	"user_persona/internal/platform/config"
	"user_persona/internal/platform/db"
	"user_persona/internal/platform/envfile"
	"user_persona/internal/platform/httpserver"
	"user_persona/internal/platform/logging"
	"user_persona/internal/platform/metrics"
	"user_persona/internal/platform/ready"
	messageconfig "user_persona/services/message-service/internal/config"
	"user_persona/services/message-service/internal/httpapi"
	"user_persona/services/message-service/internal/repository"
	"user_persona/services/message-service/internal/service"
	"user_persona/services/message-service/internal/userclient"
)

func main() {
	if err := envfile.Load(".env"); err != nil {
		log.Fatal(err)
	}
	rootCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	cfg := messageconfig.Load()
	logger := logging.New("message-service")
	registry := metrics.NewRegistry()

	database, err := db.OpenMySQL(cfg.MySQLDSN)
	if err != nil {
		log.Fatal(err)
	}
	defer database.Close()

	redisClient := cache.NewRedisClient(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	defer redisClient.Close()
	if err := cache.Ping(context.Background(), redisClient); err != nil {
		log.Fatal(err)
	}

	publisher, err := broker.NewPublisher(cfg.RabbitMQURL, cfg.Exchange)
	if err != nil {
		log.Fatal(err)
	}
	defer publisher.Close()

	repo := repository.NewMessageRepository(database)
	userAPI := userclient.NewClient(cfg.UserServiceBaseURL)
	appService := service.NewMessageService(repo, userAPI, redisClient, publisher, cfg.Exchange, config.GetString("APP_ENV", "local"))
	handler := httpapi.NewHandler(appService, registry)
	rootMux := http.NewServeMux()
	rootMux.Handle("/readyz", ready.NewHandler("message-service", 2*time.Second, map[string]ready.Check{
		"mysql":        ready.DBCheck(database),
		"redis":        ready.RedisCheck(redisClient),
		"rabbitmq":     ready.RabbitMQCheck(cfg.RabbitMQURL, 2*time.Second),
		"user_service": ready.HTTPCheck(cfg.UserServiceBaseURL, 2*time.Second),
	}))
	rootMux.Handle("/", handler.Routes())

	if err := httpserver.Serve(rootCtx, logger, "message-service", cfg.HTTPAddr, rootMux, 5*time.Second); err != nil {
		log.Fatal(err)
	}
}
