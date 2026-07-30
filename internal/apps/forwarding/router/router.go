package router

import (
	"alert-forwarder/internal/apps/forwarding/model"
	"alert-forwarder/internal/config"
)

func SelectReceivers(cfg *config.Config, n model.Notification) ([]string, []string) {
	if cfg == nil {
		return nil, nil
	}

	receivers := append([]string(nil), cfg.Routing.DefaultReceivers...)
	matched := make([]string, 0, len(cfg.Routing.Routes))

	for _, route := range cfg.Routing.Routes {
		if !matches(route.Match, n) {
			continue
		}

		switch route.Mode {
		case "append":
			matched = append(matched, route.Name)
			receivers = append(receivers, route.Receivers...)
		case "override":
			matched = append(matched, route.Name)
			receivers = append([]string(nil), route.Receivers...)
		}
	}

	return enabledReceivers(cfg, dedupe(receivers)), matched
}

func matches(match map[string][]string, n model.Notification) bool {
	if len(match) == 0 {
		return false
	}

	for key, values := range match {
		actual := routeMatchValue(key, n)

		if actual == "" {
			return false
		}

		matched := false
		for _, expected := range values {
			if actual == expected {
				matched = true
				break
			}
		}

		if !matched {
			return false
		}
	}

	return true
}

func routeMatchValue(key string, n model.Notification) string {
	if key == "status" {
		return n.Status
	}

	if actual := n.CommonLabels[key]; actual != "" {
		return actual
	}

	if isLevelRouteKey(key) {
		return n.Level
	}

	return ""
}

func isLevelRouteKey(key string) bool {
	switch key {
	case "severity", "level", "priority":
		return true
	default:
		return false
	}
}

func dedupe(receivers []string) []string {
	seen := make(map[string]struct{}, len(receivers))
	result := make([]string, 0, len(receivers))

	for _, receiver := range receivers {
		if _, ok := seen[receiver]; ok {
			continue
		}
		seen[receiver] = struct{}{}
		result = append(result, receiver)
	}

	return result
}

func enabledReceivers(cfg *config.Config, receivers []string) []string {
	result := make([]string, 0, len(receivers))

	for _, receiverName := range receivers {
		receiver, ok := cfg.Receivers[receiverName]
		if !ok {
			continue
		}

		switch receiver.Type {
		case "feishu":
			if !cfg.Providers.Feishu.Enabled {
				continue
			}
		case "email":
			if !cfg.Providers.Email.Enabled {
				continue
			}
		default:
			continue
		}

		result = append(result, receiverName)
	}

	return result
}
