// Package secret keeps credentials out of logs, JSON and error text (Principle XI).
package secret

import (
	"io"
	"log/slog"
	"strings"
)

const redacted = "[redacted]"

// Secret holds a credential. Every way of printing it gives "[redacted]"; only Reveal returns the value.
// It is a struct so a plain string(s) conversion cannot leak it.
type Secret struct{ v string }

func New(v string) Secret { return Secret{v} }

// Reveal returns the value; call it only where the credential is actually used (signing).
func (s Secret) Reveal() string { return s.v }

func (s Secret) IsSet() bool { return s.v != "" }

func (Secret) String() string               { return redacted }
func (Secret) GoString() string             { return redacted }
func (Secret) LogValue() slog.Value         { return slog.StringValue(redacted) }
func (Secret) MarshalJSON() ([]byte, error) { return []byte(`"` + redacted + `"`), nil }
func (Secret) MarshalText() ([]byte, error) { return []byte(redacted), nil }

// sensitiveKeys are attribute names whose values are always redacted, whatever their type.
var sensitiveKeys = []string{"key", "secret", "token", "password", "authorization", "sign", "signature"}

func sensitive(k string) bool {
	k = strings.ToLower(k)
	for _, s := range sensitiveKeys {
		if strings.Contains(k, s) {
			return true
		}
	}
	return false
}

// NewHandler returns a text slog handler that redacts attributes with credential-like names
// (api_key, api_secret, X-MOON-TOKEN, ...) and any Secret value.
func NewHandler(w io.Writer, level slog.Leveler) slog.Handler {
	return slog.NewTextHandler(w, &slog.HandlerOptions{
		Level: level,
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			if a.Key != slog.TimeKey && a.Key != slog.LevelKey && a.Key != slog.MessageKey && sensitive(a.Key) {
				return slog.String(a.Key, redacted)
			}
			return a
		},
	})
}
