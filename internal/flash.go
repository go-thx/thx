package internal

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
)

// FlashCookieName is the cookie used to carry flash messages across requests.
// Exposed on internal so both the flash implementation and the thxtest
// helpers refer to a single definition.
const FlashCookieName = "__thx_flash"

// FlashMessage is a one-time message that survives a redirect.
type FlashMessage struct {
	Level   string `json:"level"`
	Message string `json:"message"`
}

// EncodeFlashes serializes flash messages into a cookie value.
func EncodeFlashes(flashes []FlashMessage) (string, error) {
	data, err := json.Marshal(flashes)
	if err != nil {
		return "", fmt.Errorf("marshal flash messages: %w", err)
	}

	return base64.RawURLEncoding.EncodeToString(data), nil
}

// DecodeFlashes parses a cookie value produced by EncodeFlashes.
func DecodeFlashes(value string) ([]FlashMessage, error) {
	data, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return nil, fmt.Errorf("decode flash cookie: %w", err)
	}

	var flashes []FlashMessage
	if err := json.Unmarshal(data, &flashes); err != nil {
		return nil, fmt.Errorf("unmarshal flash cookie: %w", err)
	}

	return flashes, nil
}
