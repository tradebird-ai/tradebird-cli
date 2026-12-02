package cli

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestValidationErrorPreservesField(t *testing.T) {
	response := &http.Response{StatusCode: 409, Body: io.NopCloser(strings.NewReader(`{"error":{"code":"agent_configuration_unavailable","message":"Check configuration","param":"definition.model","request_id":"req-validation"}}`))}
	_, err := decode[struct{}](response, nil)
	var failure *Failure
	if !errors.As(err, &failure) || failure.Param != "definition.model" || failure.RequestID != "req-validation" || failure.Code != "agent_configuration_unavailable" {
		t.Fatalf("validation error lost context: %#v", err)
	}
}
