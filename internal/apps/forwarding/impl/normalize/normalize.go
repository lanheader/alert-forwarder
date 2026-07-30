package normalize

import (
	"fmt"
	"strings"
	"time"

	model "alert-forwarder/internal/apps/forwarding"
	"alert-forwarder/internal/config"
)

var defaultLevelFieldCandidates = []string{"severity", "level", "priority"}
var levelPrecedence = map[string]int{
	"critical": 4,
	"error":    3,
	"warning":  2,
	"info":     1,
}

func BuildNotification(cfg *config.Config, payload model.AlertmanagerWebhook) (model.Notification, error) {
	alerts := make([]model.NormalizedAlert, 0, len(payload.Alerts))

	var startsAt time.Time
	var endsAt time.Time
	var generatorURL string

	for idx, alert := range payload.Alerts {
		normalized, err := normalizeAlert(alert)
		if err != nil {
			return model.Notification{}, fmt.Errorf("normalize alert %d: %w", idx, err)
		}

		alerts = append(alerts, normalized)

		if !normalized.StartsAt.IsZero() && (startsAt.IsZero() || normalized.StartsAt.Before(startsAt)) {
			startsAt = normalized.StartsAt
		}
		if !normalized.EndsAt.IsZero() && (endsAt.IsZero() || normalized.EndsAt.After(endsAt)) {
			endsAt = normalized.EndsAt
		}
		if generatorURL == "" {
			generatorURL = normalized.GeneratorURL
		}
	}

	level := deriveLevel(cfg, payload.CommonLabels, alerts)

	return model.Notification{
		Source:            "alertmanager",
		Status:            payload.Status,
		AlertCount:        len(payload.Alerts),
		RawWebhook:        payload,
		CommonLabels:      cloneStringMap(payload.CommonLabels),
		CommonAnnotations: cloneStringMap(payload.CommonAnnotations),
		Alerts:            alerts,
		Level:             level,
		Color:             deriveColor(cfg, payload.Status, level),
		Title:             buildTitle(cfg),
		Summary:           deriveSummary(payload.CommonAnnotations, alerts),
		Description:       deriveDescription(payload.CommonAnnotations, alerts),
		StartsAt:          startsAt,
		EndsAt:            endsAt,
		GeneratorURL:      generatorURL,
	}, nil
}

func normalizeAlert(alert model.AlertmanagerAlert) (model.NormalizedAlert, error) {
	startsAt, err := parseAlertTime(alert.StartsAt)
	if err != nil {
		return model.NormalizedAlert{}, fmt.Errorf("parse startsAt: %w", err)
	}

	endsAt, err := parseAlertTime(alert.EndsAt)
	if err != nil {
		return model.NormalizedAlert{}, fmt.Errorf("parse endsAt: %w", err)
	}

	return model.NormalizedAlert{
		Status:       alert.Status,
		Labels:       cloneStringMap(alert.Labels),
		Annotations:  cloneStringMap(alert.Annotations),
		StartsAt:     startsAt,
		EndsAt:       endsAt,
		GeneratorURL: alert.GeneratorURL,
		Fingerprint:  alert.Fingerprint,
	}, nil
}

func parseAlertTime(value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, nil
	}

	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}, err
	}

	return parsed, nil
}

func deriveLevel(cfg *config.Config, labels map[string]string, alerts []model.NormalizedAlert) string {
	candidates := defaultLevelFieldCandidates
	if cfg != nil && len(cfg.Render.LevelFieldCandidates) > 0 {
		candidates = cfg.Render.LevelFieldCandidates
	}

	for _, candidate := range candidates {
		if labels[candidate] != "" {
			return labels[candidate]
		}
	}

	for _, candidate := range candidates {
		bestLevel := ""
		bestRank := 0

		for _, alert := range alerts {
			level := alert.Labels[candidate]
			if level == "" {
				continue
			}

			rank := levelRank(level)
			if bestLevel == "" || rank > bestRank || (rank == bestRank && rank == 0 && lexicalLess(level, bestLevel)) {
				bestLevel = level
				bestRank = rank
			}
		}

		if bestLevel != "" {
			return bestLevel
		}
	}

	return "info"
}

func levelRank(level string) int {
	return levelPrecedence[strings.ToLower(level)]
}

func lexicalLess(left, right string) bool {
	return strings.ToLower(left) < strings.ToLower(right)
}

func deriveColor(cfg *config.Config, status, level string) string {
	if cfg == nil {
		return ""
	}

	colors := cfg.Render.Colors
	if status == "resolved" && colors["resolved"] != "" {
		return colors["resolved"]
	}
	if colors[level] != "" {
		return colors[level]
	}
	return colors["default"]
}

func buildTitle(cfg *config.Config) string {
	if cfg == nil {
		return ""
	}

	return cfg.Render.Title
}

func deriveSummary(commonAnnotations map[string]string, alerts []model.NormalizedAlert) string {
	if commonAnnotations["summary"] != "" {
		return commonAnnotations["summary"]
	}
	if len(alerts) == 0 {
		return ""
	}
	if alerts[0].Annotations["summary"] != "" {
		return alerts[0].Annotations["summary"]
	}
	return alerts[0].Labels["alertname"]
}

func deriveDescription(commonAnnotations map[string]string, alerts []model.NormalizedAlert) string {
	if commonAnnotations["description"] != "" {
		return commonAnnotations["description"]
	}
	if len(alerts) == 0 {
		return ""
	}
	return alerts[0].Annotations["description"]
}

func cloneStringMap(src map[string]string) map[string]string {
	if src == nil {
		return nil
	}

	dst := make(map[string]string, len(src))
	for key, value := range src {
		dst[key] = value
	}

	return dst
}
