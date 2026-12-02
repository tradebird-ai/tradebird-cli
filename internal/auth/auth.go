// Package auth implements public-client login. Tradebird remains the authority
// for company selection and permissions; the CLI never interprets JWT claims.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/tradebird-ai/tradebird-cli/internal/local"
	"github.com/zalando/go-keyring"
)

type Secrets interface {
	Get(string) (string, error)
	Set(string, string) error
	Delete(string) error
}
type OSStore struct{}

func (OSStore) Get(k string) (string, error) { return keyring.Get("tradebird-cli", k) }
func (OSStore) Set(k, v string) error        { return keyring.Set("tradebird-cli", k, v) }
func (OSStore) Delete(k string) error {
	err := keyring.Delete("tradebird-cli", k)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}

type Profile struct {
	APIURL        string `json:"api_url"`
	Issuer        string `json:"issuer,omitempty"`
	ClientID      string `json:"client_id,omitempty"`
	TokenEndpoint string `json:"token_endpoint,omitempty"`
	TenantID      string `json:"tenant_id,omitempty"`
	CompanyName   string `json:"company_name,omitempty"`
}
type Manager struct {
	Directory string
	Store     Secrets
	HTTP      *http.Client
}

func New() (*Manager, error) {
	dir := os.Getenv("TRADEBIRD_CONFIG_DIR")
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return nil, err
		}
		dir = filepath.Join(base, "tradebird")
	}
	return &Manager{dir, OSStore{}, HTTPClient()}, nil
}
func HTTPClient() *http.Client {
	return &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

var profileName = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

func (m *Manager) Path(name string) (string, error) {
	if !profileName.MatchString(name) {
		return "", fmt.Errorf("profile must contain 1-64 letters, numbers, dashes or underscores")
	}
	return filepath.Join(m.Directory, name+".json"), nil
}
func (m *Manager) Load(name string) (Profile, error) {
	var p Profile
	path, err := m.Path(name)
	if err == nil {
		err = local.Read(path, &p)
	}
	return p, err
}
func (m *Manager) Save(name string, p Profile) error {
	path, err := m.Path(name)
	if err != nil {
		return err
	}
	return local.Write(path, p)
}
func (m *Manager) secretKey(name string) string {
	sum := sha256.Sum256([]byte(m.Directory))
	return fmt.Sprintf("%x:%s", sum[:12], name)
}

func ValidateURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("provide an API origin such as https://api.example.com")
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1")) {
		return "", fmt.Errorf("HTTPS is required except for loopback development")
	}
	if u.Path != "" && u.Path != "/" {
		return "", fmt.Errorf("API URL must be an origin without a path")
	}
	return strings.TrimRight(raw, "/"), nil
}
func sameOrigin(a, b string) bool {
	u, e := url.Parse(a)
	v, f := url.Parse(b)
	return e == nil && f == nil && u.Scheme == v.Scheme && u.Host == v.Host && v.User == nil && v.Fragment == ""
}

type discovery struct {
	Resource string   `json:"resource"`
	Servers  []string `json:"authorization_servers"`
}
type metadata struct {
	Issuer    string   `json:"issuer"`
	Authorize string   `json:"authorization_endpoint"`
	Token     string   `json:"token_endpoint"`
	Register  string   `json:"registration_endpoint"`
	Challenge []string `json:"code_challenge_methods_supported"`
}
type tokens struct {
	Access    string `json:"access_token"`
	Refresh   string `json:"refresh_token"`
	Type      string `json:"token_type"`
	ExpiresIn int64  `json:"expires_in"`
}

func (m *Manager) request(ctx context.Context, method, address string, body io.Reader, contentType string, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	res, err := m.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("OAuth request failed; check connectivity and retry login")
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("OAuth endpoint returned HTTP %d", res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(out)
}
func (m *Manager) exchange(ctx context.Context, endpoint string, values url.Values) (tokens, error) {
	var result tokens
	err := m.request(ctx, "POST", endpoint, strings.NewReader(values.Encode()), "application/x-www-form-urlencoded", &result)
	if err == nil && (result.Access == "" || !strings.EqualFold(result.Type, "bearer")) {
		err = fmt.Errorf("OAuth endpoint did not return a bearer access token")
	}
	return result, err
}
func random() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// Login reserves a loopback listener before registration. onURL is the only UI
// callback; no provider credentials or tokens are sent to it.
func (m *Manager) Login(ctx context.Context, name, api, clientID string, requestedScopes []string, onURL func(string) error) (Profile, string, error) {
	// A stable localhost callback also supports explicitly registered public clients.
	return m.login(ctx, name, api, clientID, requestedScopes, 49732, onURL)
}

func (m *Manager) login(ctx context.Context, name, api, clientID string, requestedScopes []string, callbackPort int, onURL func(string) error) (Profile, string, error) {
	var p Profile
	requestedScopes, err := normalizeRequestedScopes(requestedScopes)
	if err != nil {
		return p, "", err
	}
	path, err := m.Path(name)
	if err != nil {
		return p, "", err
	}
	unlock, err := local.Lock(ctx, path+".lock")
	if err != nil {
		return p, "", err
	}
	defer unlock()
	api, err = ValidateURL(api)
	if err != nil {
		return p, "", err
	}
	var resource discovery
	if err = m.request(ctx, "GET", api+"/.well-known/oauth-protected-resource/api/v1/workspace", nil, "", &resource); err != nil {
		return p, "", err
	}
	if resource.Resource != api+"/api/v1/workspace" || len(resource.Servers) != 1 {
		return p, "", fmt.Errorf("unexpected OAuth resource or issuer selection")
	}
	issuer, err := ValidateURL(resource.Servers[0])
	if err != nil {
		return p, "", err
	}
	var meta metadata
	if err = m.request(ctx, "GET", issuer+"/.well-known/oauth-authorization-server", nil, "", &meta); err != nil {
		return p, "", err
	}
	if meta.Issuer != issuer || !sameOrigin(issuer, meta.Authorize) || !sameOrigin(issuer, meta.Token) {
		return p, "", fmt.Errorf("OAuth issuer/endpoints do not match discovery")
	}
	supportsPKCE := false
	for _, v := range meta.Challenge {
		if v == "S256" {
			supportsPKCE = true
		}
	}
	if !supportsPKCE {
		return p, "", fmt.Errorf("issuer must support PKCE S256")
	}
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: callbackPort})
	if err != nil {
		return p, "", fmt.Errorf("could not open the sign-in callback on localhost port %d: %w", callbackPort, err)
	}
	defer listener.Close()
	callbackHost := fmt.Sprintf("localhost:%d", listener.Addr().(*net.TCPAddr).Port)
	callback := "http://" + callbackHost + "/callback"
	if clientID == "" {
		old, e := m.Load(name)
		if e == nil && old.Issuer == issuer && old.APIURL == api {
			clientID = old.ClientID
		}
	}
	if clientID == "" {
		if !sameOrigin(issuer, meta.Register) {
			return p, "", fmt.Errorf("issuer has no supported registration endpoint; supply --client-id")
		}
		payload, _ := json.Marshal(map[string]any{"client_name": "Tradebird CLI", "redirect_uris": []string{callback}, "grant_types": []string{"authorization_code", "refresh_token"}, "response_types": []string{"code"}, "token_endpoint_auth_method": "none"})
		var registered struct {
			ID string `json:"client_id"`
		}
		if err = m.request(ctx, "POST", meta.Register, strings.NewReader(string(payload)), "application/json", &registered); err != nil {
			return p, "", err
		}
		clientID = registered.ID
		if clientID == "" {
			return p, "", fmt.Errorf("registration returned no client ID")
		}
	}
	p = Profile{APIURL: api, Issuer: issuer, ClientID: clientID, TokenEndpoint: meta.Token}
	// A replaced/cancelled login must not reuse an old credential with new metadata.
	if err = m.Forget(name); err != nil {
		return p, "", fmt.Errorf("cannot clear the previous OS credential: %w", err)
	}
	// Preserve registration across a cancelled login, without treating it as access.
	if err = m.Save(name, p); err != nil {
		return p, "", err
	}
	state, verifier := random(), random()
	hash := sha256.Sum256([]byte(verifier))
	target, _ := url.Parse(meta.Authorize)
	q := target.Query()
	for k, v := range map[string]string{"response_type": "code", "client_id": clientID, "redirect_uri": callback, "scope": "openid offline_access", "resource": resource.Resource, "state": state, "code_challenge": base64.RawURLEncoding.EncodeToString(hash[:]), "code_challenge_method": "S256"} {
		q.Set(k, v)
	}
	target.RawQuery = q.Encode()
	type reply struct {
		code string
		err  error
	}
	replies := make(chan reply, 1)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if r.Method != "GET" || r.URL.Path != "/callback" || r.Host != callbackHost {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("state") != state {
			http.Error(w, "Invalid login state.", 400)
			return
		}
		result := reply{code: r.URL.Query().Get("code")}
		if providerError := r.URL.Query().Get("error"); providerError != "" {
			result.err = authorizationError(providerError)
		} else if result.code == "" {
			result.err = fmt.Errorf("login callback did not contain an authorization code; start a new login")
		}
		select {
		case replies <- result:
			if result.err != nil {
				fmt.Fprintln(w, "Sign-in failed. Return to your terminal for details.")
			} else {
				fmt.Fprintln(w, "Sign-in received. Return to your terminal.")
			}
		default:
			http.Error(w, "Login already received.", 409)
		}
	})
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	// Close terminates Serve on completion, cancellation or timeout.
	defer server.Close()
	go func() { _ = server.Serve(listener) }()
	address := target.String()
	if len(requestedScopes) > 0 {
		address, err = m.consentURL(ctx, address, requestedScopes)
		if err != nil {
			return p, "", err
		}
	}
	if err = onURL(address); err != nil {
		return p, "", err
	}
	wait, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	var result reply
	select {
	case result = <-replies:
	case <-wait.Done():
		return p, "", fmt.Errorf("login timed out or was cancelled")
	}
	if result.err != nil {
		return p, "", result.err
	}
	token, err := m.exchange(ctx, meta.Token, url.Values{"grant_type": {"authorization_code"}, "client_id": {clientID}, "code": {result.code}, "redirect_uri": {callback}, "code_verifier": {verifier}, "resource": {resource.Resource}})
	if err != nil {
		return p, "", err
	}
	if token.Refresh == "" {
		return p, "", fmt.Errorf("issuer did not return an offline refresh credential")
	}
	if err = m.Store.Set(m.secretKey(name), token.Refresh); err != nil {
		return p, "", fmt.Errorf("cannot save login in OS credential store; use TRADEBIRD_ACCESS_TOKEN for headless environments")
	}
	return p, token.Access, nil
}

func (m *Manager) Token(ctx context.Context, name string, p Profile) (string, error) {
	result, err := m.refresh(ctx, name, p)
	return result.Access, err
}

// TokenSource refreshes before expiry during long commands. Access tokens stay
// in memory; rotating refresh credentials remain in the OS credential store.
func (m *Manager) TokenSource(name string, p Profile) func(context.Context) (string, error) {
	var mu sync.Mutex
	var access string
	var until time.Time
	return func(ctx context.Context) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		if access != "" && time.Now().Before(until) {
			return access, nil
		}
		started := time.Now()
		result, err := m.refresh(ctx, name, p)
		if err != nil {
			return "", err
		}
		access = result.Access
		// An omitted/invalid lifetime is not cached. Bound duration conversion.
		if result.ExpiresIn > 0 && result.ExpiresIn <= 86400 {
			lifetime := time.Duration(result.ExpiresIn) * time.Second
			margin := min(30*time.Second, lifetime/10)
			until = started.Add(lifetime - margin)
		} else {
			until = time.Time{}
		}
		return access, nil
	}
}

func (m *Manager) refresh(ctx context.Context, name string, p Profile) (tokens, error) {
	path, err := m.Path(name)
	if err != nil {
		return tokens{}, err
	}
	unlock, err := local.Lock(ctx, path+".lock")
	if err != nil {
		return tokens{}, err
	}
	defer unlock()
	current, loadErr := m.Load(name)
	if loadErr != nil || current.APIURL != p.APIURL || current.Issuer != p.Issuer || current.ClientID != p.ClientID || current.TokenEndpoint != p.TokenEndpoint || current.TenantID != p.TenantID {
		return tokens{}, fmt.Errorf("profile changed during this command; retry with the intended profile")
	}
	if _, err := ValidateURL(p.APIURL); err != nil {
		return tokens{}, err
	}
	if _, err := ValidateURL(p.Issuer); err != nil {
		return tokens{}, err
	}
	if p.ClientID == "" || !sameOrigin(p.Issuer, p.TokenEndpoint) {
		return tokens{}, fmt.Errorf("run tradebird login first")
	}
	refresh, err := m.Store.Get(m.secretKey(name))
	if err != nil {
		return tokens{}, fmt.Errorf("no stored login; run tradebird login or set TRADEBIRD_ACCESS_TOKEN")
	}
	result, err := m.exchange(ctx, p.TokenEndpoint, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}, "client_id": {p.ClientID}, "resource": {p.APIURL + "/api/v1/workspace"}})
	if err != nil {
		return tokens{}, err
	}
	if result.Refresh != "" {
		if err = m.Store.Set(m.secretKey(name), result.Refresh); err != nil {
			return tokens{}, fmt.Errorf("cannot save refreshed credentials; sign in again")
		}
	}
	return result, nil
}
func (m *Manager) Forget(name string) error { return m.Store.Delete(m.secretKey(name)) }
func OpenBrowser(address string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", address)
	case "darwin":
		cmd = exec.Command("open", address)
	default:
		cmd = exec.Command("xdg-open", address)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
