package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	consoleimpl "alert-forwarder/internal/apps/console/impl"
	controller "alert-forwarder/internal/apps/forwarding/api"
	service "alert-forwarder/internal/apps/forwarding/impl"
	"alert-forwarder/internal/apps/monitoring"
	monitoringimpl "alert-forwarder/internal/apps/monitoring/impl"
	"alert-forwarder/internal/config"
	"alert-forwarder/internal/logging"
	"alert-forwarder/internal/metrics"
	"alert-forwarder/internal/webauth"
)

var version = "dev"

func main() {
	configPath := flag.String("config", "/app/config.yaml", "path to configuration file")
	listenOverride := flag.String("listen", "", "override listen address from configuration")
	mode := flag.String("mode", "server", "process mode: server or config-sync")
	syncOnce := flag.Bool("sync-once", false, "download and validate one configuration bundle, then exit")
	syncComponent := flag.String("sync-component", "", "component to synchronize: vmagent, vmalert, alertmanager or loki")
	syncDirectory := flag.String("sync-dir", "", "directory used for synchronized configuration files")
	syncURL := flag.String("sync-url", "", "alert-forwarder control plane base URL")
	syncTokenFile := flag.String("sync-token-file", "", "path to the configuration sync bearer token")
	syncReloadURL := flag.String("sync-reload-url", "", "component reload endpoint")
	syncInterval := flag.String("sync-interval", "30s", "configuration polling interval")
	flag.Parse()

	if strings.EqualFold(strings.TrimSpace(*mode), "config-sync") {
		interval, err := time.ParseDuration(strings.TrimSpace(*syncInterval))
		if err != nil || interval <= 0 {
			fmt.Fprintf(os.Stderr, "invalid sync interval %q\n", *syncInterval)
			os.Exit(2)
		}
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		if err := monitoringimpl.RunConfigSync(ctx, monitoring.SyncOptions{
			Component: *syncComponent, Directory: *syncDirectory, BaseURL: *syncURL,
			TokenFile: *syncTokenFile, ReloadURL: *syncReloadURL, Interval: interval, Once: *syncOnce,
		}); err != nil && !errors.Is(err, context.Canceled) {
			fmt.Fprintf(os.Stderr, "configuration sync stopped: %v\n", err)
			os.Exit(1)
		}
		return
	}

	logger := logging.Default()

	cfg, err := config.Load(*configPath)
	if err != nil {
		logger.Error("failed to load config", map[string]any{
			"config_path": *configPath,
			"error":       err.Error(),
		})
		os.Exit(1)
	}

	if strings.TrimSpace(*listenOverride) != "" {
		cfg.Server.Listen = strings.TrimSpace(*listenOverride)
	}

	readTimeout, err := parseDuration(cfg.Server.ReadTimeout)
	if err != nil {
		logger.Error("failed to parse read timeout", map[string]any{
			"config_path": *configPath,
			"error":       err.Error(),
		})
		os.Exit(1)
	}

	writeTimeout, err := parseDuration(cfg.Server.WriteTimeout)
	if err != nil {
		logger.Error("failed to parse write timeout", map[string]any{
			"config_path": *configPath,
			"error":       err.Error(),
		})
		os.Exit(1)
	}

	registry := metrics.New()
	appService := service.New(cfg, service.WithMetrics(registry), service.WithLogger(logger))
	startHistoryCleanupLoop(logger, appService, time.Hour)
	probeContext, stopProbes := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopProbes()
	monitoringimpl.NewMiddlewareProber(
		registry,
		func() monitoring.KubernetesAccess {
			settings := appService.CurrentRuntimeSettings().Inspect.Kubernetes
			return monitoring.KubernetesAccess{
				ConnectionMode:    settings.ConnectionMode,
				URL:                settings.URL,
				BearerToken:        settings.BearerToken,
				CAFile:             settings.CAFile,
				InsecureSkipVerify: settings.InsecureSkipVerify,
				Timeout:            settings.Timeout,
			}
		},
		monitoringimpl.WithProbeLogger(logger),
	).Start(probeContext)
	monitoringService := monitoringimpl.NewController(cfg.Storage.SQLitePath)
	historyRepository := consoleimpl.NewHistoryRepository(cfg.Storage.SQLitePath)

	opts := []controller.Option{
		controller.WithMetrics(registry),
		controller.WithVersion(version),
		controller.WithConfigPath(*configPath),
		controller.WithLogger(logger),
		controller.WithMonitoringController(monitoringService),
		controller.WithConsoleHistory(historyRepository),
	}
	if cfg.Web.Enabled {
		opts = append(opts, controller.WithSessionManager(webauth.NewSessionManager(cfg.Web.SessionSecret)))
	}

	handler := controller.NewServer(
		cfg,
		appService,
		opts...,
	)

	srv := &http.Server{
		Addr:         cfg.Server.Listen,
		Handler:      handler,
		ReadTimeout:  readTimeout,
		WriteTimeout: writeTimeout,
	}

	logger.Info("alert-forwarder listening", map[string]any{
		"listen":      cfg.Server.Listen,
		"version":     version,
		"config_path": *configPath,
	})
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("alert-forwarder stopped", map[string]any{
			"listen": cfg.Server.Listen,
			"error":  err.Error(),
		})
		os.Exit(1)
	}
}

func startHistoryCleanupLoop(logger *logging.Logger, appService *service.Service, interval time.Duration) {
	if logger == nil || appService == nil || interval <= 0 {
		return
	}

	runOnce := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		if err := appService.CleanupExpiredHistory(ctx, time.Now().UTC()); err != nil {
			logger.Warn("cleanup expired history failed", map[string]any{
				"error": err.Error(),
			})
		}
	}

	go func() {
		runOnce()

		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for range ticker.C {
			runOnce()
		}
	}()
}

func parseDuration(raw string) (time.Duration, error) {
	if strings.TrimSpace(raw) == "" {
		return 0, nil
	}

	parsed, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("parse duration %q: %w", raw, err)
	}

	return parsed, nil
}
