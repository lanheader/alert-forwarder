package monitoring

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"alert-forwarder/internal/logging"
	"alert-forwarder/internal/metrics"
)

type ProbeAccessProvider func() KubernetesAccess

type MiddlewareProber struct {
	registry       *metrics.Registry
	logger         *logging.Logger
	accessProvider ProbeAccessProvider
	interval       time.Duration
	probeTimeout   time.Duration
	httpClient     *http.Client
}

type MiddlewareProberOption func(*MiddlewareProber)

func NewMiddlewareProber(registry *metrics.Registry, accessProvider ProbeAccessProvider, opts ...MiddlewareProberOption) *MiddlewareProber {
	prober := &MiddlewareProber{
		registry:       registry,
		logger:         logging.Default(),
		accessProvider: accessProvider,
		interval:       30 * time.Second,
		probeTimeout:   5 * time.Second,
	}
	for _, opt := range opts {
		opt(prober)
	}
	if prober.httpClient == nil {
		prober.httpClient = &http.Client{Timeout: prober.probeTimeout}
	}
	return prober
}

func WithProbeLogger(logger *logging.Logger) MiddlewareProberOption {
	return func(p *MiddlewareProber) {
		p.logger = logger
	}
}

func WithProbeInterval(interval time.Duration) MiddlewareProberOption {
	return func(p *MiddlewareProber) {
		if interval > 0 {
			p.interval = interval
		}
	}
}

func WithProbeTimeout(timeout time.Duration) MiddlewareProberOption {
	return func(p *MiddlewareProber) {
		if timeout > 0 {
			p.probeTimeout = timeout
			p.httpClient = &http.Client{Timeout: timeout}
		}
	}
}

func (p *MiddlewareProber) Start(ctx context.Context) {
	if p == nil || p.registry == nil || p.accessProvider == nil {
		return
	}

	go func() {
		p.runOnce(ctx)

		ticker := time.NewTicker(p.interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				p.runOnce(ctx)
			}
		}
	}()
}

func (p *MiddlewareProber) runOnce(parent context.Context) {
	access := p.accessProvider()
	client, err := NewKubernetesClient(access)
	if err != nil {
		p.logger.Warn("middleware probe kubernetes client init failed", map[string]any{
			"error": err.Error(),
		})
		return
	}

	ctx, cancel := context.WithTimeout(parent, p.interval)
	defer cancel()

	targets, err := client.ListMiddlewareProbeTargets(ctx)
	if err != nil {
		p.logger.Warn("middleware probe target discovery failed", map[string]any{
			"error": err.Error(),
		})
		return
	}

	p.registry.ResetComponentProbes()
	for _, target := range targets {
		statusCode, duration, success := p.probeTarget(ctx, target)
		p.registry.ObserveComponentProbe(
			target.Category,
			target.Name,
			target.Application,
			target.Environment,
			target.Namespace,
			target.RouteScope,
			target.WorkloadType,
			target.MiddlewareType,
			target.Mode,
			target.URL(),
			success,
			statusCode,
			duration,
		)
	}

	p.logger.Info("middleware probe cycle completed", map[string]any{
		"target_count": len(targets),
	})
}

func (p *MiddlewareProber) probeTarget(parent context.Context, target MiddlewareProbeTarget) (int, time.Duration, bool) {
	start := time.Now()
	ctx, cancel := context.WithTimeout(parent, p.probeTimeout)
	defer cancel()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target.URL(), nil)
	if err != nil {
		return 0, time.Since(start), false
	}
	request.Header.Set("User-Agent", "alert-forwarder-middleware-prober/1.0")

	response, err := p.httpClient.Do(request)
	if err != nil {
		return 0, time.Since(start), false
	}
	defer response.Body.Close()

	statusCode := response.StatusCode
	success := statusCode >= 200 && statusCode < 400
	return statusCode, time.Since(start), success
}

func (t MiddlewareProbeTarget) URL() string {
	host := strings.TrimSpace(t.Host)
	path := strings.TrimSpace(t.Path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return fmt.Sprintf("%s://%s:%d%s", firstNonEmpty(strings.TrimSpace(t.Scheme), "http"), host, t.Port, path)
}
