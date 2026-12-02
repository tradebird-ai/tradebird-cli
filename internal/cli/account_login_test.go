package cli

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/tradebird-ai/tradebird-cli/internal/auth"
)

type accountLoginStore struct{ deleted bool }

func (*accountLoginStore) Get(string) (string, error) { return "test-refresh", nil }
func (*accountLoginStore) Set(string, string) error   { return nil }
func (s *accountLoginStore) Delete(string) error      { s.deleted = true; return nil }

func TestAccountLoginClosureRecoveryAndLogoutNeverEnterWorkspace(t *testing.T) {
	t.Setenv("TRADEBIRD_API_KEY", "")
	t.Setenv("TRADEBIRD_ACCESS_TOKEN", "")
	workspaceReads, statusReads, disconnects := 0, 0, 0
	const company = "01900000-0000-7000-8000-000000000001"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/token" && r.Header.Get("Authorization") != "Bearer account-test-token" {
			t.Error("missing account credential")
		}
		switch r.URL.Path {
		case "/api/v1/workspace/access":
			workspaceReads++
			w.WriteHeader(http.StatusForbidden)
		case "/api/v1/account/companies":
			_, _ = w.Write([]byte(`{"data":[]}`))
		case "/token":
			_, _ = w.Write([]byte(`{"access_token":"account-test-token","refresh_token":"rotated-test-refresh","token_type":"Bearer","expires_in":3600}`))
		case "/api/v1/account/companies/" + company + "/status":
			statusReads++
			_, _ = w.Write([]byte(`{"id":"` + company + `","status":"closed","closed_at":"2026-11-03T10:00:00Z"}`))
		case "/api/v1/account/connection":
			if r.Method != http.MethodDelete {
				t.Error("wrong account disconnection method")
			}
			disconnects++
			_, _ = w.Write([]byte(`{"disconnected":true}`))
		default:
			t.Errorf("unexpected request: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	store := &accountLoginStore{}
	var out, diagnostics bytes.Buffer
	app := &App{Auth: &auth.Manager{Directory: t.TempDir(), Store: store, HTTP: auth.HTTPClient()}, Out: &out, Err: &diagnostics, Profile: "account", JSON: true, Version: "test"}
	p := auth.Profile{APIURL: server.URL, Issuer: server.URL, TokenEndpoint: server.URL + "/token", ClientID: "test-client"}
	if err := app.finishLogin(t.Context(), p, "account-test-token"); err != nil {
		t.Fatal(err)
	}
	saved, err := app.Auth.Load("account")
	if err != nil || saved.TenantID != "" || saved.CompanyName != "" {
		t.Fatal("account login must not invent workspace authority", saved, err)
	}
	if code := app.Execute(context.Background(), []string{"operations", "access", "get-account-company-status", company, "--profile", "account", "--json"}); code != 0 {
		t.Fatal(code, diagnostics.String())
	}
	if statusReads != 1 || workspaceReads != 1 {
		t.Fatal("closure observation unexpectedly entered the workspace", workspaceReads, statusReads)
	}
	if code := app.Execute(context.Background(), []string{"workspace", "--profile", "account"}); code == 0 {
		t.Fatal("account consent became workspace authority")
	}
	if code := app.Execute(context.Background(), []string{"logout", "--profile", "account"}); code != 0 {
		t.Fatal(code, diagnostics.String())
	}
	if !store.deleted || disconnects != 1 || workspaceReads != 1 {
		t.Fatal("account logout must revoke account consent and forget the saved secret")
	}
}

func TestDeniedLoginCannotBecomeAccountProfile(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":{"code":"insufficient_permissions","message":"Denied"}}`))
	}))
	defer server.Close()
	var out bytes.Buffer
	app := &App{Auth: &auth.Manager{Directory: t.TempDir()}, Profile: "denied", Out: &out, Err: &out}
	err := app.finishLogin(t.Context(), auth.Profile{APIURL: server.URL}, "invalid-test-token")
	var failure *Failure
	if !errors.As(err, &failure) || failure.Exit != 4 {
		t.Fatal("a denied workspace request must not prove account consent", err)
	}
	if _, err := app.Auth.Load("denied"); err == nil {
		t.Fatal("saved an unverified account profile")
	}
}
