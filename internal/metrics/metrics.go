package metrics

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const contentType = "text/plain; version=0.0.4; charset=utf-8"

type Registry struct {
	mu sync.RWMutex

	requests        map[requestKey]uint64
	alertsTotal     uint64
	notifications   map[notificationKey]uint64
	failures        map[failureKey]uint64
	componentProbes map[componentProbeKey]componentProbeValue

	durationBuckets []float64
	durationCounts  []uint64
	durationCount   uint64
	durationSum     float64
}

type requestKey struct {
	Method string
	Path   string
	Status string
}

type notificationKey struct {
	Provider string
	Receiver string
	Status   string
}

type failureKey struct {
	Provider string
	Receiver string
}

type componentProbeKey struct {
	Category       string
	Name           string
	Application    string
	Environment    string
	Namespace      string
	RouteScope     string
	WorkloadType   string
	MiddlewareType string
	Mode           string
	Target         string
}

type componentProbeValue struct {
	Success    float64
	StatusCode float64
	Duration   float64
	CheckedAt  float64
}

func New() *Registry {
	buckets := []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}

	return &Registry{
		requests:        make(map[requestKey]uint64),
		notifications:   make(map[notificationKey]uint64),
		failures:        make(map[failureKey]uint64),
		componentProbes: make(map[componentProbeKey]componentProbeValue),
		durationBuckets: buckets,
		durationCounts:  make([]uint64, len(buckets)),
	}
}

func (r *Registry) ObserveRequest(path, method string, statusCode int, duration time.Duration) {
	if r == nil {
		return
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	r.requests[requestKey{
		Method: firstNonEmpty(method, "UNKNOWN"),
		Path:   firstNonEmpty(path, "/"),
		Status: strconv.Itoa(statusCode),
	}]++

	seconds := duration.Seconds()
	r.durationCount++
	r.durationSum += seconds

	for idx, bucket := range r.durationBuckets {
		if seconds <= bucket {
			r.durationCounts[idx]++
		}
	}
}

func (r *Registry) ObserveAlerts(count int) {
	if r == nil || count <= 0 {
		return
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	r.alertsTotal += uint64(count)
}

func (r *Registry) ObserveNotification(provider, receiver, status string) {
	if r == nil {
		return
	}

	provider = firstNonEmpty(provider, "unknown")
	receiver = firstNonEmpty(receiver, "unknown")
	status = firstNonEmpty(status, "unknown")

	r.mu.Lock()
	defer r.mu.Unlock()

	r.notifications[notificationKey{
		Provider: provider,
		Receiver: receiver,
		Status:   status,
	}]++

	if status == "failed" {
		r.failures[failureKey{
			Provider: provider,
			Receiver: receiver,
		}]++
	}
}

func (r *Registry) ObserveComponentProbe(category, name, application, environment, namespace, routeScope, workloadType, middlewareType, mode, target string, success bool, statusCode int, duration time.Duration) {
	if r == nil {
		return
	}
	key := componentProbeKey{
		Category:       firstNonEmpty(category, "middleware"),
		Name:           firstNonEmpty(name, "unknown"),
		Application:    firstNonEmpty(application, "unknown"),
		Environment:    firstNonEmpty(environment, "unknown"),
		Namespace:      firstNonEmpty(namespace, "unknown"),
		RouteScope:     firstNonEmpty(routeScope, "unknown"),
		WorkloadType:   firstNonEmpty(workloadType, "middleware"),
		MiddlewareType: firstNonEmpty(middlewareType, "unknown"),
		Mode:           firstNonEmpty(mode, "http"),
		Target:         firstNonEmpty(target, "unknown"),
	}
	value := componentProbeValue{
		Success:    0,
		StatusCode: float64(statusCode),
		Duration:   duration.Seconds(),
		CheckedAt:  float64(time.Now().Unix()),
	}
	if success {
		value.Success = 1
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	r.componentProbes[key] = value
}

func (r *Registry) ResetComponentProbes() {
	if r == nil {
		return
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	r.componentProbes = make(map[componentProbeKey]componentProbeValue)
}

func (r *Registry) Handler() http.Handler {
	if r == nil {
		r = New()
	}

	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", contentType)
		_, _ = w.Write([]byte(r.Exposition()))
	})
}

func (r *Registry) Exposition() string {
	if r == nil {
		return ""
	}

	r.mu.RLock()
	requests := make(map[requestKey]uint64, len(r.requests))
	for key, value := range r.requests {
		requests[key] = value
	}

	notifications := make(map[notificationKey]uint64, len(r.notifications))
	for key, value := range r.notifications {
		notifications[key] = value
	}

	failures := make(map[failureKey]uint64, len(r.failures))
	for key, value := range r.failures {
		failures[key] = value
	}

	alertsTotal := r.alertsTotal
	durationBuckets := append([]float64(nil), r.durationBuckets...)
	durationCounts := append([]uint64(nil), r.durationCounts...)
	durationCount := r.durationCount
	durationSum := r.durationSum
	componentProbes := make(map[componentProbeKey]componentProbeValue, len(r.componentProbes))
	for key, value := range r.componentProbes {
		componentProbes[key] = value
	}
	r.mu.RUnlock()

	var b strings.Builder

	writeMetricHeader(&b, "alert_forwarder_requests_total", "counter", "Total number of HTTP requests handled.")
	requestKeys := make([]requestKey, 0, len(requests))
	for key := range requests {
		requestKeys = append(requestKeys, key)
	}
	sort.Slice(requestKeys, func(i, j int) bool {
		if requestKeys[i].Path != requestKeys[j].Path {
			return requestKeys[i].Path < requestKeys[j].Path
		}
		if requestKeys[i].Method != requestKeys[j].Method {
			return requestKeys[i].Method < requestKeys[j].Method
		}
		return requestKeys[i].Status < requestKeys[j].Status
	})
	for _, key := range requestKeys {
		writeMetricLine(&b, "alert_forwarder_requests_total", map[string]string{
			"method": key.Method,
			"path":   key.Path,
			"status": key.Status,
		}, formatUint(requests[key]))
	}

	writeMetricHeader(&b, "alert_forwarder_alerts_total", "counter", "Total number of alerts accepted from Alertmanager.")
	writeMetricLine(&b, "alert_forwarder_alerts_total", nil, formatUint(alertsTotal))

	writeMetricHeader(&b, "alert_forwarder_notifications_total", "counter", "Total number of notification delivery attempts by provider, receiver, and status.")
	notificationKeys := make([]notificationKey, 0, len(notifications))
	for key := range notifications {
		notificationKeys = append(notificationKeys, key)
	}
	sort.Slice(notificationKeys, func(i, j int) bool {
		if notificationKeys[i].Provider != notificationKeys[j].Provider {
			return notificationKeys[i].Provider < notificationKeys[j].Provider
		}
		if notificationKeys[i].Receiver != notificationKeys[j].Receiver {
			return notificationKeys[i].Receiver < notificationKeys[j].Receiver
		}
		return notificationKeys[i].Status < notificationKeys[j].Status
	})
	for _, key := range notificationKeys {
		writeMetricLine(&b, "alert_forwarder_notifications_total", map[string]string{
			"provider": key.Provider,
			"receiver": key.Receiver,
			"status":   key.Status,
		}, formatUint(notifications[key]))
	}

	writeMetricHeader(&b, "alert_forwarder_notification_failures_total", "counter", "Total number of failed notification deliveries.")
	failureKeys := make([]failureKey, 0, len(failures))
	for key := range failures {
		failureKeys = append(failureKeys, key)
	}
	sort.Slice(failureKeys, func(i, j int) bool {
		if failureKeys[i].Provider != failureKeys[j].Provider {
			return failureKeys[i].Provider < failureKeys[j].Provider
		}
		return failureKeys[i].Receiver < failureKeys[j].Receiver
	})
	for _, key := range failureKeys {
		writeMetricLine(&b, "alert_forwarder_notification_failures_total", map[string]string{
			"provider": key.Provider,
			"receiver": key.Receiver,
		}, formatUint(failures[key]))
	}

	writeMetricHeader(&b, "alert_forwarder_request_duration_seconds", "histogram", "Duration of HTTP requests.")
	for idx, bucket := range durationBuckets {
		writeMetricLine(&b, "alert_forwarder_request_duration_seconds_bucket", map[string]string{
			"le": formatFloat(bucket),
		}, formatUint(durationCounts[idx]))
	}
	writeMetricLine(&b, "alert_forwarder_request_duration_seconds_bucket", map[string]string{
		"le": "+Inf",
	}, formatUint(durationCount))
	writeMetricLine(&b, "alert_forwarder_request_duration_seconds_sum", nil, formatFloat(durationSum))
	writeMetricLine(&b, "alert_forwarder_request_duration_seconds_count", nil, formatUint(durationCount))

	writeMetricHeader(&b, "alert_forwarder_component_probe_success", "gauge", "Latest component HTTP probe success state.")
	keys := make([]componentProbeKey, 0, len(componentProbes))
	for key := range componentProbes {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].Namespace != keys[j].Namespace {
			return keys[i].Namespace < keys[j].Namespace
		}
		if keys[i].Application != keys[j].Application {
			return keys[i].Application < keys[j].Application
		}
		return keys[i].Target < keys[j].Target
	})
	for _, key := range keys {
		value := componentProbes[key]
		labels := map[string]string{
			"category":        key.Category,
			"name":            key.Name,
			"application":     key.Application,
			"environment":     key.Environment,
			"namespace":       key.Namespace,
			"route_scope":     key.RouteScope,
			"workload_type":   key.WorkloadType,
			"middleware_type": key.MiddlewareType,
			"mode":            key.Mode,
			"target":          key.Target,
		}
		writeMetricLine(&b, "alert_forwarder_component_probe_success", labels, formatFloat(value.Success))
		writeMetricLine(&b, "alert_forwarder_component_probe_status_code", labels, formatFloat(value.StatusCode))
		writeMetricLine(&b, "alert_forwarder_component_probe_duration_seconds", labels, formatFloat(value.Duration))
		writeMetricLine(&b, "alert_forwarder_component_probe_timestamp", labels, formatFloat(value.CheckedAt))
	}

	return b.String()
}

func writeMetricHeader(b *strings.Builder, name, metricType, help string) {
	fmt.Fprintf(b, "# HELP %s %s\n", name, help)
	fmt.Fprintf(b, "# TYPE %s %s\n", name, metricType)
}

func writeMetricLine(b *strings.Builder, name string, labels map[string]string, value string) {
	b.WriteString(name)
	if len(labels) > 0 {
		keys := make([]string, 0, len(labels))
		for key := range labels {
			keys = append(keys, key)
		}
		sort.Strings(keys)

		b.WriteByte('{')
		for idx, key := range keys {
			if idx > 0 {
				b.WriteByte(',')
			}
			fmt.Fprintf(b, `%s="%s"`, key, escapeLabelValue(labels[key]))
		}
		b.WriteByte('}')
	}
	b.WriteByte(' ')
	b.WriteString(value)
	b.WriteByte('\n')
}

func escapeLabelValue(value string) string {
	replacer := strings.NewReplacer(`\`, `\\`, "\n", `\n`, `"`, `\"`)
	return replacer.Replace(value)
}

func formatFloat(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

func formatUint(value uint64) string {
	return strconv.FormatUint(value, 10)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}

	return ""
}
