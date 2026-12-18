// Package otp implements the Organizational OTP Gateway, ADR-004 Primary->Secondary
// failover engine, split line/account-group Circuit Breaker, and worker orchestration.
package otp

import (
	"sync"
	"time"
)

// BreakerState represents circuit-breaker states.
type BreakerState string

const (
	BreakerClosed   BreakerState = "CLOSED"
	BreakerOpen     BreakerState = "OPEN"
	BreakerHalfOpen BreakerState = "HALF_OPEN"
)

// CircuitBreaker tracks per-line availability and shared AccountGroupID health.
type CircuitBreaker struct {
	mu               sync.Mutex
	nowFn            func() time.Time
	failureThreshold int
	openDuration     time.Duration
	lines            map[string]*breakerEntry
	accounts         map[string]*accountAlertEntry
}

type breakerEntry struct {
	failures      int
	openUntil     time.Time
	halfOpenInUse bool
}

type accountAlertEntry struct {
	openUntil time.Time
	reason    string
}

// NewCircuitBreaker constructs a CircuitBreaker with configurable threshold and cooldown window.
func NewCircuitBreaker(failureThreshold int, openDuration time.Duration, nowFn func() time.Time) *CircuitBreaker {
	if failureThreshold <= 0 {
		failureThreshold = 5
	}
	if openDuration <= 0 {
		openDuration = 30 * time.Second
	}
	if nowFn == nil {
		nowFn = time.Now
	}
	return &CircuitBreaker{
		nowFn:            nowFn,
		failureThreshold: failureThreshold,
		openDuration:     openDuration,
		lines:            make(map[string]*breakerEntry),
		accounts:         make(map[string]*accountAlertEntry),
	}
}

// Allow checks whether lineID (and optional accountGroupID) permits an outbound attempt.
// Returns (allowed, currentState, probeClaimed).
func (cb *CircuitBreaker) Allow(lineID, accountGroupID string) (bool, BreakerState, bool) {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	now := cb.nowFn()
	if accountGroupID != "" {
		if acct, ok := cb.accounts[accountGroupID]; ok && acct.openUntil.After(now) {
			return false, BreakerOpen, false
		}
	}

	entry, ok := cb.lines[lineID]
	if !ok {
		return true, BreakerClosed, false
	}
	if entry.openUntil.IsZero() {
		return true, BreakerClosed, false
	}
	if entry.openUntil.After(now) {
		return false, BreakerOpen, false
	}
	if entry.halfOpenInUse {
		return false, BreakerHalfOpen, false
	}
	entry.halfOpenInUse = true
	return true, BreakerHalfOpen, true
}

// RecordSuccess resets failures and closes the line circuit cleanly.
func (cb *CircuitBreaker) RecordSuccess(lineID, accountGroupID string) {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	delete(cb.lines, lineID)
	if accountGroupID != "" {
		delete(cb.accounts, accountGroupID)
	}
}

// RecordAvailabilityFailure increments failure count and opens the circuit when threshold is reached
// (or immediately re-opens on a failed HALF_OPEN probe).
func (cb *CircuitBreaker) RecordAvailabilityFailure(lineID string) BreakerState {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	now := cb.nowFn()
	entry, ok := cb.lines[lineID]
	if !ok {
		entry = &breakerEntry{}
		cb.lines[lineID] = entry
	}
	if entry.halfOpenInUse {
		entry.halfOpenInUse = false
		entry.openUntil = now.Add(cb.openDuration)
		return BreakerOpen
	}
	entry.failures++
	if entry.failures >= cb.failureThreshold {
		entry.openUntil = now.Add(cb.openDuration)
		return BreakerOpen
	}
	return BreakerClosed
}

// TripAccountGroup temporarily blocks all lines sharing the exhausted/invalid wallet accountGroupID.
func (cb *CircuitBreaker) TripAccountGroup(accountGroupID, reason string) {
	if accountGroupID == "" {
		return
	}
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.accounts[accountGroupID] = &accountAlertEntry{
		openUntil: cb.nowFn().Add(cb.openDuration),
		reason:    reason,
	}
}
