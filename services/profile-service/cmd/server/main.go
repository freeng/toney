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
	"user_persona/internal/platform/db"
	"user_persona/internal/platform/envfile"
	"user_persona/internal/platform/httpserver"
	"user_persona/internal/platform/logging"
	"user_persona/internal/platform/metrics"
	"user_persona/internal/platform/ready"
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
	rootCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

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
	rootMux := http.NewServeMux()
	rootMux.Handle("/readyz", ready.NewHandler("profile-service", 2*time.Second, map[string]ready.Check{
		"mysql":        ready.DBCheck(database),
		"redis":        ready.RedisCheck(redisClient),
		"rabbitmq":     ready.RabbitMQCheck(cfg.RabbitMQURL, 2*time.Second),
		"user_service": ready.HTTPCheck(cfg.UserServiceBaseURL, 2*time.Second),
		"tag_service":  ready.HTTPCheck(cfg.TagServiceBaseURL, 2*time.Second),
	}))
	rootMux.Handle("/", handler.Routes())

	if cfg.EnableConsumer {
		go appService.RunConsumer(rootCtx, consumer, logger)
	}
	if cfg.EnableMaintenanceLoop {
		go appService.RunMaintenanceLoop(rootCtx, logger)
	}
	if cfg.EnableSegmentTaskLoop {
		go appService.RunSegmentTaskLoop(rootCtx, logger)
	}
	if cfg.EnableProfileRebuildTaskLoop {
		go appService.RunProfileRebuildTaskLoop(rootCtx, logger)
	}

	if err := httpserver.Serve(rootCtx, logger, "profile-service", cfg.HTTPAddr, rootMux, 5*time.Second); err != nil {
		log.Fatal(err)
	}
}
