package monitoring

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestPromQLCheckReturnsCurrentSeriesCount(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("query") != "up == 0" {
			t.Fatalf("unexpected query: %s", r.URL.Query().Get("query"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"vector","result":[{"metric":{"instance":"a"},"value":[1,"1"]},{"metric":{"instance":"b"},"value":[1,"1"]}]}}`))
	}))
	defer server.Close()

	result, err := TestPromQL(context.Background(), PrometheusAccess{URL: server.URL, Timeout: "2s"}, "up == 0")
	if err != nil {
		t.Fatalf("TestPromQL returned error: %v", err)
	}
	if !result.Success || result.SeriesCount != 2 || result.ResultType != "vector" {
		t.Fatalf("unexpected check result: %#v", result)
	}
}

func TestLogQLCheckUsesLokiInstantQueryEndpoint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/loki/api/v1/query" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if r.URL.Query().Get("query") != `sum(rate({namespace="prod"} |= "error" [5m])) > 1` {
			t.Fatalf("unexpected query: %s", r.URL.Query().Get("query"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"vector","result":[]}}`))
	}))
	defer server.Close()

	result, err := TestLogQL(context.Background(), PrometheusAccess{URL: server.URL, Timeout: "2s"}, `sum(rate({namespace="prod"} |= "error" [5m])) > 1`)
	if err != nil {
		t.Fatalf("TestLogQL returned error: %v", err)
	}
	if !result.Success || result.ResultType != "vector" {
		t.Fatalf("unexpected check result: %#v", result)
	}
}

func TestLoadMetricsQLSuggestionsReturnsSortedUniqueValues(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Fatalf("unexpected authorization header: %q", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/label/__name__/values":
			_, _ = w.Write([]byte(`{"status":"success","data":["up","node_cpu_seconds_total","up",""]}`))
		case "/api/v1/labels":
			_, _ = w.Write([]byte(`{"status":"success","data":["namespace","instance","job","instance"]}`))
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	result, err := LoadMetricsQLSuggestions(context.Background(), PrometheusAccess{
		URL: server.URL, BearerToken: "test-token", Timeout: "2s",
	})
	if err != nil {
		t.Fatalf("LoadMetricsQLSuggestions returned error: %v", err)
	}
	if !reflect.DeepEqual(result.Metrics, []string{"node_cpu_seconds_total", "up"}) {
		t.Fatalf("unexpected metrics: %#v", result.Metrics)
	}
	if !reflect.DeepEqual(result.Labels, []string{"instance", "job", "namespace"}) {
		t.Fatalf("unexpected labels: %#v", result.Labels)
	}
}
