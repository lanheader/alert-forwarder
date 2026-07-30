package console

import (
	"context"

	"alert-forwarder/internal/apps/inspection"
	"alert-forwarder/internal/runtimecfg"
)

const AppName = "console"

type Service interface {
	CurrentRuntimeSettings() runtimecfg.RuntimeSettings
	UpdateRuntimeSettings(ctx context.Context, settings runtimecfg.RuntimeSettings) error
	SendTestMessage(ctx context.Context, receiverName, title, content, level, status string) error
	SendTestMessageWithConfig(ctx context.Context, receiverName, title, content, level, status, configID string) error
	GenerateInspectionReport(ctx context.Context, req inspection.GenerateRequest) (inspection.InspectionReport, error)
	TestInspectionConnection(ctx context.Context, settings runtimecfg.RuntimeSettings, target string) (string, error)
	ListNamespaces(ctx context.Context) ([]string, error)
}
