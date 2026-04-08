package broker

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	neturl "net/url"
	"strings"
	"time"

	"github.com/rabbitmq/amqp091-go"
)

type Publisher struct {
	connection *amqp091.Connection
	channel    *amqp091.Channel
	exchange   string
}

func NewPublisher(url, exchange string) (*Publisher, error) {
	connection, err := amqp091.Dial(url)
	if err != nil {
		return nil, err
	}

	channel, err := connection.Channel()
	if err != nil {
		_ = connection.Close()
		return nil, err
	}

	if err := channel.ExchangeDeclare(exchange, "topic", true, false, false, false, nil); err != nil {
		_ = channel.Close()
		_ = connection.Close()
		return nil, err
	}

	return &Publisher{
		connection: connection,
		channel:    channel,
		exchange:   exchange,
	}, nil
}

func (p *Publisher) Publish(ctx context.Context, routingKey string, message any) error {
	payload, err := json.Marshal(message)
	if err != nil {
		return err
	}

	return p.channel.PublishWithContext(ctx, p.exchange, routingKey, false, false, amqp091.Publishing{
		ContentType: "application/json",
		Body:        payload,
	})
}

func (p *Publisher) Close() error {
	var closeErr error
	if p.channel != nil {
		if err := p.channel.Close(); err != nil {
			closeErr = fmt.Errorf("close channel: %w", err)
		}
	}
	if p.connection != nil {
		if err := p.connection.Close(); err != nil && closeErr == nil {
			closeErr = fmt.Errorf("close connection: %w", err)
		}
	}

	return closeErr
}

type Consumer struct {
	connection *amqp091.Connection
	channel    *amqp091.Channel
	queue      string
}

func NewConsumer(url, exchange, queue, routingKey string) (*Consumer, error) {
	connection, err := amqp091.Dial(url)
	if err != nil {
		return nil, err
	}

	channel, err := connection.Channel()
	if err != nil {
		_ = connection.Close()
		return nil, err
	}

	if err := channel.ExchangeDeclare(exchange, "topic", true, false, false, false, nil); err != nil {
		_ = channel.Close()
		_ = connection.Close()
		return nil, err
	}

	if _, err := channel.QueueDeclare(queue, true, false, false, false, nil); err != nil {
		_ = channel.Close()
		_ = connection.Close()
		return nil, err
	}

	if err := channel.QueueBind(queue, routingKey, exchange, false, nil); err != nil {
		_ = channel.Close()
		_ = connection.Close()
		return nil, err
	}

	return &Consumer{
		connection: connection,
		channel:    channel,
		queue:      queue,
	}, nil
}

func (c *Consumer) Consume() (<-chan amqp091.Delivery, error) {
	return c.channel.Consume(c.queue, "", false, false, false, false, nil)
}

func (c *Consumer) Close() error {
	var closeErr error
	if c.channel != nil {
		if err := c.channel.Close(); err != nil {
			closeErr = err
		}
	}
	if c.connection != nil {
		if err := c.connection.Close(); err != nil && closeErr == nil {
			closeErr = err
		}
	}

	return closeErr
}

func Ping(rawURL string, timeout time.Duration) error {
	parsed, err := neturl.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return err
	}

	address := parsed.Host
	if !strings.Contains(address, ":") {
		address += ":5672"
	}

	connection, err := net.DialTimeout("tcp", address, timeout)
	if err != nil {
		return err
	}
	return connection.Close()
}
