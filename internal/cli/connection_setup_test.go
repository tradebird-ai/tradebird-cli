package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestManagedConnectionCommands(t *testing.T) {
	t.Setenv("TRADEBIRD_API_KEY", "")
	t.Setenv("TRADEBIRD_ACCESS_TOKEN", "test-token")
	t.Setenv("TRADEBIRD_CONFIG_DIR", t.TempDir())
	project := t.TempDir()
	id := "01900000-0000-7000-8000-000000000001"
	confirmed := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/v1/workspace/access":
			w.Write([]byte(`{"actor_id":"01900000-0000-7000-8000-000000000001","actor_kind":"delegated_user","tenant_id":"01900000-0000-7000-8000-000000000002","company_name":"Example","scopes":["integrations:read","integrations:write"],"can_manage_integrations":false}`))
		case strings.HasSuffix(r.URL.Path, "/integration-apps"):
			if r.URL.Query().Get("q") != "gmail" {
				t.Error("missing app search")
			}
			w.Write([]byte(`{"enabled":true,"data":[{"id":"pipedream:gmail","name":"Gmail","auth_type":"oauth"}]}`))
		case strings.HasSuffix(r.URL.Path, "/accounts"):
			w.Write([]byte(`{"data":[{"id":"apn_verified","name":"sales@example.com","healthy":true}]}`))
		case strings.HasSuffix(r.URL.Path, "/confirm"):
			var body struct {
				Account string `json:"account_id"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Account != "apn_verified" || r.Method != http.MethodPost {
				t.Error("incorrect account confirmation", err)
			}
			confirmed = true
			w.Write([]byte(`{"id":"` + id + `","owner":"personal","connector":"pipedream:gmail","status":"completed","expires_at":"2026-10-10T00:00:00Z"}`))
		default:
			t.Error("unexpected endpoint", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	for _, tc := range []struct {
		args     []string
		contains string
	}{
		{[]string{"apps", "--query", "gmail"}, "pipedream:gmail"},
		{[]string{"setup-accounts", id}, "apn_verified"},
		{[]string{"setup-confirm", id, "apn_verified"}, "completed"},
	} {
		var out, errOut bytes.Buffer
		app, err := New(&out, &errOut, "test")
		if err != nil {
			t.Fatal(err)
		}
		cmd := app.Root()
		args := append([]string{"connections"}, tc.args...)
		cmd.SetArgs(append(args, "--api-url", server.URL, "--project", project))
		if err := cmd.ExecuteContext(context.Background()); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), tc.contains) {
			t.Fatalf("missing %q in output %q", tc.contains, out.String())
		}
	}
	if !confirmed {
		t.Fatal("account was not confirmed")
	}
}
