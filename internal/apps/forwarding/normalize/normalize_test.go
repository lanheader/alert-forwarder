package normalize

import (
	"reflect"
	"testing"
	"time"

	"alert-forwarder/internal/apps/forwarding/model"
	"alert-forwarder/internal/config"
)

func TestBuildNotificationNormalizesAlertmanagerWebhook(t *testing.T) {
	cfg := &config.Config{
		Render: config.RenderConfig{
			Title:                "监控告警通知",
			LevelFieldCandidates: []string{"severity", "level", "priority"},
			Colors: map[string]string{
				"critical": "red",
				"warning":  "orange",
				"info":     "blue",
				"resolved": "green",
				"default":  "grey",
			},
		},
	}

	payload := model.AlertmanagerWebhook{
		Status: "firing",
		CommonLabels: map[string]string{
			"severity":  "critical",
			"alertname": "NodeDown",
			"namespace": "prod",
		},
		CommonAnnotations: map[string]string{
			"summary":     "node is down",
			"description": "node is unreachable",
		},
		Alerts: []model.AlertmanagerAlert{
			{
				Status: "firing",
				Labels: map[string]string{
					"alertname": "NodeDown",
					"instance":  "node-1",
				},
				Annotations: map[string]string{
					"summary":     "single alert summary",
					"description": "single alert description",
				},
				StartsAt:     "2026-07-20T14:30:00Z",
				EndsAt:       "0001-01-01T00:00:00Z",
				GeneratorURL: "https://prometheus.example/graph?g0.expr=up",
				Fingerprint:  "abc123",
			},
		},
	}

	got, err := BuildNotification(cfg, payload)
	if err != nil {
		t.Fatalf("BuildNotification returned error: %v", err)
	}

	wantStart := time.Date(2026, time.July, 20, 14, 30, 0, 0, time.UTC)

	if got.Source != "alertmanager" {
		t.Fatalf("expected source alertmanager, got %q", got.Source)
	}
	if got.Status != "firing" {
		t.Fatalf("expected status firing, got %q", got.Status)
	}
	if got.AlertCount != 1 {
		t.Fatalf("expected alert count 1, got %d", got.AlertCount)
	}
	if !reflect.DeepEqual(got.CommonLabels, payload.CommonLabels) {
		t.Fatalf("expected common labels %#v, got %#v", payload.CommonLabels, got.CommonLabels)
	}
	if !reflect.DeepEqual(got.CommonAnnotations, payload.CommonAnnotations) {
		t.Fatalf("expected common annotations %#v, got %#v", payload.CommonAnnotations, got.CommonAnnotations)
	}
	if got.Level != "critical" {
		t.Fatalf("expected level critical, got %q", got.Level)
	}
	if got.Color != "red" {
		t.Fatalf("expected color red, got %q", got.Color)
	}
	if got.Title != "监控告警通知" {
		t.Fatalf("expected title %q, got %q", "监控告警通知", got.Title)
	}
	if got.Summary != "node is down" {
		t.Fatalf("expected summary %q, got %q", "node is down", got.Summary)
	}
	if got.Description != "node is unreachable" {
		t.Fatalf("expected description %q, got %q", "node is unreachable", got.Description)
	}
	if !got.StartsAt.Equal(wantStart) {
		t.Fatalf("expected startsAt %s, got %s", wantStart, got.StartsAt)
	}
	if !got.EndsAt.IsZero() {
		t.Fatalf("expected zero endsAt, got %s", got.EndsAt)
	}
	if got.GeneratorURL != "https://prometheus.example/graph?g0.expr=up" {
		t.Fatalf("expected generatorURL to be propagated, got %q", got.GeneratorURL)
	}
	if len(got.Alerts) != 1 {
		t.Fatalf("expected 1 normalized alert, got %d", len(got.Alerts))
	}

	alert := got.Alerts[0]
	if alert.Status != "firing" {
		t.Fatalf("expected alert status firing, got %q", alert.Status)
	}
	if !reflect.DeepEqual(alert.Labels, payload.Alerts[0].Labels) {
		t.Fatalf("expected alert labels %#v, got %#v", payload.Alerts[0].Labels, alert.Labels)
	}
	if !reflect.DeepEqual(alert.Annotations, payload.Alerts[0].Annotations) {
		t.Fatalf("expected alert annotations %#v, got %#v", payload.Alerts[0].Annotations, alert.Annotations)
	}
	if !alert.StartsAt.Equal(wantStart) {
		t.Fatalf("expected alert startsAt %s, got %s", wantStart, alert.StartsAt)
	}
	if !alert.EndsAt.IsZero() {
		t.Fatalf("expected alert endsAt to be zero, got %s", alert.EndsAt)
	}
	if alert.GeneratorURL != "https://prometheus.example/graph?g0.expr=up" {
		t.Fatalf("expected alert generatorURL to be propagated, got %q", alert.GeneratorURL)
	}
	if alert.Fingerprint != "abc123" {
		t.Fatalf("expected alert fingerprint abc123, got %q", alert.Fingerprint)
	}
}

func TestBuildNotificationUsesFallbacksAndResolvedColor(t *testing.T) {
	cfg := &config.Config{
		Render: config.RenderConfig{
			Title:                "监控告警通知",
			LevelFieldCandidates: []string{"severity", "level", "priority"},
			Colors: map[string]string{
				"critical": "red",
				"warning":  "orange",
				"info":     "blue",
				"resolved": "green",
				"default":  "grey",
			},
		},
	}

	payload := model.AlertmanagerWebhook{
		Status: "resolved",
		CommonLabels: map[string]string{
			"severity": "critical",
		},
		Alerts: []model.AlertmanagerAlert{
			{
				Status: "resolved",
				Labels: map[string]string{
					"alertname": "NodeRecovered",
				},
				Annotations: map[string]string{
					"summary":     "node recovered",
					"description": "connectivity restored",
				},
				StartsAt: "2026-07-20T14:30:00Z",
				EndsAt:   "2026-07-20T15:00:00Z",
			},
		},
	}

	got, err := BuildNotification(cfg, payload)
	if err != nil {
		t.Fatalf("BuildNotification returned error: %v", err)
	}

	if got.Level != "critical" {
		t.Fatalf("expected level critical, got %q", got.Level)
	}
	if got.Color != "green" {
		t.Fatalf("expected resolved color green, got %q", got.Color)
	}
	if got.Summary != "node recovered" {
		t.Fatalf("expected summary fallback from first alert annotation, got %q", got.Summary)
	}
	if got.Description != "connectivity restored" {
		t.Fatalf("expected description fallback from first alert annotation, got %q", got.Description)
	}
}

func TestBuildNotificationDerivesGroupedLevelFromAlertLabels(t *testing.T) {
	cfg := &config.Config{
		Render: config.RenderConfig{
			Title:                "监控告警通知",
			LevelFieldCandidates: []string{"severity", "level", "priority"},
			Colors: map[string]string{
				"critical": "red",
				"error":    "volcano",
				"warning":  "orange",
				"info":     "blue",
				"default":  "grey",
			},
		},
	}

	payload := model.AlertmanagerWebhook{
		Status: "firing",
		CommonLabels: map[string]string{
			"alertname": "PodRestarting",
		},
		Alerts: []model.AlertmanagerAlert{
			{
				Status: "firing",
				Labels: map[string]string{
					"alertname": "PodRestarting",
					"severity":  "warning",
				},
				StartsAt: "2026-07-20T14:30:00Z",
			},
			{
				Status: "firing",
				Labels: map[string]string{
					"alertname": "PodRestarting",
					"severity":  "critical",
				},
				StartsAt: "2026-07-20T14:31:00Z",
			},
		},
	}

	got, err := BuildNotification(cfg, payload)
	if err != nil {
		t.Fatalf("BuildNotification returned error: %v", err)
	}

	if got.Level != "critical" {
		t.Fatalf("expected grouped level critical, got %q", got.Level)
	}
	if got.Color != "red" {
		t.Fatalf("expected grouped color red, got %q", got.Color)
	}
}
