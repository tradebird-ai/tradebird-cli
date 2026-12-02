package cli

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPublicDiscoveryAndFilesNeedNoLoginAndNeverSendEnvironmentCredentials(t *testing.T) {
	t.Setenv("TRADEBIRD_API_KEY", "private-key")
	t.Setenv("TRADEBIRD_ACCESS_TOKEN", "private-token")
	t.Setenv("TRADEBIRD_CONFIG_DIR", t.TempDir())
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.Header.Get("X-Tenant-Id") != "" {
			t.Error("public client sent workspace credentials")
		}
		switch r.URL.Path {
		case "/api/v1/health":
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		case "/api/v1/marketplace/category-roots/product":
			_, _ = w.Write([]byte(`{"root_kind":"product","categories":[]}`))
		case "/api/v1/marketplace/sitemap.xml":
			_, _ = w.Write([]byte("<sitemapindex/>"))
		case "/api/v1/marketplace/media/10000000-0000-4000-8000-000000000001":
			w.Header().Set("Location", "https://cdn.example/image.png")
			w.WriteHeader(http.StatusFound)
		default:
			t.Errorf("unexpected public request: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	run := func(args ...string) (int, string) {
		t.Helper()
		var out, diagnostics bytes.Buffer
		app, err := New(&out, &diagnostics, "test")
		if err != nil {
			t.Fatal(err)
		}
		code := app.Execute(t.Context(), append(args, "--api-url", server.URL, "--json"))
		if code != 0 {
			t.Log(diagnostics.String())
		}
		return code, out.String()
	}
	if code, out := run("operations", "discovery", "get-health"); code != 0 || !strings.Contains(out, `"status":"ok"`) {
		t.Fatal(code, out)
	}
	if code, out := run("operations", "discovery", "list-marketplace-category-root", "product"); code != 0 || !strings.Contains(out, `"root_kind":"product"`) {
		t.Fatal(code, out)
	}
	file := filepath.Join(t.TempDir(), "sitemap.xml")
	if code, out := run("public-files", "sitemap-index", "--output", file); code != 0 {
		t.Fatal(code, out)
	}
	contents, err := os.ReadFile(file)
	if err != nil || string(contents) != "<sitemapindex/>" {
		t.Fatal(err, string(contents))
	}
	if code, _ := run("public-files", "sitemap-index", "--output", file); code == 0 {
		t.Fatal("download overwrote an existing file")
	}
	redirectFile := filepath.Join(t.TempDir(), "image.png")
	if code, out := run("public-files", "media", "10000000-0000-4000-8000-000000000001", "--output", redirectFile); code != 0 || !strings.Contains(out, "https://cdn.example/image.png") {
		t.Fatal(code, out)
	}
	if _, err := os.Stat(redirectFile); !os.IsNotExist(err) {
		t.Fatal("redirect created an output file", err)
	}
	if calls != 5 {
		t.Fatal("public request followed a redirect or performed a workspace bootstrap", calls)
	}
}

func TestEmpty200OperationIsSuccessfulAndStillPropagatesAuthorizationErrors(t *testing.T) {
	t.Setenv("TRADEBIRD_API_KEY", "private-key")
	t.Setenv("TRADEBIRD_ACCESS_TOKEN", "")
	t.Setenv("TRADEBIRD_CONFIG_DIR", t.TempDir())
	denied := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer private-key" {
			t.Error("private operation lost its credential")
		}
		if r.URL.Path == "/api/v1/workspace/access" {
			_, _ = w.Write([]byte(`{"actor_id":"10000000-0000-4000-8000-000000000001","actor_kind":"personal_key","tenant_id":"10000000-0000-4000-8000-000000000002","company_name":"Example","scopes":["agents:write"],"can_manage_integrations":false}`))
			return
		}
		if r.Method != http.MethodDelete {
			t.Error("wrong operation method")
		}
		if denied {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":{"code":"insufficient_permissions"}}`))
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	run := func() (int, string) {
		var out, diagnostics bytes.Buffer
		app, err := New(&out, &diagnostics, "test")
		if err != nil {
			t.Fatal(err)
		}
		code := app.Execute(t.Context(), []string{"operations", "authoring", "delete-builder-conversation", "10000000-0000-4000-8000-000000000001", "10000000-0000-4000-8000-000000000002", "--api-url", server.URL, "--json"})
		return code, out.String()
	}
	if code, out := run(); code != 0 || strings.TrimSpace(out) != "null" {
		t.Fatal(code, out)
	}
	denied = true
	if code, _ := run(); code != 4 {
		t.Fatal("empty-response decoder swallowed authorization failure", code)
	}
}
