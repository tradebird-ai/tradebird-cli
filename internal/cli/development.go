package cli

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
)

// Source responses may include 100 MiB of base64-encoded project files. Keep
// ordinary API responses at their smaller limit.
func decodeDevelopmentSource[T any](response *http.Response, err error) (T, error) {
	return decodeBounded[T](response, err, 140<<20)
}

func developmentJSON[T any](path string) (T, error) {
	var result T
	input, e := os.Open(path)
	if e != nil {
		return result, e
	}
	defer input.Close()
	info, e := input.Stat()
	if e != nil {
		return result, e
	}
	if !info.Mode().IsRegular() || info.Size() > 140<<20 {
		return result, failure("invalid_input", "Use a regular JSON file smaller than 140 MiB.", 2)
	}
	decoder := json.NewDecoder(io.LimitReader(input, 140<<20+1))
	decoder.DisallowUnknownFields()
	if e = decoder.Decode(&result); e != nil {
		return result, failure("invalid_input", "Input does not match the development operation's JSON schema.", 2)
	}
	var extra json.RawMessage
	if !errors.Is(decoder.Decode(&extra), io.EOF) {
		return result, failure("invalid_input", "Input must contain one JSON object.", 2)
	}
	return result, nil
}
