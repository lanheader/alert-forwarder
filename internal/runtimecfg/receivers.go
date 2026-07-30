package runtimecfg

import (
	"fmt"
	"net/mail"
	"net/url"
	"strings"
	"time"

	"alert-forwarder/internal/config"
)

const (
	ReceiverTypeFeishu = "feishu"
	ReceiverTypeEmail  = "email"
)

func NormalizeNotificationReceiver(receiver NotificationReceiver) NotificationReceiver {
	items := normalizeNotificationReceivers([]NotificationReceiver{receiver})
	if len(items) == 0 {
		return NotificationReceiver{}
	}
	return items[0]
}

func ValidateNotificationSettings(settings RuntimeSettings) error {
	seenIDs := make(map[string]struct{}, len(settings.NotificationReceivers))
	seenNames := make(map[string]struct{}, len(settings.NotificationReceivers))
	for index, receiver := range settings.NotificationReceivers {
		receiver = NormalizeNotificationReceiver(receiver)
		if receiver.ID == "" {
			return fmt.Errorf("notification_receivers[%d].id is required", index)
		}
		if receiver.Name == "" {
			return fmt.Errorf("notification_receivers[%d].name is required", index)
		}
		idKey := strings.ToLower(receiver.ID)
		nameKey := strings.ToLower(receiver.Name)
		if _, ok := seenIDs[idKey]; ok {
			return fmt.Errorf("接收器 ID %q 重复", receiver.ID)
		}
		if _, ok := seenNames[nameKey]; ok {
			return fmt.Errorf("接收器名称 %q 重复", receiver.Name)
		}
		seenIDs[idKey] = struct{}{}
		seenNames[nameKey] = struct{}{}
		if receiver.Default && !receiver.Enabled {
			return fmt.Errorf("默认接收器 %q 必须启用", receiver.Name)
		}
		if _, err := time.ParseDuration(receiver.Timeout); err != nil {
			return fmt.Errorf("接收器 %q 的超时时间无效: %w", receiver.Name, err)
		}
		switch receiver.Type {
		case ReceiverTypeFeishu:
			if receiver.Enabled {
				parsed, err := url.Parse(receiver.Feishu.Webhook)
				if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
					return fmt.Errorf("接收器 %q 的飞书 Webhook 无效", receiver.Name)
				}
			}
		case ReceiverTypeEmail:
			if !receiver.Enabled {
				continue
			}
			if receiver.Email.Host == "" {
				return fmt.Errorf("接收器 %q 的 SMTP 地址不能为空", receiver.Name)
			}
			if receiver.Email.Port <= 0 || receiver.Email.Port > 65535 {
				return fmt.Errorf("接收器 %q 的 SMTP 端口无效", receiver.Name)
			}
			if _, err := mail.ParseAddress(receiver.Email.From); err != nil {
				return fmt.Errorf("接收器 %q 的发件人地址无效", receiver.Name)
			}
			if len(receiver.Email.To) == 0 {
				return fmt.Errorf("接收器 %q 至少需要一个收件人", receiver.Name)
			}
			for _, address := range receiver.Email.To {
				if _, err := mail.ParseAddress(address); err != nil {
					return fmt.Errorf("接收器 %q 的收件人地址 %q 无效", receiver.Name, address)
				}
			}
		default:
			return fmt.Errorf("接收器 %q 的类型 %q 不受支持", receiver.Name, receiver.Type)
		}
	}

	for _, profile := range settings.RuntimeProfiles {
		for _, receiverID := range profile.ReceiverIDs {
			if _, ok := seenIDs[strings.ToLower(strings.TrimSpace(receiverID))]; !ok {
				return fmt.Errorf("告警配置 %q 引用了不存在的接收器 %q", profile.Name, receiverID)
			}
		}
	}
	return nil
}

func (receiver NotificationReceiver) Config() config.ReceiverConfig {
	return config.ReceiverConfig{
		Type:               receiver.Type,
		Webhook:            receiver.Feishu.Webhook,
		Secret:             receiver.Feishu.Secret,
		To:                 cloneStringSlice(receiver.Email.To),
		Timeout:            receiver.Timeout,
		InsecureSkipVerify: receiver.Feishu.InsecureSkipVerify,
		CAFile:             receiver.Feishu.CAFile,
		SMTP: config.SMTPConfig{
			Host:     receiver.Email.Host,
			Port:     receiver.Email.Port,
			Username: receiver.Email.Username,
			Password: receiver.Email.Password,
			From:     receiver.Email.From,
			UseTLS:   receiver.Email.UseTLS,
		},
	}
}
