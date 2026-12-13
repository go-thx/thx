package thx

import (
	"encoding/base64"
	"encoding/json"
	"unicode/utf8"

	"github.com/go-thx/thx/internal"
)

const (
	flashCookieName    = internal.FlashCookieName
	flashMaxMessages   = 5
	flashMaxMessageLen = 200
	flashMaxCookieLen  = 3072
)

type flashPendingKey struct{}
type flashConsumedKey struct{}

// FlashMessage is a one-time message that survives a redirect.
type FlashMessage struct {
	Level   string `json:"level"`
	Message string `json:"message"`
}

// Flash stores a flash message that will be available on the next request.
// Typically called before a redirect. Common levels: "success", "error",
// "info", "warning". Messages are truncated to 200 runes and at most
// 5 messages are stored per redirect. Stored in an HttpOnly cookie.
func Flash(ctx Context, level, message string) {
	message = truncateRunes(message, flashMaxMessageLen)

	pending := getPending(ctx)
	if len(pending) >= flashMaxMessages {
		return
	}

	pending = append(pending, FlashMessage{Level: level, Message: message})
	ctx.SetValue(flashPendingKey{}, pending)
	writeFlashCookie(ctx, pending)
}

// Flashes reads and clears all flash messages. Returns nil if there are none.
// The cookie is deleted after reading. Subsequent calls in the same request
// return nil — flashes are consumed exactly once.
func Flashes(ctx Context) []FlashMessage {
	if _, ok := ctx.Value(flashConsumedKey{}).(bool); ok {
		return nil
	}

	flashes := readFlashCookie(ctx)
	ctx.SetValue(flashConsumedKey{}, true)
	ctx.SetValue(flashPendingKey{}, []FlashMessage(nil))
	clearFlashCookie(ctx)

	if len(flashes) == 0 {
		return nil
	}

	return flashes
}

// getPending returns flash messages queued in the current request,
// falling back to reading from the cookie if none are queued yet.
func getPending(ctx Context) []FlashMessage {
	if pending, ok := ctx.Value(flashPendingKey{}).([]FlashMessage); ok {
		return pending
	}
	return readFlashCookie(ctx)
}

// readFlashCookie decodes flash messages from the cookie, applying
// size and count limits. Returns nil if the cookie is absent or invalid.
func readFlashCookie(ctx Context) []FlashMessage {
	raw := ctx.Cookie(flashCookieName)
	if raw == "" {
		return nil
	}
	if len(raw) > flashMaxCookieLen {
		clearFlashCookie(ctx)
		return nil
	}
	data, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		clearFlashCookie(ctx)
		return nil
	}
	var flashes []FlashMessage
	if err := json.Unmarshal(data, &flashes); err != nil {
		clearFlashCookie(ctx)
		return nil
	}

	if len(flashes) > flashMaxMessages {
		flashes = flashes[:flashMaxMessages]
	}
	for i := range flashes {
		flashes[i].Message = truncateRunes(flashes[i].Message, flashMaxMessageLen)
	}

	return flashes
}

// writeFlashCookie encodes flash messages into a base64 cookie.
// Silently drops the write if the encoded payload exceeds the size limit.
func writeFlashCookie(ctx Context, flashes []FlashMessage) {
	data, err := json.Marshal(flashes)
	if err != nil {
		return
	}
	encoded := base64.RawURLEncoding.EncodeToString(data)
	if len(encoded) > flashMaxCookieLen {
		return
	}
	ctx.SetCookie(flashCookieName, encoded, 0, false)
}

// clearFlashCookie deletes the flash cookie from the response.
func clearFlashCookie(ctx Context) {
	ctx.DelCookie(flashCookieName)
}

// truncateRunes truncates the string to at most max runes.
func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max])
}

// FlashSuccess is a shorthand for Flash(ctx, "success", message).
func FlashSuccess(ctx Context, message string) { Flash(ctx, "success", message) }

// FlashError is a shorthand for Flash(ctx, "error", message).
func FlashError(ctx Context, message string) { Flash(ctx, "error", message) }

// FlashInfo is a shorthand for Flash(ctx, "info", message).
func FlashInfo(ctx Context, message string) { Flash(ctx, "info", message) }

// FlashWarning is a shorthand for Flash(ctx, "warning", message).
func FlashWarning(ctx Context, message string) { Flash(ctx, "warning", message) }
