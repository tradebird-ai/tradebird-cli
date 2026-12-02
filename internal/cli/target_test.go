package cli

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/tradebird-ai/tradebird-cli/internal/auth"
)

func TestAPIOriginPrecedence(t *testing.T) {
	tests := []struct {
		name, saved, env, flag, want string
	}{
		{name: "production default", want: "https://api.tradebird.ai"},
		{name: "saved staging profile", saved: "https://api.preview.example.com", want: "https://api.preview.example.com"},
		{name: "environment overrides profile", saved: "https://api.preview.example.com", env: "http://localhost:8080/", want: "http://localhost:8080"},
		{name: "flag overrides environment", saved: "https://api.preview.example.com", env: "http://localhost:8080", flag: "https://api.example.com/", want: "https://api.example.com"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("TRADEBIRD_CONFIG_DIR", t.TempDir())
			t.Setenv("TRADEBIRD_API_URL", tt.env)
			app, err := New(&bytes.Buffer{}, &bytes.Buffer{}, "test")
			if err != nil {
				t.Fatal(err)
			}
			root := app.Root()
			if tt.saved != "" {
				if err := app.Auth.Save(app.Profile, auth.Profile{APIURL: tt.saved}); err != nil {
					t.Fatal(err)
				}
			}
			if tt.flag != "" {
				if err := root.PersistentFlags().Set("api-url", tt.flag); err != nil {
					t.Fatal(err)
				}
			}
			got, _, err := app.resolveTarget()
			if err != nil || got != tt.want {
				t.Fatalf("resolved API origin %q, want %q (%v)", got, tt.want, err)
			}
		})
	}
}

func TestInvalidSavedLoginDoesNotFallBackToProduction(t *testing.T) {
	t.Setenv("TRADEBIRD_CONFIG_DIR", t.TempDir())
	t.Setenv("TRADEBIRD_API_URL", "")
	app, err := New(&bytes.Buffer{}, &bytes.Buffer{}, "test")
	if err != nil {
		t.Fatal(err)
	}
	app.Root()
	path, err := app.Auth.Path(app.Profile)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	var problem *Failure
	if _, err := app.connectPublic(); !errors.As(err, &problem) || problem.Code != "invalid_profile" {
		t.Fatalf("expected invalid_profile, got %v", err)
	}
}

func TestAPIOriginErrorsBeforeMakingRequests(t *testing.T) {
	t.Setenv("TRADEBIRD_CONFIG_DIR", t.TempDir())
	t.Setenv("TRADEBIRD_API_URL", "")
	t.Setenv("TRADEBIRD_API_KEY", "")
	t.Setenv("TRADEBIRD_ACCESS_TOKEN", "")
	tests := []struct {
		args []string
		exit int
		code string
	}{
		{args: []string{"workspace"}, exit: 3, code: "authentication_required"},
		{args: []string{"login", "--api-url="}, exit: 2, code: "usage"},
		{args: []string{"login", "--api-url", "https://api.example.com/path"}, exit: 2, code: "usage"},
		{args: []string{"workspace", "--profile", "staging", "--api-url", "https://api.tradebird.ai"}, exit: 2, code: "profile_mismatch"},
	}
	for _, tt := range tests {
		var diagnostics bytes.Buffer
		app, err := New(&bytes.Buffer{}, &diagnostics, "test")
		if err != nil {
			t.Fatal(err)
		}
		if err := app.Auth.Save("staging", auth.Profile{APIURL: "https://api.preview.example.com", TenantID: "test-company"}); err != nil {
			t.Fatal(err)
		}
		exit := app.Execute(t.Context(), append(tt.args, "--json"))
		if exit != tt.exit || !strings.Contains(diagnostics.String(), `"code":"`+tt.code+`"`) {
			t.Fatalf("%v returned exit %d: %s", tt.args, exit, diagnostics.String())
		}
	}
}
