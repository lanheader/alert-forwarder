package router

import (
	"reflect"
	"testing"

	"alert-forwarder/internal/apps/forwarding/model"
	"alert-forwarder/internal/config"
)

func TestSelectReceiversAppliesDefaultAppendAndOverride(t *testing.T) {
	cfg := &config.Config{
		Providers: config.ProvidersConfig{
			Feishu: config.FeishuProvider{Enabled: true},
			Email:  config.EmailProvider{Enabled: true},
		},
		Receivers: map[string]config.ReceiverConfig{
			"ops_feishu":    {Type: "feishu"},
			"ops_mail":      {Type: "email"},
			"oncall_feishu": {Type: "feishu"},
		},
		Routing: config.RoutingConfig{
			DefaultReceivers: []string{"ops_feishu", "ops_mail"},
			Routes: []config.RouteConfig{
				{
					Name:      "critical_oncall",
					Match:     map[string][]string{"severity": {"critical"}},
					Mode:      "append",
					Receivers: []string{"oncall_feishu"},
				},
				{
					Name:      "resolved_only_ops",
					Match:     map[string][]string{"status": {"resolved"}},
					Mode:      "override",
					Receivers: []string{"ops_feishu"},
				},
			},
		},
	}

	n := model.Notification{
		Status:       "firing",
		CommonLabels: map[string]string{"severity": "critical"},
	}

	receivers, matched := SelectReceivers(cfg, n)

	if !reflect.DeepEqual(receivers, []string{"ops_feishu", "ops_mail", "oncall_feishu"}) {
		t.Fatalf("expected receivers %#v, got %#v", []string{"ops_feishu", "ops_mail", "oncall_feishu"}, receivers)
	}
	if !reflect.DeepEqual(matched, []string{"critical_oncall"}) {
		t.Fatalf("expected matched routes %#v, got %#v", []string{"critical_oncall"}, matched)
	}
}

func TestSelectReceiversUsesExactMatchAndDedupesInOrder(t *testing.T) {
	cfg := &config.Config{
		Providers: config.ProvidersConfig{
			Feishu: config.FeishuProvider{Enabled: true},
			Email:  config.EmailProvider{Enabled: true},
		},
		Receivers: map[string]config.ReceiverConfig{
			"ops_feishu":    {Type: "feishu"},
			"ops_mail":      {Type: "email"},
			"dev_mail":      {Type: "email"},
			"oncall_feishu": {Type: "feishu"},
		},
		Routing: config.RoutingConfig{
			DefaultReceivers: []string{"ops_feishu", "ops_mail"},
			Routes: []config.RouteConfig{
				{
					Name: "prod_apps",
					Match: map[string][]string{
						"namespace": {"prod"},
						"app":       {"order-service", "billing-service"},
					},
					Mode:      "append",
					Receivers: []string{"ops_mail", "dev_mail"},
				},
				{
					Name: "case_sensitive_miss",
					Match: map[string][]string{
						"severity": {"Critical"},
					},
					Mode:      "append",
					Receivers: []string{"oncall_feishu"},
				},
				{
					Name: "resolved_override",
					Match: map[string][]string{
						"status": {"resolved"},
					},
					Mode:      "override",
					Receivers: []string{"ops_feishu"},
				},
			},
		},
	}

	n := model.Notification{
		Status: "resolved",
		CommonLabels: map[string]string{
			"namespace": "prod",
			"app":       "billing-service",
			"severity":  "critical",
		},
	}

	receivers, matched := SelectReceivers(cfg, n)

	if !reflect.DeepEqual(receivers, []string{"ops_feishu"}) {
		t.Fatalf("expected override receivers %#v, got %#v", []string{"ops_feishu"}, receivers)
	}
	if !reflect.DeepEqual(matched, []string{"prod_apps", "resolved_override"}) {
		t.Fatalf("expected matched routes %#v, got %#v", []string{"prod_apps", "resolved_override"}, matched)
	}
}

func TestSelectReceiversSkipsDisabledProvidersInDefaultReceivers(t *testing.T) {
	cfg := &config.Config{
		Providers: config.ProvidersConfig{
			Feishu: config.FeishuProvider{Enabled: false},
			Email:  config.EmailProvider{Enabled: true},
		},
		Receivers: map[string]config.ReceiverConfig{
			"ops_feishu": {Type: "feishu"},
			"ops_mail":   {Type: "email"},
		},
		Routing: config.RoutingConfig{
			DefaultReceivers: []string{"ops_feishu", "ops_mail"},
		},
	}

	n := model.Notification{Status: "firing"}

	receivers, matched := SelectReceivers(cfg, n)

	if !reflect.DeepEqual(receivers, []string{"ops_mail"}) {
		t.Fatalf("expected enabled default receivers %#v, got %#v", []string{"ops_mail"}, receivers)
	}
	if len(matched) != 0 {
		t.Fatalf("expected no matched routes, got %#v", matched)
	}
}

func TestSelectReceiversSkipsDisabledProvidersInRouteReceivers(t *testing.T) {
	cfg := &config.Config{
		Providers: config.ProvidersConfig{
			Feishu: config.FeishuProvider{Enabled: true},
			Email:  config.EmailProvider{Enabled: false},
		},
		Receivers: map[string]config.ReceiverConfig{
			"ops_feishu":    {Type: "feishu"},
			"ops_mail":      {Type: "email"},
			"dev_mail":      {Type: "email"},
			"oncall_feishu": {Type: "feishu"},
		},
		Routing: config.RoutingConfig{
			DefaultReceivers: []string{"ops_feishu", "ops_mail"},
			Routes: []config.RouteConfig{
				{
					Name:      "critical_routes",
					Match:     map[string][]string{"severity": {"critical"}},
					Mode:      "append",
					Receivers: []string{"dev_mail", "oncall_feishu"},
				},
			},
		},
	}

	n := model.Notification{
		Status:       "firing",
		CommonLabels: map[string]string{"severity": "critical"},
	}

	receivers, matched := SelectReceivers(cfg, n)

	if !reflect.DeepEqual(receivers, []string{"ops_feishu", "oncall_feishu"}) {
		t.Fatalf("expected enabled receivers %#v, got %#v", []string{"ops_feishu", "oncall_feishu"}, receivers)
	}
	if !reflect.DeepEqual(matched, []string{"critical_routes"}) {
		t.Fatalf("expected matched routes %#v, got %#v", []string{"critical_routes"}, matched)
	}
}

func TestSelectReceiversFailsClosedForEmptyMatch(t *testing.T) {
	cfg := &config.Config{
		Providers: config.ProvidersConfig{
			Feishu: config.FeishuProvider{Enabled: true},
			Email:  config.EmailProvider{Enabled: true},
		},
		Receivers: map[string]config.ReceiverConfig{
			"ops_feishu":    {Type: "feishu"},
			"oncall_feishu": {Type: "feishu"},
		},
		Routing: config.RoutingConfig{
			DefaultReceivers: []string{"ops_feishu"},
			Routes: []config.RouteConfig{
				{
					Name:      "empty_match_route",
					Match:     map[string][]string{},
					Mode:      "append",
					Receivers: []string{"oncall_feishu"},
				},
				{
					Name:      "nil_match_route",
					Match:     nil,
					Mode:      "append",
					Receivers: []string{"oncall_feishu"},
				},
			},
		},
	}

	n := model.Notification{
		Status:       "firing",
		CommonLabels: map[string]string{"severity": "critical"},
	}

	receivers, matched := SelectReceivers(cfg, n)

	if !reflect.DeepEqual(receivers, []string{"ops_feishu"}) {
		t.Fatalf("expected default receivers only %#v, got %#v", []string{"ops_feishu"}, receivers)
	}
	if len(matched) != 0 {
		t.Fatalf("expected no matched routes, got %#v", matched)
	}
}

func TestSelectReceiversFailsClosedForUnknownRouteMode(t *testing.T) {
	cfg := &config.Config{
		Providers: config.ProvidersConfig{
			Feishu: config.FeishuProvider{Enabled: true},
			Email:  config.EmailProvider{Enabled: true},
		},
		Receivers: map[string]config.ReceiverConfig{
			"ops_feishu":    {Type: "feishu"},
			"oncall_feishu": {Type: "feishu"},
			"ops_mail":      {Type: "email"},
		},
		Routing: config.RoutingConfig{
			DefaultReceivers: []string{"ops_feishu"},
			Routes: []config.RouteConfig{
				{
					Name:      "unknown_mode_route",
					Match:     map[string][]string{"severity": {"critical"}},
					Mode:      "merge",
					Receivers: []string{"oncall_feishu"},
				},
				{
					Name:      "valid_append_route",
					Match:     map[string][]string{"severity": {"critical"}},
					Mode:      "append",
					Receivers: []string{"ops_mail"},
				},
			},
		},
	}

	n := model.Notification{
		Status:       "firing",
		CommonLabels: map[string]string{"severity": "critical"},
	}

	receivers, matched := SelectReceivers(cfg, n)

	if !reflect.DeepEqual(receivers, []string{"ops_feishu", "ops_mail"}) {
		t.Fatalf("expected receivers %#v, got %#v", []string{"ops_feishu", "ops_mail"}, receivers)
	}
	if !reflect.DeepEqual(matched, []string{"valid_append_route"}) {
		t.Fatalf("expected matched routes %#v, got %#v", []string{"valid_append_route"}, matched)
	}
}

func TestSelectReceiversFallsBackToNotificationLevelForGroupedSeverityRoutes(t *testing.T) {
	testCases := []struct {
		name     string
		routeKey string
	}{
		{name: "severity", routeKey: "severity"},
		{name: "level", routeKey: "level"},
		{name: "priority", routeKey: "priority"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &config.Config{
				Providers: config.ProvidersConfig{
					Feishu: config.FeishuProvider{Enabled: true},
					Email:  config.EmailProvider{Enabled: true},
				},
				Receivers: map[string]config.ReceiverConfig{
					"ops_feishu":    {Type: "feishu"},
					"oncall_feishu": {Type: "feishu"},
				},
				Routing: config.RoutingConfig{
					DefaultReceivers: []string{"ops_feishu"},
					Routes: []config.RouteConfig{
						{
							Name:      "grouped_critical",
							Match:     map[string][]string{tc.routeKey: {"critical"}},
							Mode:      "append",
							Receivers: []string{"oncall_feishu"},
						},
					},
				},
			}

			n := model.Notification{
				Status:       "firing",
				Level:        "critical",
				CommonLabels: map[string]string{"cluster": "prod"},
			}

			receivers, matched := SelectReceivers(cfg, n)

			if !reflect.DeepEqual(receivers, []string{"ops_feishu", "oncall_feishu"}) {
				t.Fatalf("expected receivers %#v, got %#v", []string{"ops_feishu", "oncall_feishu"}, receivers)
			}
			if !reflect.DeepEqual(matched, []string{"grouped_critical"}) {
				t.Fatalf("expected matched routes %#v, got %#v", []string{"grouped_critical"}, matched)
			}
		})
	}
}
