package config

import (
	"time"

	"user_persona/internal/contracts/events"
	"user_persona/internal/platform/config"
)

type Config struct {
	HTTPAddr                 string
	MySQLDSN                 string
	RabbitMQURL              string
	Exchange                 string
	QueueSmsMessageCreated   string
	SmsMessageRoutingKey     string
	UserTagChangedRoutingKey string
	EnableConsumer           bool
	EnableMaintenanceLoop    bool
	EnableRebuildTaskLoop    bool
	MaintenanceInterval      time.Duration
	RebuildTaskTimeout       time.Duration
	RebuildTaskMaxRetries    int
	BatchRebuildDefaultLimit int
}

func Load() Config {
	return Config{
		HTTPAddr:                 config.GetString("TAG_SERVICE_HTTP_ADDR", ":8084"),
		MySQLDSN:                 config.GetString("TAG_SERVICE_MYSQL_DSN", "root:root@tcp(127.0.0.1:3306)/user_persona?parseTime=true&multiStatements=true"),
		RabbitMQURL:              config.GetString("TAG_SERVICE_RABBITMQ_URL", "amqp://guest:guest@127.0.0.1:5672/"),
		Exchange:                 config.GetString("RABBITMQ_EXCHANGE", "user_persona.events"),
		QueueSmsMessageCreated:   config.GetString("TAG_SERVICE_QUEUE_SMS_MESSAGE_CREATED", "tag.sms_message_created"),
		SmsMessageRoutingKey:     events.SmsMessageCreatedRoutingKey,
		UserTagChangedRoutingKey: events.UserTagChangedRoutingKey,
		EnableConsumer:           config.GetBool("TAG_SERVICE_ENABLE_CONSUMER", true),
		EnableMaintenanceLoop:    config.GetBool("TAG_SERVICE_ENABLE_MAINTENANCE_LOOP", true),
		EnableRebuildTaskLoop:    config.GetBool("TAG_SERVICE_ENABLE_REBUILD_TASK_LOOP", true),
		MaintenanceInterval:      config.GetDuration("TAG_SERVICE_MAINTENANCE_INTERVAL", time.Minute),
		RebuildTaskTimeout:       config.GetDuration("TAG_SERVICE_REBUILD_TASK_TIMEOUT", 10*time.Minute),
		RebuildTaskMaxRetries:    config.GetInt("TAG_SERVICE_REBUILD_TASK_MAX_RETRIES", 3),
		BatchRebuildDefaultLimit: config.GetInt("TAG_SERVICE_BATCH_REBUILD_DEFAULT_LIMIT", 100),
	}
}
