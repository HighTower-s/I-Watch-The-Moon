package thai

import (
	"testing"
	"unicode"

	"moon/internal/domain"
)

func hasThai(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Thai, r) {
			return true
		}
	}
	return false
}

func TestEveryCodeHasThaiText(t *testing.T) {
	codes := []string{"liquidity_spread", "liquidity_volume", "uncertain", "rate_limited", "not_connected",
		"kill_switch_on", "price_moved", "preview_expired", "no_withdraw_unconfirmed", "invalid_session",
		"confirm_required", "bad_request", "verify_failed", "already_connected", "bad_host", "bad_origin", "bad_token"}
	for _, c := range domain.AllChecks {
		codes = append(codes, string(c))
	}
	for _, n := range BitkubCodes {
		codes = append(codes, "bitkub_"+n)
	}
	for _, c := range codes {
		if s, ok := Text(c); !ok || !hasThai(s) {
			t.Errorf("code %q has no Thai text", c)
		}
	}
	if !hasThai(AbandonConfirmation) {
		t.Error("abandon confirmation is not Thai")
	}
}

func TestMessagesAreAllThai(t *testing.T) {
	for c, s := range messages {
		if !hasThai(s) {
			t.Errorf("code %q text %q has no Thai", c, s)
		}
	}
}

func TestMustFallsBackToThai(t *testing.T) {
	if !hasThai(Must("no_such_code")) {
		t.Error("fallback is not Thai")
	}
}
