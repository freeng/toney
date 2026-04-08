package main

import (
	"context"
	"log"
	"net/http"

	"user_persona/internal/platform/broker"
	"user_persona/internal/platform/cache"
	"user_persona/internal/platform/db"
	"user_persona/internal/platform/envfile"
	"user_persona/internal/platform/logging"
	"user_persona/internal/platform/metrics"
	profileconfig "user_persona/services/profile-service/internal/config"
	"user_persona/services/profile-service/internal/httpapi"
	"user_persona/services/profile-service/internal/profilecache"
	"user_persona/services/profile-service/internal/repository"
	"user_persona/services/profile-service/internal/service"
	"user_persona/services/profile-service/internal/tagclient"
	"user_persona/services/profile-service/internal/userclient"
)

func main() {
	if err := envfile.Load(".env"); err != nil {
		log.Fatal(err)
	}

	cfg := profileconfig.Load()
	logger := logging.New("profile-service")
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

	consumer, err := broker.NewConsumer(cfg.RabbitMQURL, cfg.Exchange, cfg.QueueUserTagChanged, cfg.UserTagChangedRoutingKey)
	if err != nil {
		log.Fatal(err)
	}
	defer consumer.Close()

	repo := repository.NewRepository(database)
	cacheStore := profilecache.New(redisClient)
	userAPI := userclient.NewClient(cfg.UserServiceBaseURL)
	tagAPI := tagclient.NewClient(cfg.TagServiceBaseURL)
	appService := service.NewProfileService(
		repo,
		cacheStore,
		userAPI,
		tagAPI,
		registry,
		cfg.MaintenanceInterval,
		cfg.SegmentTaskTimeout,
		cfg.SegmentTaskMaxRetries,
		cfg.ProfileRebuildTaskTimeout,
		cfg.ProfileRebuildTaskMaxRetries,
		cfg.BatchRebuildDefaultLimit,
	)
	handler := httpapi.NewHandler(appService, registry)

	if cfg.EnableConsumer {
		go appService.RunConsumer(context.Background(), consumer, logger)
	}
	if cfg.EnableMaintenanceLoop {
		go appService.RunMaintenanceLoop(context.Background(), logger)
	}
	if cfg.EnableSegmentTaskLoop {
		go appService.RunSegmentTaskLoop(context.Background(), logger)
	}
	if cfg.EnableProfileRebuildTaskLoop {
		go appService.RunProfileRebuildTaskLoop(context.Background(), logger)
	}

	logger.Info("starting profile-service", "addr", cfg.HTTPAddr)
	if err := http.ListenAndServe(cfg.HTTPAddr, handler.Routes()); err != nil {
		log.Fatal(err)
	}
}
