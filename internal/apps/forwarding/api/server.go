package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"net/url"
	"strings"
	"time"

	"alert-forwarder/internal/apps/console"
	consoleapi "alert-forwarder/internal/apps/console/api"
	model "alert-forwarder/internal/apps/forwarding"
	"alert-forwarder/internal/apps/monitoring"
	"alert-forwarder/internal/config"
	"alert-forwarder/internal/logging"
	"alert-forwarder/internal/metrics"
	"alert-forwarder/internal/webauth"
)

type Service interface {
	Handle(ctx context.Context, payload model.AlertmanagerWebhook, rawQuery url.Values) (model.DeliveryResult, error)
}

type Option func(*server)

type server struct {
	cfg        *config.Config
	svc        Service
	version    string
	configPath string
	metrics    *metrics.Registry
	logger     *logging.Logger
	sessions   *webauth.SessionManager
	monitoring monitoring.Service
	history    console.HistoryRepository
}

type statusRecorder struct {
	http.ResponseWriter
	statusCode int
}

func WithVersion(version string) Option {
	return func(s *server) {
		s.version = version
	}
}

func WithConfigPath(path string) Option {
	return func(s *server) {
		s.configPath = path
	}
}

func WithMetrics(registry *metrics.Registry) Option {
	return func(s *server) {
		s.metrics = registry
	}
}

func WithLogger(logger *logging.Logger) Option {
	return func(s *server) {
		s.logger = logger
	}
}

func WithSessionManager(sessionManager *webauth.SessionManager) Option {
	return func(s *server) {
		s.sessions = sessionManager
	}
}

func WithMonitoringController(controller monitoring.Service) Option {
	return func(s *server) {
		s.monitoring = controller
	}
}

func WithConsoleHistory(repository console.HistoryRepository) Option {
	return func(s *server) {
		s.history = repository
	}
}

func NewServer(cfg *config.Config, svc Service, opts ...Option) http.Handler {
	if cfg == nil {
		cfg = &config.Config{}
	}

	s := &server{
		cfg:     cfg,
		svc:     svc,
		version: "dev",
		metrics: metrics.New(),
		logger:  logging.Default(),
	}
	for _, opt := range opts {
		opt(s)
	}

	if s.metrics == nil {
		s.metrics = metrics.New()
	}
	if s.logger == nil {
		s.logger = logging.Default()
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.handleHealthz)
	mux.HandleFunc("/readyz", s.handleReadyz)
	mux.HandleFunc("/status", s.handleStatus)
	mux.Handle("/metrics", s.metrics.Handler())
	mux.HandleFunc("/prometheusalert", s.handlePrometheusAlert)
	mux.HandleFunc("/api/config/v1/bundle/", s.handleMonitoringBundle)
	mux.HandleFunc("/api/config/v1/vmagent/scrape.yml", s.handleMonitoringConfigDocument)
	mux.HandleFunc("/api/config/v1/vmalert/rules.yml", s.handleMonitoringConfigDocument)
	mux.HandleFunc("/api/config/v1/http-sd/", s.handleMonitoringHTTPDiscovery)

	if s.cfg.Web.Enabled {
		if s.sessions == nil {
			s.sessions = webauth.NewSessionManager(s.cfg.Web.SessionSecret)
		}
		webService, ok := svc.(console.Service)
		if !ok {
			panic("httpapi: web-enabled server requires a service that implements console.Service")
		}
		consoleapi.RegisterWebUI(mux, consoleapi.Deps{
			AdminUsername:     s.cfg.Web.AdminUsername,
			AdminPasswordHash: s.cfg.Web.AdminPasswordHash,
			SessionManager:    s.sessions,
			Config:            s.cfg,
			Service:           webService,
			Monitoring:        s.monitoring,
			History:           s.history,
		})
	}

	return instrument(s.metrics, mux)
}

func (r *statusRecorder) WriteHeader(statusCode int) {
	r.statusCode = statusCode
	r.ResponseWriter.WriteHeader(statusCode)
}

func instrument(registry *metrics.Registry, next http.Handler) http.Handler {
	if registry == nil {
		return next
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		recorder := &statusRecorder{
			ResponseWriter: w,
			statusCode:     http.StatusOK,
		}

		next.ServeHTTP(recorder, r)
		registry.ObserveRequest(r.URL.Path, r.Method, recorder.statusCode, time.Since(start))
	})
}

func requestIDFromHeaderOrGenerate(r *http.Request) string {
	requestID := strings.TrimSpace(r.Header.Get("X-Request-Id"))
	if requestID != "" {
		return requestID
	}

	var raw [12]byte
	if _, err := rand.Read(raw[:]); err == nil {
		return hex.EncodeToString(raw[:])
	}

	return hex.EncodeToString([]byte(time.Now().UTC().Format("150405.000000000")))
}
