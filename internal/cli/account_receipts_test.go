package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDeletionReceiptOperationNeedsNoLiveAccountCredential(t *testing.T) {
	t.Setenv("TRADEBIRD_API_KEY", "revoked-key")
	t.Setenv("TRADEBIRD_ACCESS_TOKEN", "revoked-token")
	t.Setenv("TRADEBIRD_CONFIG_DIR", t.TempDir())
	proof := strings.Repeat("a", 43)
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != "POST" || r.URL.Path != "/api/v1/account/deletion-requests/status" {
			t.Error("unexpected bootstrap or receipt request", r.Method, r.URL.Path)
		}
		for _, header := range []string{"Authorization", "X-Tenant-Id", "Cookie"} {
			if r.Header.Get(header) != "" {
				t.Error("receipt sent ambient credential", header)
			}
		}
		var body struct {
			StatusToken string `json:"status_token"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.StatusToken != proof {
			t.Error("invalid receipt proof", err)
		}
		_, _ = w.Write([]byte(`{"id":"01900000-0000-7000-8000-000000000001","status":"completed","expires_at":"2027-01-01T12:00:00Z"}`))
	}))
	defer server.Close()
	input := filepath.Join(t.TempDir(), "proof.json")
	if err := os.WriteFile(input, []byte(`{"status_token":"`+proof+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, diagnostics bytes.Buffer
	app, err := New(&out, &diagnostics, "test")
	if err != nil {
		t.Fatal(err)
	}
	code := app.Execute(t.Context(), []string{"operations", "access", "get-account-deletion-status", "--file", input, "--api-url", server.URL, "--json"})
	if code != 0 || !strings.Contains(out.String(), `"status":"completed"`) {
		t.Fatal(code, out.String(), diagnostics.String())
	}
	if calls != 1 {
		t.Fatal("receipt should not bootstrap workspace authority", calls)
	}
}
