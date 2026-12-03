package plugin

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

func TestFetchWithBodyContract(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/report" || r.URL.Query().Get("cursor") != "next" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.String())
		}
		if r.Header.Get("X-API-Key") != "test-key" || r.Header.Get("Accept") != "application/json" || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("unexpected request headers: %v", r.Header)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil || string(body) != `{"clusterIds":["cluster-1"]}` {
			t.Errorf("body = %q, error = %v", body, err)
		}
		_, _ = io.WriteString(w, `{"value":"decoded"}`)
	}))
	defer server.Close()
	ds := Datasource{host: server.URL, apiKey: "test-key", client: server.Client()}
	var output struct {
		Value string `json:"value"`
	}
	status, err := ds.fetchWithBody(context.Background(), http.MethodPost, "/report", url.Values{"cursor": {"next"}}, bytes.NewBufferString(`{"clusterIds":["cluster-1"]}`), &output)
	if err != nil || status != backend.StatusOK || output.Value != "decoded" {
		t.Fatalf("fetch returned status %v, output %+v, error %v", status, output, err)
	}
}

func TestFetchWithBodyErrorsAreDownstream(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/unauthorized":
			w.WriteHeader(http.StatusUnauthorized)
		case "/forbidden":
			w.WriteHeader(http.StatusForbidden)
		case "/limited":
			w.WriteHeader(http.StatusTooManyRequests)
		case "/unavailable":
			w.WriteHeader(http.StatusServiceUnavailable)
		case "/invalid-json":
			_, _ = io.WriteString(w, `{`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	ds := Datasource{host: server.URL, apiKey: "test-key", client: server.Client()}
	for _, test := range []struct {
		path   string
		status backend.Status
	}{
		{path: "/unauthorized", status: backend.StatusUnauthorized},
		{path: "/forbidden", status: backend.StatusForbidden},
		{path: "/limited", status: backend.StatusBadGateway},
		{path: "/unavailable", status: backend.StatusBadGateway},
		{path: "/invalid-json", status: backend.StatusBadGateway},
	} {
		t.Run(test.path, func(t *testing.T) {
			status, err := ds.fetch(context.Background(), http.MethodGet, test.path, nil, &map[string]any{})
			if err == nil || status != test.status {
				t.Fatalf("status = %v, error = %v; want %v", status, err, test.status)
			}
			if !backend.IsDownstreamError(err) {
				t.Fatalf("error %T is not classified as downstream", err)
			}
		})
	}
}

func TestFetchWithBodyCancellationAndTimeout(t *testing.T) {
	for _, test := range []struct {
		name     string
		timeout  time.Duration
		cancel   bool
		expected error
	}{
		{name: "cancellation", cancel: true, expected: context.Canceled},
		{name: "client timeout", timeout: 50 * time.Millisecond, expected: context.DeadlineExceeded},
	} {
		t.Run(test.name, func(t *testing.T) {
			started := make(chan struct{})
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				close(started)
				<-r.Context().Done()
			}))
			defer server.Close()
			client := server.Client()
			client.Timeout = test.timeout
			ds := Datasource{host: server.URL, apiKey: "test-key", client: client}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			type result struct {
				status backend.Status
				err    error
			}
			done := make(chan result, 1)
			go func() {
				status, err := ds.fetch(ctx, http.MethodGet, "/slow", nil, &map[string]any{})
				done <- result{status, err}
			}()
			select {
			case <-started:
			case <-time.After(2 * time.Second):
				t.Fatal("request did not start")
			}
			if test.cancel {
				cancel()
			}
			select {
			case got := <-done:
				if got.status != backend.StatusBadGateway || !errors.Is(got.err, test.expected) {
					t.Fatalf("status = %v, error = %v; want %v", got.status, got.err, test.expected)
				}
				if !backend.IsDownstreamError(got.err) {
					t.Fatal("transport error is not classified as downstream")
				}
			case <-time.After(2 * time.Second):
				t.Fatal("request did not stop")
			}
		})
	}
}

func TestQueryDataErrorSources(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()
	start := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		name        string
		apiKey      string
		query       string
		status      backend.Status
		errorSource backend.ErrorSource
	}{
		{name: "downstream", apiKey: "test-key", query: `{"queryType":"dailyCost"}`, status: backend.StatusBadGateway, errorSource: backend.ErrorSourceDownstream},
		{name: "missing key", query: `{"queryType":"dailyCost"}`, status: backend.StatusBadRequest, errorSource: backend.ErrorSourcePlugin},
		{name: "malformed query", apiKey: "test-key", query: `{`, status: backend.StatusBadRequest, errorSource: backend.ErrorSourcePlugin},
	} {
		t.Run(test.name, func(t *testing.T) {
			ds := Datasource{host: server.URL, apiKey: test.apiKey, client: server.Client()}
			response, err := ds.QueryData(context.Background(), &backend.QueryDataRequest{Queries: []backend.DataQuery{{
				RefID: "A", JSON: []byte(test.query), TimeRange: backend.TimeRange{From: start, To: start.Add(24 * time.Hour)},
			}}})
			if err != nil {
				t.Fatal(err)
			}
			result := response.Responses["A"]
			if result.Error == nil || result.Status != test.status || result.ErrorSource != test.errorSource {
				t.Fatalf("response = %+v; want status %v and source %v", result, test.status, test.errorSource)
			}
		})
	}
}

func TestCheckHealth(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != costReportPath {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("startTime") == "" || r.URL.Query().Get("endTime") == "" {
			t.Error("health check did not request a bounded report")
		}
		_, _ = io.WriteString(w, `{}`)
	}))
	defer server.Close()
	ds := Datasource{host: server.URL, apiKey: "test-key", client: server.Client()}
	result, err := ds.CheckHealth(context.Background(), nil)
	if err != nil || result.Status != backend.HealthStatusOk || !strings.Contains(result.Message, "Connected") {
		t.Fatalf("health result = %+v, error = %v", result, err)
	}
}

func TestCheckHealthErrorSources(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()
	for _, test := range []struct {
		name        string
		apiKey      string
		errorSource backend.ErrorSource
	}{
		{name: "downstream", apiKey: "test-key", errorSource: backend.ErrorSourceDownstream},
		{name: "missing key", errorSource: backend.ErrorSourcePlugin},
	} {
		t.Run(test.name, func(t *testing.T) {
			ds := Datasource{host: server.URL, apiKey: test.apiKey, client: server.Client()}
			result, err := ds.CheckHealth(context.Background(), nil)
			if err != nil || result.Status != backend.HealthStatusError || result.ErrorSource != test.errorSource {
				t.Fatalf("health result = %+v, error = %v; want source %v", result, err, test.errorSource)
			}
		})
	}
}
