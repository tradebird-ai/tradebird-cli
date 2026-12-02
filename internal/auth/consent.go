package auth

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// These are editable UI preferences, never OAuth token scopes or granted authority.
func normalizeRequestedScopes(requested []string) ([]string, error) {
	scopes := make([]string, 0, len(requested))
	for _, raw := range requested {
		if readBusinessScope(raw) == "" {
			return nil, fmt.Errorf("unsupported business --scope %q", raw)
		}
		if !slices.Contains(scopes, raw) {
			scopes = append(scopes, raw)
		}
	}
	impliedReads := make(map[string]bool)
	for _, scope := range scopes {
		if read := readBusinessScope(scope); read != scope {
			impliedReads[read] = true
		}
	}
	scopes = slices.DeleteFunc(scopes, func(scope string) bool { return impliedReads[scope] })
	return scopes, nil
}

var externalAuthID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// Discover the configured Tradebird page from one issuer redirect. The browser
// must then restart authorization itself so provider session cookies are set.
func (m *Manager) consentURL(ctx context.Context, authorize string, scopes []string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, authorize, nil)
	if err != nil {
		return "", fmt.Errorf("invalid authorization endpoint")
	}
	res, err := m.HTTP.Do(req)
	if err != nil {
		return "", fmt.Errorf("could not start requested-permission login; check connectivity")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusFound && res.StatusCode != http.StatusSeeOther {
		return "", fmt.Errorf("provider did not return a standalone consent redirect (HTTP %d); retry login without --scope", res.StatusCode)
	}
	target, err := url.Parse(res.Header.Get("Location"))
	if err != nil || target.User != nil || target.Fragment != "" || target.Opaque != "" || target.Path != "/app/settings/integrations/connect" {
		return "", fmt.Errorf("provider did not return a Tradebird consent page; retry login without --scope")
	}
	if _, err = ValidateURL(target.Scheme + "://" + target.Host); err != nil {
		return "", fmt.Errorf("provider returned an unsafe consent URL")
	}
	query := target.Query()
	ids := query["external_auth_id"]
	if len(ids) != 1 || !externalAuthID.MatchString(ids[0]) {
		return "", fmt.Errorf("provider returned an invalid consent request")
	}
	target.Path += "/start"
	target.RawQuery = url.Values{"authorize": {authorize}, "requested_scopes": {strings.Join(scopes, " ")}}.Encode()
	return target.String(), nil
}

// Never print provider descriptions or arbitrary callback values, which may
// contain account details or tokens. Standard error codes are sufficient here.
func authorizationError(code string) error {
	switch code {
	case "access_denied":
		return fmt.Errorf("authorization provider denied login (access_denied); start a new login")
	case "invalid_request", "unauthorized_client", "unsupported_response_type", "invalid_scope", "server_error", "temporarily_unavailable", "login_required", "consent_required", "interaction_required":
		return fmt.Errorf("authorization provider rejected login (%s); start a new login", code)
	default:
		return fmt.Errorf("authorization provider rejected login; start a new login")
	}
}
