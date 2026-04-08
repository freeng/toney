package ready

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/go-redis/redis/v8"

	"user_persona/internal/platform/broker"
	"user_persona/internal/platform/httpx"
)

type Check func(context.Context) error

type ComponentStatus struct {
	Name  string `json:"name"`
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

type Response struct {
	Status     string            `json:"status"`
	Service    string            `json:"service"`
	CheckedAt  time.Time         `json:"checked_at"`
	Components []ComponentStatus `json:"components"`
}

func NewHandler(service string, timeout time.Duration, checks map[string]Check) http.HandlerFunc {
	if timeout <= 0 {
		timeout = 2 * time.Second
	}

	names := make([]string, 0, len(checks))
	for name := range checks {
		names = append(names, name)
	}
	sort.Strings(names)

	return func(w http.ResponseWriter, r *http.Request) {
		statusCode := http.StatusOK
		response := Response{
			Status:     "ok",
			Service:    service,
			CheckedAt:  time.Now(),
			Components: make([]ComponentStatus, 0, len(names)),
		}

		for _, name := range names {
			check := checks[name]
			component := ComponentStatus{Name: name, OK: true}
			ctx, cancel := context.WithTimeout(r.Context(), timeout)
			err := check(ctx)
			cancel()
			if err != nil {
				component.OK = false
				component.Error = err.Error()
				response.Status = "degraded"
				statusCode = http.StatusServiceUnavailable
			}
			response.Components = append(response.Components, component)
		}

		httpx.WriteJSON(w, statusCode, response)
	}
}

func DBCheck(database *sql.DB) Check {
	return func(ctx context.Context) error {
		if database == nil {
			return fmt.Errorf("db is nil")
		}
		return database.PingContext(ctx)
	}
}

func RedisCheck(client *redis.Client) Check {
	return func(ctx context.Context) error {
		if client == nil {
			return fmt.Errorf("redis is nil")
		}
		return client.Ping(ctx).Err()
	}
}

func RabbitMQCheck(url string, timeout time.Duration) Check {
	return func(context.Context) error {
		if strings.TrimSpace(url) == "" {
			return fmt.Errorf("rabbitmq url is empty")
		}
		return broker.Ping(url, timeout)
	}
}

func HTTPCheck(baseURL string, timeout time.Duration) Check {
	baseURL = strings.TrimSpace(baseURL)
	return func(context.Context) error {
		if baseURL == "" {
			return fmt.Errorf("base url is empty")
		}

		target := strings.TrimRight(baseURL, "/") + "/readyz"
		client := &http.Client{Timeout: timeout}
		response, err := client.Get(target)
		if err != nil {
			return err
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			return fmt.Errorf("status code %d", response.StatusCode)
		}
		return nil
	}
}
