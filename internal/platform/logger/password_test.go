package logger

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"testing"
)

func TestRedactPasswordSessionFields(t *testing.T) {
	var input [32]byte
	rand.Read(input[:])
	value := hex.EncodeToString(input[:])
	var buf bytes.Buffer
	log := New(&buf, "api", "admin", slog.LevelInfo)
	for _, field := range []string{"password", "current_password", "new_password", "password_hash", "access_token", "refresh_token"} {
		log.Info("auth", slog.Group("request", slog.String(field, value)))
	}
	if bytes.Contains(buf.Bytes(), []byte(value)) || bytes.Count(buf.Bytes(), []byte("[REDACTED]")) != 6 {
		t.Fatal("sensitive authentication fields")
	}
}
