package auth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

type memoryStore map[string]string

func (s memoryStore) Get(k string) (string, error) {
	v, ok := s[k]
	if !ok {
		return "", errors.New("not found")
	}
	return v, nil
}
func (s memoryStore) Set(k, v string) error { s[k] = v; return nil }
func (s memoryStore) Delete(k string) error { delete(s, k); return nil }

func TestLoginPKCEStateAndRefreshRotation(t *testing.T) {
	for _, withScopes := range []bool{false, true} {
		t.Run(fmt.Sprint(withScopes), func(t *testing.T) {
			var requested []string
			if withScopes {
				requested = []string{"agents:write"}
			}
			var origin, challenge, registeredCallback string
			var exchanges int
			var authorizationQuery url.Values
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/.well-known/oauth-protected-resource/api/v1/workspace":
					json.NewEncoder(w).Encode(discovery{Resource: origin + "/api/v1/workspace", Servers: []string{origin}})
				case "/.well-known/oauth-authorization-server":
					json.NewEncoder(w).Encode(metadata{Issuer: origin, Authorize: origin + "/authorize", Token: origin + "/token", Register: origin + "/register", Challenge: []string{"S256"}})
				case "/register":
					var body struct {
						AuthMethod   string   `json:"token_endpoint_auth_method"`
						RedirectURIs []string `json:"redirect_uris"`
					}
					json.NewDecoder(r.Body).Decode(&body)
					if body.AuthMethod != "none" {
						t.Error("not a public client")
					}
					if len(body.RedirectURIs) != 1 {
						t.Error("expected one registered callback")
					} else {
						registeredCallback = body.RedirectURIs[0]
					}
					json.NewEncoder(w).Encode(map[string]string{"client_id": "test-client"})
				case "/authorize":
					authorizationQuery = r.URL.Query()
					http.SetCookie(w, &http.Cookie{Name: "external_auth", Value: "test-session", Path: "/", HttpOnly: true})
					http.Redirect(w, r, origin+"/app/settings/integrations/connect?external_auth_id=ext_test", http.StatusFound)
				case "/complete":
					cookie, err := r.Cookie("external_auth")
					if err != nil || cookie.Value != "test-session" {
						http.Error(w, "missing browser session", 400)
						return
					}
					w.WriteHeader(200)
				case "/token":
					r.ParseForm()
					exchanges++
					if r.Form.Get("resource") != origin+"/api/v1/workspace" || r.Form.Get("client_id") != "test-client" {
						t.Error("wrong resource or client")
					}
					if r.Form.Get("grant_type") == "authorization_code" {
						if r.Form.Get("redirect_uri") != registeredCallback {
							t.Error("token exchange used a different callback")
						}
						sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
						if base64.RawURLEncoding.EncodeToString(sum[:]) != challenge || r.Form.Get("code") != "approved-code" {
							t.Error("PKCE/code not bound")
						}
						json.NewEncoder(w).Encode(tokens{Access: "access-one", Refresh: "refresh-one", Type: "Bearer"})
					} else {
						if r.Form.Get("refresh_token") != "refresh-one" {
							t.Error("wrong refresh token")
						}
						json.NewEncoder(w).Encode(tokens{Access: "access-two", Refresh: "refresh-two", Type: "Bearer"})
					}
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			origin = server.URL
			store := memoryStore{}
			manager := &Manager{Directory: t.TempDir(), Store: store, HTTP: HTTPClient()}
			p, token, err := manager.login(context.Background(), "test", origin, "", requested, 0, func(address string) error {
				u, e := url.Parse(address)
				if e != nil {
					return e
				}
				q := u.Query()
				if withScopes {
					if u.Path != "/app/settings/integrations/connect/start" || q.Get("requested_scopes") != "agents:write" || q.Get("external_auth_id") != "" {
						t.Fatal("requested permissions did not reach browser bootstrap")
					}
					jar, _ := cookiejar.New(nil)
					browser := HTTPClient()
					browser.Jar = jar
					response, err := browser.Get(q.Get("authorize"))
					if err != nil {
						t.Fatal(err)
					}
					response.Body.Close()
					response, err = browser.Get(origin + "/complete")
					if err != nil {
						t.Fatal(err)
					}
					response.Body.Close()
					if response.StatusCode != 200 {
						t.Fatal("provider cookie was not established in the browser")
					}
					q = authorizationQuery
				} else if u.Path != "/authorize" || authorizationQuery != nil {
					t.Fatal("ordinary login must open the provider directly")
				}
				challenge = q.Get("code_challenge")
				if q.Get("scope") != "openid offline_access" || q.Get("code_challenge_method") != "S256" || q.Get("resource") != origin+"/api/v1/workspace" {
					t.Fatal("invalid authorization request")
				}
				callback := q.Get("redirect_uri")
				if callback == "" || callback != registeredCallback {
					t.Fatal("authorization used a different callback")
				}
				res, e := http.Get(callback + "?state=wrong&code=bad")
				if e != nil {
					return e
				}
				res.Body.Close()
				if res.StatusCode != 400 {
					t.Fatal("wrong state accepted")
				}
				res, e = http.Get(callback + "?state=" + url.QueryEscape(q.Get("state")) + "&code=approved-code")
				if e != nil {
					return e
				}
				res.Body.Close()
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if token != "access-one" {
				t.Fatal("wrong token")
			}
			token, err = manager.Token(context.Background(), "test", p)
			if err != nil {
				t.Fatal(err)
			}
			if token != "access-two" || store[manager.secretKey("test")] != "refresh-two" || exchanges != 2 {
				t.Fatal("refresh was not rotated")
			}
			raw, err := io.ReadAll(strings.NewReader(previewProfile(p)))
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(raw), "refresh") || strings.Contains(string(raw), "access-one") {
				t.Fatal("profile contains credentials")
			}
		})
	}
}
func previewProfile(p Profile) string { b, _ := json.Marshal(p); return string(b) }
func TestURLAndProfileBoundaries(t *testing.T) {
	for _, v := range []string{"http://remote.example", "https://user:password@example.com", "https://example.com/path", "https://example.com?secret=x"} {
		if _, err := ValidateURL(v); err == nil {
			t.Errorf("accepted %s", v)
		}
	}
	manager := Manager{Directory: t.TempDir()}
	for _, v := range []string{"../other", "a/b", "", strings.Repeat("a", 65)} {
		if _, err := manager.Path(v); err == nil {
			t.Errorf("accepted profile %s", v)
		}
	}
	if sameOrigin("https://issuer.example", "https://evil.example/token") {
		t.Fatal("cross-origin endpoint accepted")
	}
}

func TestTokenSourceRefreshesExpiredTokensAndRotatesCredentials(t *testing.T) {
	count := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Error(err)
		}
		if r.Form.Get("refresh_token") != fmt.Sprintf("refresh-%d", count) {
			t.Error("refresh rotation lost")
		}
		count++
		_ = json.NewEncoder(w).Encode(tokens{Access: fmt.Sprintf("access-%d", count), Refresh: fmt.Sprintf("refresh-%d", count), Type: "Bearer", ExpiresIn: 1})
	}))
	defer server.Close()
	manager := &Manager{Directory: t.TempDir(), Store: memoryStore{}, HTTP: HTTPClient()}
	profile := Profile{APIURL: server.URL, Issuer: server.URL, TokenEndpoint: server.URL + "/token", ClientID: "test", TenantID: "company"}
	if err := manager.Save("test", profile); err != nil {
		t.Fatal(err)
	}
	if err := manager.Store.Set(manager.secretKey("test"), "refresh-0"); err != nil {
		t.Fatal(err)
	}
	source := manager.TokenSource("test", profile)
	for i := 0; i < 2; i++ {
		token, err := source(t.Context())
		if err != nil || token != "access-1" {
			t.Fatal(token, err)
		}
	}
	if count != 1 {
		t.Fatal("fresh access token was not reused")
	}
	time.Sleep(time.Second)
	token, err := source(t.Context())
	if err != nil || token != "access-2" || count != 2 {
		t.Fatal("expired token was not refreshed", err)
	}
	profile.TenantID = "another-company"
	if err := manager.Save("test", profile); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Second)
	if _, err = source(t.Context()); err == nil {
		t.Fatal("changed company profile was silently accepted")
	}
}
