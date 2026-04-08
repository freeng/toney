package main

import (
	"context"
	"log"
	"net/http"

	"user_persona/internal/platform/broker"
	"user_persona/internal/platform/cache"
	"user_persona/internal/platform/config"
	"user_persona/internal/platform/db"
	"user_persona/internal/platform/envfile"
	"user_persona/internal/platform/logging"
	"user_persona/internal/platform/metrics"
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

	logger.Info("starting message-service", "addr", cfg.HTTPAddr)
	if err := http.ListenAndServe(cfg.HTTPAddr, handler.Routes()); err != nil {
		log.Fatal(err)
	}
}
