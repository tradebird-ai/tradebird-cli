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

	"github.com/google/uuid"

	f "github.com/tradebird-ai/tradebird-cli/internal/generated/foundation"
)

func TestCredentialReplacementRetriesOriginalPreconditionWithoutPersistingValues(t *testing.T) {
	t.Setenv("TRADEBIRD_API_KEY", "")
	t.Setenv("TRADEBIRD_ACCESS_TOKEN", "test-token")
	t.Setenv("TRADEBIRD_CONFIG_DIR", t.TempDir())
	project := t.TempDir()
	id := uuid.Must(uuid.NewV7())
	configuration := uuid.Must(uuid.NewV7())
	version := uuid.Must(uuid.NewV7())
	calls := 0
	var first f.ReplaceIntegrationCredentials
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v1/workspace/access" {
			w.Write([]byte(`{"actor_id":"01900000-0000-7000-8000-000000000001","actor_kind":"delegated_user","tenant_id":"01900000-0000-7000-8000-000000000002","company_name":"Example","scopes":["integrations:write"],"can_manage_integrations":true}`))
			return
		}
		c := f.Connection{Id: id, AccountId: "account", AccountName: "Example", Connector: "custom", Owner: f.ConnectionOwner("company"), CredentialLocation: f.CredentialLocation("managed"), Capabilities: []string{"read"}, Direct: &f.DirectConnectionDetails{ConfigurationVersion: configuration, SecretFields: []string{"api_key"}, Configuration: map[string]string{}}}
		if calls > 0 {
			c.Direct.CredentialVersion = &version
			c.Direct.Configured = true
		}
		switch r.Method {
		case http.MethodGet:
			json.NewEncoder(w).Encode(c)
		case http.MethodPut:
			if r.Header.Get("Idempotency-Key") != "stable" {
				t.Error("missing receipt key")
			}
			var body f.ReplaceIntegrationCredentials
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			calls++
			if calls == 1 {
				first = body
				w.WriteHeader(503)
				w.Write([]byte(`{"message":"synthetic-secret"}`))
				return
			}
			if body.ConfigurationVersion != first.ConfigurationVersion || body.PreviousVersion != nil || body.Values == nil || (*body.Values)["api_key"] != "synthetic-secret" {
				t.Error("retry changed the original write precondition")
			}
			json.NewEncoder(w).Encode(c)
		default:
			t.Error("unexpected endpoint")
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	for i := 0; i < 2; i++ {
		var out, errOut bytes.Buffer
		app, err := New(&out, &errOut, "test")
		if err != nil {
			t.Fatal(err)
		}
		cmd := app.Root()
		cmd.SetIn(strings.NewReader(`{"api_key":"synthetic-secret"}`))
		cmd.SetArgs([]string{"connections", "replace-credentials", id.String(), "--stdin", "--request-key", "stable", "--api-url", server.URL, "--project", project, "--json"})
		err = cmd.ExecuteContext(context.Background())
		if (err == nil) != (i == 1) {
			t.Fatalf("unexpected result: %v", err)
		}
		if strings.Contains(out.String()+errOut.String(), "synthetic-secret") || (err != nil && strings.Contains(err.Error(), "synthetic-secret")) {
			t.Fatal("secret leaked to output")
		}
	}
	if calls != 2 {
		t.Fatal("missing retry")
	}
	files, err := filepath.Glob(filepath.Join(project, ".tradebird", "credential-writes", "*.json"))
	if err != nil || len(files) != 1 {
		t.Fatal("missing stable journal", err)
	}
	data, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "synthetic-secret") || strings.Contains(string(data), "api_key") {
		t.Fatal("journal contains secret material")
	}
}
func TestCredentialInputErrorsDoNotEchoValues(t *testing.T) {
	for _, input := range []string{`{"api_key": "synthetic-secret"`, `{"api_key":123}`, strings.Repeat("synthetic-secret", 4000)} {
		_, err := readConnectionJSON[map[string]string](strings.NewReader(input))
		if err == nil || strings.Contains(err.Error(), "synthetic-secret") {
			t.Fatal("unsafe input error", err)
		}
	}
}
