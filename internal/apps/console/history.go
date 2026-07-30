package console

import (
	"context"
	"errors"
	"time"
)

var ErrHistoryNotFound = errors.New("history record not found")

type HistoryFilter struct {
	StartDate string
	EndDate   string
	Status    string
	Level     string
	AlertName string
	App       string
	Receiver  string
	Result    string
}

type HistoryPageData struct {
	Alerts     []HistoryEntry
	AlertTotal int
	Tests      []HistoryTestMessage
	TestTotal  int
}

type HistoryEntry struct {
	ID         int64
	CreatedAt  time.Time
	ConfigID   string
	ConfigName string
	AlertName  string
	Level      string
	Status     string
	App        string
	Instance   string
	Summary    string
	Channels   []string
	Results    []string
}

type HistoryTestMessage struct {
	ID           int64
	CreatedAt    time.Time
	Provider     string
	ReceiverName string
	TestTitle    string
	TestContent  string
	MockLevel    string
	MockStatus   string
	Success      bool
	ErrorMessage string
}

type HistoryDeliveryAttempt struct {
	DeliveredAt         time.Time
	Provider            string
	ReceiverName        string
	Success             bool
	ErrorMessage        string
	ProviderPayloadJSON string
}

type HistoryDetail struct {
	ID             int64
	RequestID      string
	CreatedAt      time.Time
	Source         string
	ConfigID       string
	ConfigName     string
	AlertName      string
	Level          string
	Status         string
	Cluster        string
	Namespace      string
	App            string
	Instance       string
	Summary        string
	Description    string
	StartsAt       time.Time
	EndsAt         time.Time
	GeneratorURL   string
	RawPayloadJSON string
	Attempts       []HistoryDeliveryAttempt
}

type HistoryRepository interface {
	ListPageData(context.Context, HistoryFilter, int, int, int, int) (HistoryPageData, error)
	Get(context.Context, int64) (HistoryDetail, error)
	HitCountsByConfig(context.Context) (map[string]int, error)
}
