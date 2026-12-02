package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUnpublishUsesExactRevisionAndStableKey(t *testing.T) {
	t.Setenv("TRADEBIRD_API_KEY", "")
	t.Setenv("TRADEBIRD_ACCESS_TOKEN", "opaque-test-token")
	t.Setenv("TRADEBIRD_CONFIG_DIR", t.TempDir())
	const agent = "01900000-0000-7000-8000-000000000001"
	const revision = "01900000-0000-7000-8000-000000000002"
	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/workspace/access" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"tenant_id":"01900000-0000-7000-8000-000000000003","scopes":["agents:write"]}`))
			return
		}
		calls++
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/workspace/agents/"+agent+"/unpublish" || r.Header.Get("Idempotency-Key") != "retire-once" || r.Header.Get("X-Tenant-Id") != "" {
			t.Errorf("unexpected unpublish request: %s %s", r.Method, r.URL.Path)
		}
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if len(body) != 1 || body["expected_revision_id"] != revision {
			t.Errorf("wrong revision: %v", body)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	for range 2 {
		var out, errOut bytes.Buffer
		app, err := New(&out, &errOut, "test")
		if err != nil {
			t.Fatal(err)
		}
		if code := app.Execute(context.Background(), []string{"--api-url", server.URL, "--json", "agents", "unpublish", agent, "--revision", revision, "--request-key", "retire-once"}); code != 0 {
			t.Fatal(code, errOut.String())
		}
	}
	if calls != 2 {
		t.Fatalf("got %d requests", calls)
	}
}
