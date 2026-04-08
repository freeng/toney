package config

import "user_persona/internal/platform/config"

type Config struct {
	HTTPAddr           string
	MySQLDSN           string
	RedisAddr          string
	RedisPassword      string
	RedisDB            int
	RabbitMQURL        string
	Exchange           string
	UserServiceBaseURL string
}

func Load() Config {
	return Config{
		HTTPAddr:           config.GetString("MESSAGE_SERVICE_HTTP_ADDR", ":8082"),
		MySQLDSN:           config.GetString("MESSAGE_SERVICE_MYSQL_DSN", "root:root@tcp(127.0.0.1:3306)/user_persona?parseTime=true&multiStatements=true"),
		RedisAddr:          config.GetString("MESSAGE_SERVICE_REDIS_ADDR", "127.0.0.1:6379"),
		RedisPassword:      config.GetString("MESSAGE_SERVICE_REDIS_PASSWORD", ""),
		RedisDB:            config.GetInt("MESSAGE_SERVICE_REDIS_DB", 0),
		RabbitMQURL:        config.GetString("MESSAGE_SERVICE_RABBITMQ_URL", "amqp://guest:guest@127.0.0.1:5672/"),
		Exchange:           config.GetString("RABBITMQ_EXCHANGE", "user_persona.events"),
		UserServiceBaseURL: config.GetString("MESSAGE_SERVICE_USER_SERVICE_BASE_URL", "http://127.0.0.1:8081"),
	}
}
