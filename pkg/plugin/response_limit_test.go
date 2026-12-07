package plugin

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

func paddedJSONObject(length int) []byte {
	body := []byte("{}")
	return append(body, bytes.Repeat([]byte{' '}, length-len(body))...)
}

func TestFetchWithBodyResponseLimitAndJSONDocument(t *testing.T) {
	const responseLimit = 32 << 20
	for _, test := range []struct {
		name       string
		body       []byte
		wantStatus backend.Status
	}{
		{name: "exact limit", body: paddedJSONObject(responseLimit), wantStatus: backend.StatusOK},
		{name: "one byte over limit", body: paddedJSONObject(responseLimit + 1), wantStatus: backend.StatusBadGateway},
		{name: "additional JSON document", body: []byte(`{}{}`), wantStatus: backend.StatusBadGateway},
		{name: "trailing content", body: []byte(`{}trailing`), wantStatus: backend.StatusBadGateway},
		{name: "truncated document", body: []byte(`{"value":"x"`), wantStatus: backend.StatusBadGateway},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write(test.body)
			}))
			defer server.Close()
			ds := Datasource{host: server.URL, apiKey: "test-key", client: server.Client()}
			var target map[string]any
			status, err := ds.fetch(context.Background(), http.MethodGet, "/report", nil, &target)
			if status != test.wantStatus {
				t.Fatalf("status = %v, error = %v; want %v", status, err, test.wantStatus)
			}
			if test.wantStatus == backend.StatusOK && (err != nil || target == nil) {
				t.Fatalf("valid response was rejected: %v", err)
			}
			if test.wantStatus != backend.StatusOK && (err == nil || !backend.IsDownstreamError(err)) {
				t.Fatalf("invalid response error = %+v; want downstream error", err)
			}
		})
	}
}
