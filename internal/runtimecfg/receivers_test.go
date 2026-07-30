package runtimecfg

import (
	"strings"
	"testing"
)

func TestValidateNotificationSettingsAcceptsFeishuAndEmailDefaults(t *testing.T) {
	settings := DefaultRuntimeSettings(nil)
	settings.NotificationReceivers = []NotificationReceiver{
		{
			ID: "feishu-default", Name: "默认飞书", Type: ReceiverTypeFeishu,
			Enabled: true, Default: true, Timeout: "10s",
			Feishu: FeishuReceiverSettings{Webhook: "https://open.feishu.cn/open-apis/bot/v2/hook/test"},
		},
		{
			ID: "email-default", Name: "默认邮件", Type: ReceiverTypeEmail,
			Enabled: true, Default: true, Timeout: "15s",
			Email: EmailReceiverSettings{Host: "smtp.example.com", Port: 465, From: "alert@example.com", To: []string{"ops@example.com"}, UseTLS: true},
		},
	}
	if err := ValidateNotificationSettings(settings); err != nil {
		t.Fatalf("expected valid notification settings, got %v", err)
	}
}

func TestValidateNotificationSettingsRejectsUnknownProfileReceiver(t *testing.T) {
	settings := DefaultRuntimeSettings(nil)
	settings.RuntimeProfiles = []RuntimeProfile{{
		ID: "cfg-uat", Name: "UAT", Enabled: true, Namespaces: []string{"project-jitu-uat"}, ReceiverIDs: []string{"missing"},
	}}
	err := ValidateNotificationSettings(settings)
	if err == nil || !strings.Contains(err.Error(), "不存在的接收器") {
		t.Fatalf("expected unknown receiver validation error, got %v", err)
	}
}

func TestDisabledReceiverCannotBeDefault(t *testing.T) {
	settings := DefaultRuntimeSettings(nil)
	settings.NotificationReceivers = []NotificationReceiver{{
		ID: "disabled", Name: "停用飞书", Type: ReceiverTypeFeishu, Enabled: false, Default: true, Timeout: "10s",
	}}
	err := ValidateNotificationSettings(settings)
	if err == nil || !strings.Contains(err.Error(), "必须启用") {
		t.Fatalf("expected disabled default receiver validation error, got %v", err)
	}
}
