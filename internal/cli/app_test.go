package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	f "github.com/tradebird-ai/tradebird-cli/internal/generated/foundation"
	"github.com/tradebird-ai/tradebird-cli/internal/local"
)

func TestWorkspaceUsesGeneratedClientWithoutPythonOrTenantHeader(t *testing.T) {
	t.Setenv("TRADEBIRD_API_KEY", "")
	t.Setenv("TRADEBIRD_ACCESS_TOKEN", "opaque-test-token")
	t.Setenv("TRADEBIRD_CONFIG_DIR", t.TempDir())
	t.Setenv("TRADEBIRD_PYTHON", "does-not-exist")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/workspace/access" || r.Header.Get("Authorization") != "Bearer opaque-test-token" || r.Header.Get("X-Tenant-Id") != "" {
			t.Error("invalid scoped HTTP request")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"actor_id":"01900000-0000-7000-8000-000000000001","actor_kind":"delegated_user","tenant_id":"01900000-0000-7000-8000-000000000002","company_name":"Example","scopes":["agents:read"],"can_manage_integrations":false}`))
	}))
	defer server.Close()
	var out, errOut bytes.Buffer
	app, e := New(&out, &errOut, "test")
	if e != nil {
		t.Fatal(e)
	}
	if code := app.Execute(context.Background(), []string{"workspace", "--api-url", server.URL, "--json"}); code != 0 {
		t.Fatal(code, errOut.String())
	}
	if !strings.Contains(out.String(), `"company_name":"Example"`) {
		t.Fatal(out.String())
	}
}
func TestResponseErrorsDoNotLeakBodyOrCredentials(t *testing.T) {
	res := &http.Response{StatusCode: 403, Body: http.NoBody}
	_, err := decode[struct{}](res, nil)
	if err == nil {
		t.Fatal("accepted denial")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(403)
		w.Write([]byte(`{"code":"denied","message":"secret-token","request_id":"request-123"}`))
	}))
	defer server.Close()
	response, e := http.Get(server.URL)
	_, err = decode[struct{}](response, e)
	if strings.Contains(err.Error(), "secret-token") {
		t.Fatal("secret leaked")
	}
	var out bytes.Buffer
	json.NewEncoder(&out).Encode(err)
	if !strings.Contains(out.String(), "request-123") {
		t.Fatal("lost request ID")
	}
}
func TestPublicationSelectionDefaultsToWholeProject(t *testing.T) {
	in := inspection{Agents: []inspectedAgent{{Key: "sales"}, {Key: "support"}}}
	all, err := selectAgents(in, nil)
	if err != nil || len(all) != 2 {
		t.Fatal("default must publish whole project")
	}
	one, err := selectAgents(in, []string{"support"})
	if err != nil || len(one) != 1 || one[0].Key != "support" {
		t.Fatal("selection failed")
	}
	if _, err = selectAgents(in, []string{"missing"}); err == nil {
		t.Fatal("unknown selection accepted")
	}
}
func TestProjectCannotRetargetAnotherCompany(t *testing.T) {
	app := App{Project: t.TempDir()}
	s := &session{api: "https://api.example"}
	s.workspace.TenantId = uuid.Must(uuid.NewV7())
	config, err := app.config(s, inspection{Agents: []inspectedAgent{{Key: "sales", Definition: f.AgentDefinition{Name: "Sales"}}}})
	if err != nil {
		t.Fatal(err)
	}
	if err = local.Write(filepath.Join(app.Project, "tradebird.json"), config); err != nil {
		t.Fatal(err)
	}
	s.workspace.TenantId = uuid.Must(uuid.NewV7())
	if _, err = app.config(s, inspection{}); err == nil {
		t.Fatal("project was retargeted to another company")
	}
	if config.Agents["sales"].ID != uuid.Nil {
		t.Fatal("invented identity")
	}
}

func TestClientsResolveTokenBeforeEachRequest(t *testing.T) {
	current := "first"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+current {
			t.Error("stale authorization")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()
	app := App{Version: "test"}
	client, err := app.clientsWithToken(server.URL, func(context.Context) (string, error) { return current, nil })
	if err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{"first", "refreshed"} {
		current = token
		response, err := client.access.GetWorkspaceAccess(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
	}
}
