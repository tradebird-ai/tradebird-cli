package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
)

// Empty-body success is authored in the contract, including HTTP 200. Other
// operations retain their required JSON parser; failures keep structured errors.
func decodeEmptyOperation(response *http.Response, err error) (json.RawMessage, error) {
	if err != nil || response == nil || response.StatusCode < 200 || response.StatusCode >= 300 {
		return decode[json.RawMessage](response, err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 4097))
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(data)) != 0 {
		return nil, failure("protocol_error", "Service returned a body for an empty-response operation.", 1)
	}
	return json.RawMessage("null"), nil
}
