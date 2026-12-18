package broker

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestMemoryOTPQueuePublishConsumeAndDLQ(t *testing.T) {
	q := NewMemoryOTPQueue(8)
	defer q.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var processed atomic.Int32
	done := make(chan struct{})
	go func() {
		_ = q.ConsumeOTPDispatch(ctx, func(_ context.Context, msg OTPDispatchMessage) error {
			processed.Add(1)
			if msg.OTPMessageID == "fail-msg" {
				return errors.New("boom")
			}
			if processed.Load() >= 2 {
				cancel()
			}
			return nil
		})
		close(done)
	}()

	now := time.Now().UTC()
	_ = q.PublishOTPDispatch(context.Background(), OTPDispatchMessage{
		OTPMessageID:      "fail-msg",
		AppID:             "app-1",
		CorrelationID:     "corr-1",
		DispatchCreatedAt: now,
		Attempt:           1,
		EnqueuedAt:        now,
	})
	_ = q.PublishOTPDispatch(context.Background(), OTPDispatchMessage{
		OTPMessageID:      "ok-msg",
		AppID:             "app-1",
		CorrelationID:     "corr-2",
		DispatchCreatedAt: now,
		Attempt:           1,
		EnqueuedAt:        now,
	})

	<-done
	if processed.Load() != 2 {
		t.Fatalf("expected 2 processed messages, got %d", processed.Load())
	}
	dlq := q.DLQSnapshot()
	if len(dlq) != 1 || dlq[0].OTPMessageID != "fail-msg" {
		t.Fatalf("expected fail-msg in DLQ, got %+v", dlq)
	}
}
