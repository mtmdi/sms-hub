package mock

import (
	"context"
	"github.com/mtmdi/sms-hub/internal/ports"
	"sync/atomic"
)

type Tracker struct {
	Calls atomic.Int64
	Err   error
}

func (t *Tracker) Track(context.Context, ports.WebClick) error { t.Calls.Add(1); return t.Err }
