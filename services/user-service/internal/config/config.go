package config

import "user_persona/internal/platform/config"

type Config struct {
	HTTPAddr string
	MySQLDSN string
}

func Load() Config {
	return Config{
		HTTPAddr: config.GetString("USER_SERVICE_HTTP_ADDR", ":8081"),
		MySQLDSN: config.GetString("USER_SERVICE_MYSQL_DSN", "root:root@tcp(127.0.0.1:3306)/user_persona?parseTime=true&multiStatements=true"),
	}
}
