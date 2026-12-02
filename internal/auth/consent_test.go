package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestRequestedScopeValidation(t *testing.T) {
	got, err := normalizeRequestedScopes([]string{"agents:read", "agents:write", "agents:write", "conversations:read"})
	if err != nil || !reflect.DeepEqual(got, []string{"agents:write", "conversations:read"}) {
		t.Fatal(got, err)
	}
	for _, raw := range []string{"", "openid", "groups:unknown", "agents:*", "agents:read agents:write"} {
		if _, err := normalizeRequestedScopes([]string{raw}); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
}

func TestConsentRedirectBoundaries(t *testing.T) {
	for _, location := range []string{
		"https://app.example/app/settings/integrations/connect",
		"https://app.example/app/settings/integrations/connect?external_auth_id=one&external_auth_id=two",
		"https://user:password@app.example/app/settings/integrations/connect?external_auth_id=one",
		"http://app.example/app/settings/integrations/connect?external_auth_id=one",
		"https://app.example/other?external_auth_id=one",
		"https://app.example/app/settings/integrations/connect?external_auth_id=one#fragment",
		"/app/settings/integrations/connect?external_auth_id=one",
	} {
		t.Run(location, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
					t.Error("sent credentials")
				}
				w.Header().Set("Location", location)
				w.WriteHeader(http.StatusFound)
			}))
			defer server.Close()
			manager := &Manager{HTTP: HTTPClient()}
			if _, err := manager.consentURL(context.Background(), server.URL, []string{"agents:write"}); err == nil {
				t.Fatal("unsafe handoff accepted")
			}
		})
	}
}

func TestAuthorizationErrorsKeepOnlyKnownCodes(t *testing.T) {
	if !strings.Contains(authorizationError("invalid_request").Error(), "invalid_request") {
		t.Fatal("missing safe diagnostic")
	}
	if strings.Contains(authorizationError("private-value").Error(), "private-value") {
		t.Fatal("callback value leaked")
	}
}

func TestRequestedKnowledgeAndGroupScopes(t *testing.T) {
	got, err := normalizeRequestedScopes([]string{"knowledge:read", "groups:read", "groups:write", "knowledge:write"})
	if err != nil || !reflect.DeepEqual(got, []string{"groups:write", "knowledge:write"}) {
		t.Fatal(got, err)
	}
}
