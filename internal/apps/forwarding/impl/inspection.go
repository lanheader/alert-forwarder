package impl

import (
	"context"
	"fmt"

	"alert-forwarder/internal/apps/inspection"
	inspectionimpl "alert-forwarder/internal/apps/inspection/impl"
	"alert-forwarder/internal/runtimecfg"
)

func (s *Service) GenerateInspectionReport(ctx context.Context, req inspection.GenerateRequest) (inspection.InspectionReport, error) {
	if s == nil || s.cfg == nil {
		return inspection.InspectionReport{}, fmt.Errorf("config is required")
	}

	collector := inspectionimpl.NewCollector(mergeConfigWithRuntimeSettings(s.cfg, s.currentRuntimeSettings()), s.logger)
	return collector.Collect(ctx, req)
}

func (s *Service) TestInspectionConnection(ctx context.Context, settings runtimecfg.RuntimeSettings, target string) (string, error) {
	if s == nil || s.cfg == nil {
		return "", fmt.Errorf("config is required")
	}

	collector := inspectionimpl.NewCollector(mergeConfigWithRuntimeSettings(s.cfg, settings), s.logger)
	return collector.TestConnection(ctx, target)
}

func (s *Service) ListNamespaces(ctx context.Context) ([]string, error) {
	if s == nil || s.cfg == nil {
		return nil, fmt.Errorf("config is required")
	}

	collector := inspectionimpl.NewCollector(mergeConfigWithRuntimeSettings(s.cfg, s.currentRuntimeSettings()), s.logger)
	return collector.ListNamespaces(ctx)
}
