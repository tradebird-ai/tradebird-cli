package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestNetworkOperationsKeepAnonymousAndIdentifiedCredentialsSeparate(t *testing.T) {
	t.Setenv("TRADEBIRD_API_KEY", "configured-key")
	t.Setenv("TRADEBIRD_ACCESS_TOKEN", "")
	t.Setenv("TRADEBIRD_CONFIG_DIR", t.TempDir())
	body := filepath.Join(t.TempDir(), "feedback.json")
	if err := os.WriteFile(body, []byte(`{"company_slug":"example","material_path":"index.md","kind":"feedback","rating":4,"request_key":"01900000-0000-7000-8000-000000000001"}`), 0600); err != nil {
		t.Fatal(err)
	}
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Cookie") != "" || r.Header.Get("X-Tenant-Id") != "" {
			t.Error("unexpected ambient authority")
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/workspace/access":
			if r.Header.Get("Authorization") != "Bearer configured-key" {
				t.Error("missing authenticated credential")
			}
			_, _ = w.Write([]byte(`{"actor_id":"01900000-0000-7000-8000-000000000001","actor_kind":"personal_key","tenant_id":"01900000-0000-7000-8000-000000000002","company_name":"Example","scopes":["conversations:write"],"can_manage_integrations":false}`))
		case "/api/v1/network/feedback", "/api/v1/network/feedback/identified":
			authenticated := r.URL.Path == "/api/v1/network/feedback/identified"
			if authenticated != (r.Header.Get("Authorization") == "Bearer configured-key") {
				t.Error("feedback credential boundary changed")
			}
			if !authenticated && r.Header.Get("Authorization") != "" {
				t.Error("public command sent credentials")
			}
			var input map[string]json.RawMessage
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil || string(input["rating"]) != "4" || string(input["material_path"]) != `"index.md"` {
				t.Error("lost reviewed input", err)
			}
			_, _ = w.Write([]byte(`{"id":"01900000-0000-7000-8000-000000000003","revision":1,"saved":true}`))
		default:
			t.Error("unexpected request", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	for _, command := range [][]string{
		{"operations", "network", "submit-network-feedback"},
		{"operations", "access", "submit-identified-network-feedback"},
	} {
		var out, errors bytes.Buffer
		app, err := New(&out, &errors, "test")
		if err != nil {
			t.Fatal(err)
		}
		args := append(command, "--file", body, "--api-url", server.URL, "--json")
		if code := app.Execute(t.Context(), args); code != 0 {
			t.Fatal(code, errors.String())
		}
		if !json.Valid(out.Bytes()) {
			t.Fatal(out.String())
		}
	}
	if calls != 3 {
		t.Fatal("unexpected request count", calls)
	}
}

func TestNetworkToolSchemasAreAvailableOffline(t *testing.T) {
	t.Setenv("TRADEBIRD_API_KEY", "")
	t.Setenv("TRADEBIRD_ACCESS_TOKEN", "")
	t.Setenv("TRADEBIRD_CONFIG_DIR", t.TempDir())
	for _, name := range []string{"query-network-tool", "execute-network-tool", "read-network-request", "cancel-network-request"} {
		var out, errors bytes.Buffer
		app, err := New(&out, &errors, "test")
		if err != nil {
			t.Fatal(err)
		}
		if code := app.Execute(t.Context(), []string{"operations", "access", name, "schema"}); code != 0 {
			t.Fatal(name, code, errors.String())
		}
		if !json.Valid(out.Bytes()) {
			t.Fatal(out.String())
		}
	}
}

func TestAnonymousNetworkToolDoesNotSendConfiguredWorkspaceCredential(t *testing.T) {
	t.Setenv("TRADEBIRD_API_KEY", "private-workspace-key")
	t.Setenv("TRADEBIRD_ACCESS_TOKEN", "")
	t.Setenv("TRADEBIRD_CONFIG_DIR", t.TempDir())
	body := filepath.Join(t.TempDir(), "request.json")
	payload := `{"company_slug":"repairs","context_token":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","conversation_id":"01900000-0000-7000-8000-000000000001","request_key":"01900000-0000-7000-8000-000000000002","key":"estimate_job","version":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","arguments":{"quantity":2}}`
	if err := os.WriteFile(body, []byte(payload), 0600); err != nil {
		t.Fatal(err)
	}
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/api/v1/network/anonymous/tools/query" || r.URL.RawQuery != "" {
			t.Error("unexpected target", r.URL)
		}
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("anonymous command inherited workspace authority")
		}
		var input map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil || string(input["arguments"]) != `{"quantity":2}` {
			t.Error("lost request body", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"01900000-0000-7000-8000-000000000003","conversation_id":"01900000-0000-7000-8000-000000000001","state":"queued"}`))
	}))
	defer server.Close()
	var out, errors bytes.Buffer
	app, err := New(&out, &errors, "test")
	if err != nil {
		t.Fatal(err)
	}
	if code := app.Execute(t.Context(), []string{"operations", "network", "query-anonymous-network-tool", "--file", body, "--api-url", server.URL, "--json"}); code != 0 {
		t.Fatal(code, errors.String())
	}
	if calls != 1 || !json.Valid(out.Bytes()) {
		t.Fatal(calls, out.String())
	}
}
