package bitkub

import "testing"

// The docs (research B1) give these two payloads but no key, so no expected signature. The hex digests
// below were computed independently with `openssl dgst -sha256 -hmac test-secret` over the exact payload.
// Whether Bitkub's HMAC key is the API secret (H3/B2) is only proven by the first signed call.
func TestSignPayloadMatchesDocsExamples(t *testing.T) {
	get := signPayload("1699381086593", "GET", "/api/v3/market/my-order-history", "sym=BTC_THB", nil)
	if want := "1699381086593GET/api/v3/market/my-order-history?sym=BTC_THB"; get != want {
		t.Fatalf("GET payload = %q, want %q", get, want)
	}
	body := []byte(`{"sym":"thb_btc","amt":1000,"rat":10,"typ":"limit"}`)
	post := signPayload("1699376552354", "POST", "/api/v3/market/place-bid", "", body)
	if want := `1699376552354POST/api/v3/market/place-bid{"sym":"thb_btc","amt":1000,"rat":10,"typ":"limit"}`; post != want {
		t.Fatalf("POST payload = %q, want %q", post, want)
	}
}

func TestSignKnownAnswer(t *testing.T) {
	tests := []struct{ payload, want string }{
		{"1699381086593GET/api/v3/market/my-order-history?sym=BTC_THB", "4710a6b10e3c69e99c5ad9d6a076c8f9c83337e08340d1f32fbe88b620760d58"},
		{`1699376552354POST/api/v3/market/place-bid{"sym":"thb_btc","amt":1000,"rat":10,"typ":"limit"}`, "e4055be5847588a1f5f2133560f6e66e875cc6a6dab2e2a43f79cb0a7baf84f4"},
	}
	for _, tc := range tests {
		if got := sign("test-secret", tc.payload); got != tc.want {
			t.Errorf("sign(%q) = %s, want %s", tc.payload, got, tc.want)
		}
	}
}
