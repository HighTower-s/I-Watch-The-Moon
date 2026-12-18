package bitkub

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
)

// signPayload builds `{timestamp}{METHOD}{/api/path}{?query or body}` (research B1). A GET carries its query
// string after "?"; a POST carries its JSON body.
func signPayload(timestamp, method, path, query string, body []byte) string {
	p := timestamp + method + path
	if query != "" {
		p += "?" + query
	}
	return p + string(body)
}

// sign is HMAC-SHA256 in hex. The key is presumed to be the API secret (H3); the first signed call proves it.
func sign(secretKey, payload string) string {
	m := hmac.New(sha256.New, []byte(secretKey))
	m.Write([]byte(payload))
	return hex.EncodeToString(m.Sum(nil))
}
