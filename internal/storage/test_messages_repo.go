package storage

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// TestMessage 表示一次测试发送记录。
type TestMessage struct {
	Provider     string
	ReceiverName string
	TestTitle    string
	TestContent  string
	MockLevel    string
	MockStatus   string
	Success      bool
	ErrorMessage string
	CreatedAt    time.Time
	ExpireAt     time.Time
}

// TestMessagesRepo 封装 test_messages 表的写入逻辑。
type TestMessagesRepo struct {
	db *sql.DB
}

// NewTestMessagesRepo 创建一个测试消息存储实例。
func NewTestMessagesRepo(db *sql.DB) *TestMessagesRepo {
	return &TestMessagesRepo{db: db}
}

// Insert 写入一条测试发送记录，并返回自增 ID。
func (r *TestMessagesRepo) Insert(ctx context.Context, message TestMessage) (int64, error) {
	if r == nil || r.db == nil {
		return 0, fmt.Errorf("test messages repo db is required")
	}

	result, err := r.db.ExecContext(ctx, `
		INSERT INTO test_messages(
			provider,
			receiver_name,
			test_title,
			test_content,
			mock_level,
			mock_status,
			success,
			error_message,
			created_at,
			expire_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		strings.TrimSpace(message.Provider),
		strings.TrimSpace(message.ReceiverName),
		nullableText(message.TestTitle),
		nullableText(message.TestContent),
		nullableText(message.MockLevel),
		nullableText(message.MockStatus),
		boolToInt(message.Success),
		nullableText(message.ErrorMessage),
		requiredTime(message.CreatedAt),
		requiredTime(message.ExpireAt),
	)
	if err != nil {
		return 0, fmt.Errorf("insert test message: %w", err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("lookup test message id: %w", err)
	}

	return id, nil
}
