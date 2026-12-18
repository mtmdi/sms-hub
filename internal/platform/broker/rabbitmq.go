// Package broker implements RabbitMQ publisher-confirmed OTP dispatch publishing
// and prefetch-bounded consumption on vhost/queue otp.dispatch (SPEC-05, ADR-003).
package broker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

const QueueOTPDispatch = "otp.dispatch"

var ErrBrokerClosed = errors.New("otp broker closed")

// OTPDispatchMessage matches contracts/asyncapi-queues.yaml#OtpDispatchMessage.
// Contains zero plaintext OTP code or message text (BR-OTP-010).
type OTPDispatchMessage struct {
	OTPMessageID      string    `json:"otp_message_id"`
	AppID             string    `json:"app_id"`
	CorrelationID     string    `json:"correlation_id"`
	DispatchCreatedAt time.Time `json:"dispatch_created_at"`
	Attempt           int       `json:"attempt"`
	EnqueuedAt        time.Time `json:"enqueued_at"`
}

// OTPQueue abstracts RabbitMQ otp.dispatch for production AMQP and offline race tests.
type OTPQueue interface {
	PublishOTPDispatch(ctx context.Context, msg OTPDispatchMessage) error
	ConsumeOTPDispatch(ctx context.Context, handler func(context.Context, OTPDispatchMessage) error) error
}

// RabbitMQOTPQueue publishes and consumes otp.dispatch with publisher confirms and prefetch=1.
type RabbitMQOTPQueue struct {
	url string
}

// NewRabbitMQOTPQueue returns an AMQP queue client targeting the otp.dispatch vhost.
func NewRabbitMQOTPQueue(amqpURL string) *RabbitMQOTPQueue {
	return &RabbitMQOTPQueue{url: amqpURL}
}

// PublishOTPDispatch publishes a persistent JSON message to otp.dispatch with publisher confirm.
func (q *RabbitMQOTPQueue) PublishOTPDispatch(ctx context.Context, msg OTPDispatchMessage) error {
	if q.url == "" {
		return errors.New("RABBITMQ_OTP_URL is empty")
	}
	conn, err := amqp.Dial(q.url)
	if err != nil {
		return fmt.Errorf("dial rabbitmq-otp: %w", err)
	}
	defer func() { _ = conn.Close() }()

	ch, err := conn.Channel()
	if err != nil {
		return fmt.Errorf("open rabbitmq-otp channel: %w", err)
	}
	defer func() { _ = ch.Close() }()

	if err := ch.Confirm(false); err != nil {
		return fmt.Errorf("enable publisher confirm: %w", err)
	}
	confirms := ch.NotifyPublish(make(chan amqp.Confirmation, 1))

	body, err := json.Marshal(msg)
	if err != nil {
		return err
	}

	err = ch.PublishWithContext(ctx,
		QueueOTPDispatch,
		QueueOTPDispatch,
		false,
		false,
		amqp.Publishing{
			ContentType:   "application/json",
			DeliveryMode:  amqp.Persistent,
			CorrelationId: msg.CorrelationID,
			MessageId:     msg.OTPMessageID,
			Timestamp:     msg.EnqueuedAt,
			Body:          body,
		},
	)
	if err != nil {
		return err
	}

	select {
	case <-ctx.Done():
		return ctx.Err()
	case conf, ok := <-confirms:
		if !ok || !conf.Ack {
			return errors.New("rabbitmq-otp nack on publish confirm")
		}
		return nil
	}
}

// ConsumeOTPDispatch consumes otp.dispatch with prefetch=1 and routes unrecoverable errors to DLQ (Nack requeue=false).
func (q *RabbitMQOTPQueue) ConsumeOTPDispatch(ctx context.Context, handler func(context.Context, OTPDispatchMessage) error) error {
	if q.url == "" {
		return errors.New("RABBITMQ_OTP_URL is empty")
	}
	conn, err := amqp.Dial(q.url)
	if err != nil {
		return fmt.Errorf("dial rabbitmq-otp: %w", err)
	}
	defer func() { _ = conn.Close() }()

	ch, err := conn.Channel()
	if err != nil {
		return fmt.Errorf("open rabbitmq-otp channel: %w", err)
	}
	defer func() { _ = ch.Close() }()

	if err := ch.Qos(1, 0, false); err != nil {
		return fmt.Errorf("set prefetch=1: %w", err)
	}

	deliveries, err := ch.Consume(QueueOTPDispatch, "worker-otp", false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("consume %s: %w", QueueOTPDispatch, err)
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case d, ok := <-deliveries:
			if !ok {
				return ErrBrokerClosed
			}
			var job OTPDispatchMessage
			if err := json.Unmarshal(d.Body, &job); err != nil {
				_ = d.Nack(false, false)
				continue
			}
			if err := handler(ctx, job); err != nil {
				_ = d.Nack(false, false)
				continue
			}
			_ = d.Ack(false)
		}
	}
}

// MemoryOTPQueue is a thread-safe in-memory queue for offline worker tests.
type MemoryOTPQueue struct {
	mu      sync.Mutex
	ch      chan OTPDispatchMessage
	dlq     []OTPDispatchMessage
	closed  bool
}

// NewMemoryOTPQueue constructs a buffered in-memory OTPQueue.
func NewMemoryOTPQueue(capacity int) *MemoryOTPQueue {
	if capacity <= 0 {
		capacity = 64
	}
	return &MemoryOTPQueue{
		ch: make(chan OTPDispatchMessage, capacity),
	}
}

func (m *MemoryOTPQueue) PublishOTPDispatch(ctx context.Context, msg OTPDispatchMessage) error {
	m.mu.Lock()
	closed := m.closed
	m.mu.Unlock()
	if closed {
		return ErrBrokerClosed
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case m.ch <- msg:
		return nil
	}
}

func (m *MemoryOTPQueue) ConsumeOTPDispatch(ctx context.Context, handler func(context.Context, OTPDispatchMessage) error) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case msg, ok := <-m.ch:
			if !ok {
				return nil
			}
			if err := handler(ctx, msg); err != nil {
				m.mu.Lock()
				m.dlq = append(m.dlq, msg)
				m.mu.Unlock()
			}
		}
	}
}

// DLQSnapshot returns messages routed to the in-memory dead-letter list.
func (m *MemoryOTPQueue) DLQSnapshot() []OTPDispatchMessage {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]OTPDispatchMessage, len(m.dlq))
	copy(out, m.dlq)
	return out
}

// Close closes the in-memory queue cleanly.
func (m *MemoryOTPQueue) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.closed {
		m.closed = true
		close(m.ch)
	}
}
