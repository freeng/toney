package main

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"user_persona/internal/contracts/events"
	"user_persona/internal/platform/broker"
	"user_persona/internal/platform/config"
	"user_persona/internal/platform/db"
	"user_persona/internal/platform/envfile"
)

type verificationResult struct {
	Passed                bool       `json:"passed"`
	MessageID             int64      `json:"message_id"`
	UserID                int64      `json:"user_id"`
	MetricBefore          float64    `json:"metric_before"`
	MetricAfter           float64    `json:"metric_after"`
	CountsBefore          stateCount `json:"counts_before"`
	CountsAfter           stateCount `json:"counts_after"`
	VerificationCompleted time.Time  `json:"verification_completed_at"`
}

type messageRecord struct {
	MessageID int64
	UserID    int64
	Phone     string
	Content   string
	SentAt    time.Time
	CreatedAt time.Time
}

type stateCount struct {
	TagServiceMessageEventCount    int `json:"tag_service_message_event_count"`
	TagServiceTagEvidenceCount     int `json:"tag_service_tag_evidence_count"`
	TagServiceUserTagCount         int `json:"tag_service_user_tag_count"`
	TagServiceUserMessageStatCount int `json:"tag_service_user_message_daily_stat_count"`
	ProfileSnapshotCount           int `json:"profile_snapshot_count"`
}

func main() {
	if err := envfile.Load(".env"); err != nil {
		fail(err)
	}

	messageID := flag.Int64("message-id", 0, "message id to replay")
	messageMySQLDSN := flag.String("message-mysql-dsn", config.GetString("MESSAGE_SERVICE_MYSQL_DSN", "root:root@tcp(127.0.0.1:3306)/user_persona?parseTime=true&multiStatements=true"), "message-service MySQL DSN")
	tagMySQLDSN := flag.String("tag-mysql-dsn", config.GetString("TAG_SERVICE_MYSQL_DSN", "root:root@tcp(127.0.0.1:3306)/user_persona?parseTime=true&multiStatements=true"), "tag-service MySQL DSN")
	profileMySQLDSN := flag.String("profile-mysql-dsn", config.GetString("PROFILE_SERVICE_MYSQL_DSN", "root:root@tcp(127.0.0.1:3306)/user_persona?parseTime=true&multiStatements=true"), "profile-service MySQL DSN")
	rabbitURL := flag.String("rabbitmq-url", config.GetString("PROFILE_SERVICE_RABBITMQ_URL", "amqp://guest:guest@127.0.0.1:5672/"), "RabbitMQ URL")
	exchange := flag.String("exchange", config.GetString("RABBITMQ_EXCHANGE", "user_persona.events"), "RabbitMQ exchange")
	tagServiceURL := flag.String("tag-service-url", "http://127.0.0.1:8084", "tag-service base URL")
	timeout := flag.Duration("timeout", 15*time.Second, "verification timeout")
	flag.Parse()

	if *messageID <= 0 {
		fail(fmt.Errorf("message-id is required"))
	}

	messageDatabase, err := db.OpenMySQL(*messageMySQLDSN)
	if err != nil {
		fail(err)
	}
	defer messageDatabase.Close()

	tagDatabase, err := db.OpenMySQL(*tagMySQLDSN)
	if err != nil {
		fail(err)
	}
	defer tagDatabase.Close()

	profileDatabase, err := db.OpenMySQL(*profileMySQLDSN)
	if err != nil {
		fail(err)
	}
	defer profileDatabase.Close()

	record, err := loadMessage(messageDatabase, *messageID)
	if err != nil {
		fail(err)
	}

	before, err := loadState(tagDatabase, profileDatabase, record.UserID, record.MessageID)
	if err != nil {
		fail(err)
	}

	metricBefore, err := fetchMetric(*tagServiceURL, "consumer_messages_total")
	if err != nil {
		fail(err)
	}

	publisher, err := broker.NewPublisher(*rabbitURL, *exchange)
	if err != nil {
		fail(err)
	}
	defer publisher.Close()

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	event := events.SmsMessageCreated{
		MessageID: record.MessageID,
		UserID:    record.UserID,
		Phone:     record.Phone,
		Content:   record.Content,
		SentAt:    record.SentAt,
		CreatedAt: record.CreatedAt,
	}
	if err := publisher.Publish(ctx, events.SmsMessageCreatedRoutingKey, event); err != nil {
		fail(err)
	}

	metricAfter, err := waitMetricIncrease(ctx, *tagServiceURL, "consumer_messages_total", metricBefore)
	if err != nil {
		fail(err)
	}

	after, err := loadState(tagDatabase, profileDatabase, record.UserID, record.MessageID)
	if err != nil {
		fail(err)
	}

	result := verificationResult{
		Passed:                before == after,
		MessageID:             record.MessageID,
		UserID:                record.UserID,
		MetricBefore:          metricBefore,
		MetricAfter:           metricAfter,
		CountsBefore:          before,
		CountsAfter:           after,
		VerificationCompleted: time.Now(),
	}

	writeResult(result)
	if !result.Passed {
		os.Exit(1)
	}
}

func loadMessage(database *sql.DB, messageID int64) (messageRecord, error) {
	row := database.QueryRow(`
SELECT id, user_id, phone, content, sent_at, created_at
FROM sms_message
WHERE id = ?`, messageID)

	var record messageRecord
	if err := row.Scan(&record.MessageID, &record.UserID, &record.Phone, &record.Content, &record.SentAt, &record.CreatedAt); err != nil {
		return messageRecord{}, err
	}
	return record, nil
}

func loadState(tagDatabase, profileDatabase *sql.DB, userID, messageID int64) (stateCount, error) {
	var state stateCount
	if err := tagDatabase.QueryRow(`SELECT COUNT(1) FROM tag_service_message_event WHERE message_id = ?`, messageID).Scan(&state.TagServiceMessageEventCount); err != nil {
		return stateCount{}, err
	}
	if err := tagDatabase.QueryRow(`SELECT COUNT(1) FROM tag_service_tag_evidence WHERE user_id = ? AND message_id = ?`, userID, messageID).Scan(&state.TagServiceTagEvidenceCount); err != nil {
		return stateCount{}, err
	}
	if err := tagDatabase.QueryRow(`SELECT COUNT(1) FROM tag_service_user_tag WHERE user_id = ?`, userID).Scan(&state.TagServiceUserTagCount); err != nil {
		return stateCount{}, err
	}
	if err := tagDatabase.QueryRow(`SELECT COUNT(1) FROM tag_service_user_message_daily_stat WHERE user_id = ?`, userID).Scan(&state.TagServiceUserMessageStatCount); err != nil {
		return stateCount{}, err
	}
	if err := profileDatabase.QueryRow(`SELECT COUNT(1) FROM user_profile_snapshot WHERE user_id = ?`, userID).Scan(&state.ProfileSnapshotCount); err != nil {
		return stateCount{}, err
	}
	return state, nil
}

func fetchMetric(baseURL, name string) (float64, error) {
	client := &http.Client{Timeout: 3 * time.Second}
	response, err := client.Get(strings.TrimRight(baseURL, "/") + "/metrics")
	if err != nil {
		return 0, err
	}
	defer response.Body.Close()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		return 0, err
	}

	var metrics map[string]float64
	if err := json.Unmarshal(body, &metrics); err == nil {
		if value, ok := metrics[name]; ok {
			return value, nil
		}
		return 0, fmt.Errorf("metric %s not found", name)
	}

	scanner := bufio.NewScanner(strings.NewReader(string(body)))
	prefix := name + " "
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, prefix) {
			var value float64
			if _, err := fmt.Sscanf(line, prefix+"%f", &value); err != nil {
				return 0, err
			}
			return value, nil
		}
	}
	if err := scanner.Err(); err != nil {
		return 0, err
	}
	return 0, fmt.Errorf("metric %s not found", name)
}

func waitMetricIncrease(ctx context.Context, baseURL, name string, before float64) (float64, error) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for {
		value, err := fetchMetric(baseURL, name)
		if err == nil && value > before {
			return value, nil
		}

		select {
		case <-ctx.Done():
			if err != nil {
				return 0, err
			}
			return 0, fmt.Errorf("metric %s did not increase before timeout", name)
		case <-ticker.C:
		}
	}
}

func writeResult(result verificationResult) {
	payload, err := json.Marshal(result)
	if err != nil {
		fail(err)
	}
	fmt.Println(string(payload))
}

func fail(err error) {
	payload, marshalErr := json.Marshal(map[string]any{
		"passed": false,
		"error":  err.Error(),
	})
	if marshalErr == nil {
		fmt.Fprintln(os.Stderr, string(payload))
	} else {
		fmt.Fprintln(os.Stderr, err.Error())
	}
	os.Exit(1)
}
