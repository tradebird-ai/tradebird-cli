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

func TestTypedOperationsPreserveParametersAndCredentialBoundary(t *testing.T) {
	t.Setenv("TRADEBIRD_API_KEY", "personal-key")
	t.Setenv("TRADEBIRD_ACCESS_TOKEN", "")
	t.Setenv("TRADEBIRD_CONFIG_DIR", t.TempDir())
	dir := t.TempDir()
	body := filepath.Join(dir, "settings.json")
	params := filepath.Join(dir, "params.json")
	if err := os.WriteFile(body, []byte(`{"name":"Renamed workspace"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(params, []byte(`{"own_only":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	mutations := 0
	lists := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer personal-key" || r.Header.Get("X-Tenant-Id") != "" || r.Header.Get("Cookie") != "" {
			t.Error("credential boundary changed")
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/workspace/access":
			_, _ = w.Write([]byte(`{"actor_id":"01900000-0000-7000-8000-000000000001","actor_kind":"personal_key","tenant_id":"01900000-0000-7000-8000-000000000002","company_name":"Example","scopes":["workspace:write"],"can_manage_integrations":false}`))
		case "/api/v1/workspace/settings":
			mutations++
			if r.Method != http.MethodPatch || r.Header.Get("Idempotency-Key") != "change-once" {
				t.Error("lost mutation boundary")
			}
			var input struct {
				Name string `json:"name"`
			}
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil || input.Name != "Renamed workspace" {
				t.Error("incorrect typed body", err)
			}
			_, _ = w.Write([]byte(`{"name":"Renamed workspace"}`))
		case "/api/v1/workspace/api-keys":
			lists++
			if r.URL.Query().Get("own_only") != "true" {
				t.Error("lost own-key selection")
			}
			_, _ = w.Write([]byte(`{"data":[]}`))
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	for _, args := range [][]string{
		{"operations", "access", "update-workspace-settings", "--file", body, "--request-key", "change-once"},
		{"operations", "access", "list-integration-keys", "--params", params},
	} {
		var out, errOut bytes.Buffer
		app, err := New(&out, &errOut, "test")
		if err != nil {
			t.Fatal(err)
		}
		if code := app.Execute(t.Context(), append(args, "--api-url", server.URL, "--json")); code != 0 {
			t.Fatal(code, errOut.String())
		}
		if !json.Valid(out.Bytes()) || strings.Contains(out.String(), "personal-key") {
			t.Fatal("invalid or sensitive output", out.String())
		}
	}
	if mutations != 1 || lists != 1 {
		t.Fatal(mutations, lists)
	}
}

func TestTypedOperationsRejectInvalidInputBeforeAnyRequest(t *testing.T) {
	t.Setenv("TRADEBIRD_ACCESS_TOKEN", "test-token")
	t.Setenv("TRADEBIRD_API_KEY", "")
	t.Setenv("TRADEBIRD_CONFIG_DIR", t.TempDir())
	dir := t.TempDir()
	body := filepath.Join(dir, "body.json")
	unknown := filepath.Join(dir, "params.json")
	if err := os.WriteFile(body, []byte(`{"name":"Example"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(unknown, []byte(`{"tenant_id":"untrusted"}`), 0600); err != nil {
		t.Fatal(err)
	}
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++; w.WriteHeader(500) }))
	defer server.Close()
	for _, args := range [][]string{
		{"operations", "access", "update-workspace-settings", "--file", body},
		{"operations", "access", "list-integration-keys", "--params", unknown},
		{"operations", "access", "claim-integration-key", "01900000-0000-7000-8000-000000000001"},
	} {
		var out, errOut bytes.Buffer
		app, err := New(&out, &errOut, "test")
		if err != nil {
			t.Fatal(err)
		}
		if code := app.Execute(t.Context(), append(args, "--api-url", server.URL, "--json")); code == 0 {
			t.Fatal("accepted invalid input", args)
		}
	}
	if calls != 0 {
		t.Fatal("invalid input reached network", calls)
	}
}

func TestAccountOperationsDoNotRequireSelectedWorkspace(t *testing.T) {
	t.Setenv("TRADEBIRD_ACCESS_TOKEN", "account-token")
	t.Setenv("TRADEBIRD_API_KEY", "")
	t.Setenv("TRADEBIRD_CONFIG_DIR", t.TempDir())
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/api/v1/account/companies" {
			t.Error("account workflow unexpectedly selected a workspace", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[],"has_more":false}`))
	}))
	defer server.Close()
	var out, errOut bytes.Buffer
	app, err := New(&out, &errOut, "test")
	if err != nil {
		t.Fatal(err)
	}
	if code := app.Execute(t.Context(), []string{"operations", "access", "list-account-companies", "--api-url", server.URL, "--json"}); code != 0 {
		t.Fatal(code, errOut.String())
	}
	if calls != 1 {
		t.Fatal(calls)
	}
}

func TestOperationSchemaIsOfflineAndIncludesReferencedInputTypes(t *testing.T) {
	t.Setenv("TRADEBIRD_API_KEY", "")
	t.Setenv("TRADEBIRD_ACCESS_TOKEN", "")
	t.Setenv("TRADEBIRD_CONFIG_DIR", t.TempDir())
	for _, args := range [][]string{
		{"operations", "access", "update-workspace-settings", "schema"},
		{"operations", "foundation", "create-agent-identity", "schema"},
		{"operations", "access", "list-integration-keys", "schema"},
		{"assistant-conversations", "ask", "schema"},
		{"assistant-conversations", "messages", "schema"},
	} {
		var out, errOut bytes.Buffer
		app, err := New(&out, &errOut, "test")
		if err != nil {
			t.Fatal(err)
		}
		if code := app.Execute(t.Context(), args); code != 0 {
			t.Fatal(code, errOut.String())
		}
		var input struct {
			Method     string            `json:"method"`
			Path       string            `json:"path"`
			Parameters []json.RawMessage `json:"parameters"`
			Body       json.RawMessage   `json:"request_body"`
			Components struct {
				Schemas map[string]json.RawMessage `json:"schemas"`
			} `json:"components"`
		}
		if err := json.Unmarshal(out.Bytes(), &input); err != nil {
			t.Fatal(err, out.String())
		}
		if input.Method == "" || !strings.HasPrefix(input.Path, "/api/") {
			t.Fatal("missing operation identity", out.String())
		}
		if args[2] == "update-workspace-settings" && (!strings.Contains(string(input.Body), "WorkspaceSettingsUpdate") || !strings.Contains(string(input.Components.Schemas["WorkspaceSettingsUpdate"]), `"name"`)) {
			t.Fatal("lost canonical request schema", out.String())
		}
		if args[2] == "create-agent-identity" && !strings.Contains(out.String(), "ResourceGrant") {
			t.Fatal("missing nested input schema", out.String())
		}
		if args[2] == "list-integration-keys" && !strings.Contains(out.String(), "own_only") {
			t.Fatal("missing parameter schema", out.String())
		}
	}
}

func TestOperationDefaultOutputIncludesReturnedResource(t *testing.T) {
	t.Setenv("TRADEBIRD_API_KEY", "test-key")
	t.Setenv("TRADEBIRD_ACCESS_TOKEN", "")
	t.Setenv("TRADEBIRD_CONFIG_DIR", t.TempDir())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v1/workspace/access" {
			_, _ = w.Write([]byte(`{"actor_id":"01900000-0000-7000-8000-000000000001","actor_kind":"company_key","tenant_id":"01900000-0000-7000-8000-000000000002","company_name":"Example","scopes":["workspace:read"]}`))
			return
		}
		if r.URL.Path != "/api/v1/workspace/settings" {
			t.Error("unexpected request", r.URL.Path)
			w.WriteHeader(404)
			return
		}
		_, _ = w.Write([]byte(`{"name":"Readable result"}`))
	}))
	defer server.Close()
	var out, errOut bytes.Buffer
	app, err := New(&out, &errOut, "test")
	if err != nil {
		t.Fatal(err)
	}
	if code := app.Execute(t.Context(), []string{"operations", "access", "get-workspace-settings", "--api-url", server.URL}); code != 0 {
		t.Fatal(code, errOut.String())
	}
	if !strings.Contains(out.String(), "Readable result") || !json.Valid(out.Bytes()) {
		t.Fatal("resource was hidden behind a generic success message", out.String())
	}
}
