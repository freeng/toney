package config

import (
	"time"

	"user_persona/internal/contracts/events"
	"user_persona/internal/platform/config"
)

type Config struct {
	HTTPAddr                     string
	MySQLDSN                     string
	RedisAddr                    string
	RedisPassword                string
	RedisDB                      int
	RabbitMQURL                  string
	Exchange                     string
	QueueUserTagChanged          string
	UserTagChangedRoutingKey     string
	UserServiceBaseURL           string
	TagServiceBaseURL            string
	EnableConsumer               bool
	EnableMaintenanceLoop        bool
	EnableSegmentTaskLoop        bool
	EnableProfileRebuildTaskLoop bool
	MaintenanceInterval          time.Duration
	SegmentTaskTimeout           time.Duration
	SegmentTaskMaxRetries        int
	ProfileRebuildTaskTimeout    time.Duration
	ProfileRebuildTaskMaxRetries int
	BatchRebuildDefaultLimit     int
}

func Load() Config {
	return Config{
		HTTPAddr:                     config.GetString("PROFILE_SERVICE_HTTP_ADDR", ":8083"),
		MySQLDSN:                     config.GetString("PROFILE_SERVICE_MYSQL_DSN", "root:root@tcp(127.0.0.1:3306)/user_persona?parseTime=true&multiStatements=true"),
		RedisAddr:                    config.GetString("PROFILE_SERVICE_REDIS_ADDR", "127.0.0.1:6379"),
		RedisPassword:                config.GetString("PROFILE_SERVICE_REDIS_PASSWORD", ""),
		RedisDB:                      config.GetInt("PROFILE_SERVICE_REDIS_DB", 1),
		RabbitMQURL:                  config.GetString("PROFILE_SERVICE_RABBITMQ_URL", "amqp://guest:guest@127.0.0.1:5672/"),
		Exchange:                     config.GetString("RABBITMQ_EXCHANGE", "user_persona.events"),
		QueueUserTagChanged:          config.GetString("PROFILE_SERVICE_QUEUE_USER_TAG_CHANGED", "profile.user_tag_changed"),
		UserTagChangedRoutingKey:     events.UserTagChangedRoutingKey,
		UserServiceBaseURL:           config.GetString("PROFILE_SERVICE_USER_SERVICE_BASE_URL", "http://127.0.0.1:8081"),
		TagServiceBaseURL:            config.GetString("PROFILE_SERVICE_TAG_SERVICE_BASE_URL", "http://127.0.0.1:8084"),
		EnableConsumer:               config.GetBool("PROFILE_SERVICE_ENABLE_CONSUMER", true),
		EnableMaintenanceLoop:        config.GetBool("PROFILE_SERVICE_ENABLE_MAINTENANCE_LOOP", false),
		EnableSegmentTaskLoop:        config.GetBool("PROFILE_SERVICE_ENABLE_SEGMENT_TASK_LOOP", true),
		EnableProfileRebuildTaskLoop: config.GetBool("PROFILE_SERVICE_ENABLE_REBUILD_TASK_LOOP", true),
		MaintenanceInterval:          config.GetDuration("PROFILE_SERVICE_MAINTENANCE_INTERVAL", time.Minute),
		SegmentTaskTimeout:           config.GetDuration("PROFILE_SERVICE_SEGMENT_TASK_TIMEOUT", 5*time.Minute),
		SegmentTaskMaxRetries:        config.GetInt("PROFILE_SERVICE_SEGMENT_TASK_MAX_RETRIES", 3),
		ProfileRebuildTaskTimeout:    config.GetDuration("PROFILE_SERVICE_REBUILD_TASK_TIMEOUT", 10*time.Minute),
		ProfileRebuildTaskMaxRetries: config.GetInt("PROFILE_SERVICE_REBUILD_TASK_MAX_RETRIES", 3),
		BatchRebuildDefaultLimit:     config.GetInt("PROFILE_SERVICE_BATCH_REBUILD_DEFAULT_LIMIT", 100),
	}
}
