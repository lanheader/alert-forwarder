package logging

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"os"
	"time"
)

type contextKey string

const requestIDContextKey contextKey = "request_id"

type Logger struct {
	base *log.Logger
	now  func() time.Time
}

func New(w io.Writer) *Logger {
	if w == nil {
		w = os.Stdout
	}

	return &Logger{
		base: log.New(w, "", 0),
		now:  time.Now,
	}
}

func Default() *Logger {
	return New(os.Stdout)
}

func WithRequestID(ctx context.Context, requestID string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}

	return context.WithValue(ctx, requestIDContextKey, requestID)
}

func RequestID(ctx context.Context) string {
	if ctx == nil {
		return ""
	}

	requestID, _ := ctx.Value(requestIDContextKey).(string)
	return requestID
}

func (l *Logger) Info(msg string, fields map[string]any) {
	l.log("info", msg, fields)
}

func (l *Logger) Warn(msg string, fields map[string]any) {
	l.log("warn", msg, fields)
}

func (l *Logger) Error(msg string, fields map[string]any) {
	l.log("error", msg, fields)
}

func (l *Logger) log(level, msg string, fields map[string]any) {
	if l == nil {
		return
	}

	entry := map[string]any{
		"ts":    l.now().UTC().Format(time.RFC3339Nano),
		"level": level,
		"msg":   msg,
	}

	for key, value := range fields {
		if value == nil {
			continue
		}
		entry[key] = value
	}

	line, err := json.Marshal(entry)
	if err != nil {
		fallback, _ := json.Marshal(map[string]any{
			"ts":            l.now().UTC().Format(time.RFC3339Nano),
			"level":         "error",
			"msg":           "failed to marshal log entry",
			"original_msg":  msg,
			"marshal_error": err.Error(),
		})
		l.base.Print(string(fallback))
		return
	}

	l.base.Print(string(line))
}
