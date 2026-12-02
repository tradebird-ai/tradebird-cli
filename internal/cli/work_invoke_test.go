package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInvokeWorkUsesPublishedWorkAPIAndStableKey(t *testing.T) {
	t.Setenv("TRADEBIRD_API_KEY", "")
	t.Setenv("TRADEBIRD_ACCESS_TOKEN", "opaque-test-token")
	t.Setenv("TRADEBIRD_CONFIG_DIR", t.TempDir())
	const agent = "01900000-0000-7000-8000-000000000001"
	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/workspace/access" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"tenant_id":"01900000-0000-7000-8000-000000000003","scopes":["agents:write"]}`))
			return
		}
		calls++
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/workspace/agent-runs" || r.Header.Get("Idempotency-Key") != "csv-once" || r.Header.Get("Authorization") != "Bearer opaque-test-token" || r.Header.Get("X-Tenant-Id") != "" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if body["agent_id"] != agent || body["operation_key"] != "category_totals" {
			t.Errorf("unexpected invocation: %v", body)
		}
		arguments, ok := body["arguments"].(map[string]any)
		if !ok || arguments["csv_data"] != "category,quantity\nBooks,-3\n" {
			t.Errorf("arguments changed: %v", body["arguments"])
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"01900000-0000-7000-8000-000000000002","state":"queued"}`))
	}))
	defer server.Close()
	file := filepath.Join(t.TempDir(), "work.json")
	if err := os.WriteFile(file, []byte(`{"agent_id":"`+agent+`","operation_key":"category_totals","arguments":{"csv_data":"category,quantity\nBooks,-3\n"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		var out, errOut bytes.Buffer
		app, err := New(&out, &errOut, "test")
		if err != nil {
			t.Fatal(err)
		}
		if code := app.Execute(context.Background(), []string{"--api-url", server.URL, "--json", "agent-runs", "create", "--file", file, "--request-key", "csv-once"}); code != 0 {
			t.Fatal(code, errOut.String())
		}
	}
	if calls != 2 {
		t.Fatalf("got %d requests", calls)
	}
}

func TestInvokeWorkRejectsMalformedInputBeforeConnecting(t *testing.T) {
	for _, input := range []string{
		`{}`, `{"agent_id":"bad","arguments":{}}`,
		`{"agent_id":"01900000-0000-7000-8000-000000000001","arguments":null}`,
		`{"agent_id":"01900000-0000-7000-8000-000000000001","arguments":{},"tenant_id":"other"}`,
		`{"agent_id":"01900000-0000-7000-8000-000000000001","arguments":{}} {}`,
		strings.Repeat(" ", 32769),
	} {
		file := filepath.Join(t.TempDir(), "work.json")
		if err := os.WriteFile(file, []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		var out, errOut bytes.Buffer
		app, err := New(&out, &errOut, "test")
		if err != nil {
			t.Fatal(err)
		}
		if code := app.Execute(context.Background(), []string{"agent-runs", "create", "--file", file, "--request-key", "test"}); code != 2 {
			t.Fatalf("expected invalid input: %d %s", code, errOut.String())
		}
	}
}
