package impl

import (
	"context"
	"fmt"
	"strings"
	"time"

	model "alert-forwarder/internal/apps/forwarding"
	"alert-forwarder/internal/config"
	"alert-forwarder/internal/runtimecfg"
	"alert-forwarder/internal/storage"
)

func (s *Service) persistAlertEvent(
	requestID string,
	notification model.Notification,
	payload model.AlertmanagerWebhook,
	config alertConfigSelection,
) *int64 {
	if s == nil || s.alertsRepo == nil {
		return nil
	}

	storageCtx, cancel := s.newStorageContext()
	defer cancel()

	now := time.Now().UTC()
	retentionDays := s.currentRuntimeSettings().RetentionDays
	if retentionDays <= 0 {
		retentionDays = runtimecfg.DefaultRuntimeSettings(s.cfg).RetentionDays
	}

	eventID, err := s.alertsRepo.InsertEvent(storageCtx, storage.AlertEvent{
		RequestID:    requestID,
		Source:       notification.Source,
		Status:       notification.Status,
		Level:        notification.Level,
		ConfigID:     config.ID,
		ConfigName:   config.Name,
		AlertName:    alertLabelValue(notification, payload, "alertname"),
		ClusterName:  alertLabelValue(notification, payload, "cluster_name", "cluster"),
		Namespace:    alertLabelValue(notification, payload, "namespace"),
		App:          alertLabelValue(notification, payload, "app"),
		Instance:     alertLabelValue(notification, payload, "instance"),
		Summary:      notification.Summary,
		Description:  notification.Description,
		StartsAt:     notification.StartsAt,
		EndsAt:       notification.EndsAt,
		GeneratorURL: notification.GeneratorURL,
		RawPayload:   payload,
		CreatedAt:    now,
		ExpireAt:     now.AddDate(0, 0, retentionDays),
	})
	if err != nil {
		s.logger.Warn("persist alert event failed", map[string]any{
			"request_id": requestID,
			"error":      err.Error(),
		})
		return nil
	}

	return &eventID
}

func (s *Service) persistDeliveryAttempt(
	requestID string,
	alertEventID *int64,
	receiverName string,
	receiver config.ReceiverConfig,
	providerPayload map[string]any,
	deliveryErr error,
) {
	if s == nil || s.alertsRepo == nil || alertEventID == nil {
		return
	}

	storageCtx, cancel := s.newStorageContext()
	defer cancel()

	errorMessage := ""
	if deliveryErr != nil {
		errorMessage = sanitizeDeliveryError(deliveryErr, receiver)
	}

	if err := s.alertsRepo.InsertDeliveryAttempt(storageCtx, storage.DeliveryAttempt{
		AlertEventID:    alertEventID,
		Provider:        receiver.Type,
		ReceiverName:    receiverName,
		Success:         deliveryErr == nil,
		ErrorMessage:    errorMessage,
		ProviderPayload: providerPayload,
		DeliveredAt:     time.Now().UTC(),
		IsTestSend:      false,
	}); err != nil {
		s.logger.Warn("persist delivery attempt failed", map[string]any{
			"request_id": requestID,
			"receiver":   receiverName,
			"provider":   receiver.Type,
			"error":      err.Error(),
		})
	}
}

// CleanupExpiredHistory 供后续后台定时任务显式触发历史数据清理。
func (s *Service) CleanupExpiredHistory(ctx context.Context, now time.Time) error {
	if s == nil {
		return fmt.Errorf("service is required")
	}
	if s.alertsRepo == nil {
		return nil
	}

	storageCtx, cancel := s.newStorageContext()
	defer cancel()

	return s.alertsRepo.CleanupExpired(storageCtx, now)
}

func (s *Service) newStorageContext() (context.Context, context.CancelFunc) {
	timeout := s.storageOpTimeout
	if timeout <= 0 {
		timeout = defaultStorageOpTimeout
	}

	return context.WithTimeout(context.Background(), timeout)
}

func newAlertsRepo(cfg *config.Config) (*storage.AlertsRepo, error) {
	if cfg == nil {
		return nil, fmt.Errorf("config is required")
	}

	sqlitePath := strings.TrimSpace(cfg.Storage.SQLitePath)
	if sqlitePath == "" {
		return nil, nil
	}

	db, err := storage.OpenSQLite(sqlitePath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	if err := storage.Migrate(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate sqlite: %w", err)
	}

	return storage.NewAlertsRepo(db), nil
}
