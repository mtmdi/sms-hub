package redirector

import (
	"context"
	"encoding/json"
	"github.com/mtmdi/sms-hub/internal/ports"
	amqp "github.com/rabbitmq/amqp091-go"
	"log/slog"
	"sync/atomic"
	"time"
)

type Relay struct {
	events  chan ports.Click
	Dropped atomic.Uint64
}

func NewRelay(size int) *Relay { return &Relay{events: make(chan ports.Click, size)} }
func (r *Relay) drop()         { r.Dropped.Add(1) }
func (r *Relay) Offer(c ports.Click) {
	select {
	case r.events <- c:
	default:
		r.drop()
	}
}
func (r *Relay) Run(ctx context.Context, url string) {
	go func() {
		tick := time.NewTicker(time.Minute)
		defer tick.Stop()
		var last uint64
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				n := r.Dropped.Load()
				if n > last {
					slog.Warn("partial click capture", "dropped", n-last)
					last = n
				}
			}
		}
	}()
	for ctx.Err() == nil {
		conn, e := amqp.Dial(url)
		if e == nil {
			r.publish(ctx, conn)
			conn.Close()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}
func (r *Relay) publish(ctx context.Context, conn *amqp.Connection) {
	ch, e := conn.Channel()
	if e != nil {
		return
	}
	defer ch.Close()
	if ch.Confirm(false) != nil {
		return
	}
	closed := ch.NotifyClose(make(chan *amqp.Error, 1))
	returns := ch.NotifyReturn(make(chan amqp.Return, 1))
	for {
		select {
		case <-ctx.Done():
			return
		case <-closed:
			return
		case event := <-r.events:
			data, _ := json.Marshal(event)
			msg := amqp.Publishing{ContentType: "application/json", DeliveryMode: amqp.Persistent, MessageId: event.ID, Body: data}
			confirmation, e := ch.PublishWithDeferredConfirmWithContext(ctx, ports.ClickLane, ports.ClickLane, true, false, msg)
			if e != nil || confirmation == nil {
				r.drop()
				return
			}
			wait, cancel := context.WithTimeout(ctx, 2*time.Second)
			ok, e := confirmation.WaitContext(wait)
			cancel()
			if !ok || e != nil {
				r.drop()
				return
			}
			select {
			case <-returns:
				r.drop()
				return
			default:
			}
		}
	}
}
