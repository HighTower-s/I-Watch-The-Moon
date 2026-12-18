// Package bitkub implements domain.Exchange against the Bitkub REST API (research.md).
// This file is the client core: server time, signing, rate limits, error mapping.
package bitkub

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/shopspring/decimal"
	"golang.org/x/time/rate"

	"moon/internal/domain"
	"moon/internal/secret"
)

// group is a rate-limit bucket: one limiter per endpoint group (B16).
type group int

const (
	grpPlace group = iota
	grpCancel
	grpOpenOrders
	grpHistory
	grpOrderInfo
	grpBook
	grpServerTime
	grpBalances
)

// limits are requests per second, kept below the documented limits (B16: 150, 200, 150, 100, 100, 100, 200, 150).
var limits = map[group]rate.Limit{
	grpPlace: 100, grpCancel: 150, grpOpenOrders: 100, grpHistory: 70,
	grpOrderInfo: 70, grpBook: 70, grpServerTime: 150, grpBalances: 100,
}

// blockFor is how long Bitkub blocks a client after a 429 (B16).
const blockFor = 30 * time.Second

// Client is the Bitkub REST client (v3 market, v4 wallet). It implements domain.Exchange; SetCredentials gives it
// the key pair, which it keeps as Secrets.
type Client struct {
	base string
	hc   *http.Client
	now  func() time.Time

	mu           sync.Mutex
	key, sec     secret.Secret
	blockedUntil time.Time
	limiters     map[group]*rate.Limiter

	symMu    sync.Mutex
	symCache []domain.Symbol
	symAt    time.Time
}

// New builds a client for baseURL (https://api.bitkub.com). A nil hc gets a 10 s timeout client.
func New(baseURL string, hc *http.Client) *Client {
	if hc == nil {
		hc = &http.Client{Timeout: 10 * time.Second}
	}
	c := &Client{base: strings.TrimRight(baseURL, "/"), hc: hc, now: time.Now, limiters: map[group]*rate.Limiter{}}
	for g, l := range limits {
		c.limiters[g] = rate.NewLimiter(l, 5)
	}
	return c
}

// SetCredentials sets (or, with zero Secrets, clears) the key pair. Signed calls fail without it.
func (c *Client) SetCredentials(key, sec secret.Secret) {
	c.mu.Lock()
	c.key, c.sec = key, sec
	c.mu.Unlock()
}

func (c *Client) creds() (key, sec secret.Secret) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.key, c.sec
}

// symbolOf renders a THB pair as lowercase, coin first (B18, H5).
func symbolOf(coin string) string { return strings.ToLower(coin) + "_thb" }

// num is a decimal rendered as a JSON number without trailing zeros (B4, D2).
type num decimal.Decimal

// MarshalJSON writes the number unquoted and without trailing zeros.
func (n num) MarshalJSON() ([]byte, error) { return []byte(decimal.Decimal(n).String()), nil }

// placeBody renders a limit order body: sym, amt, rat, typ, client_id (B4).
func placeBody(sym string, amt, rat decimal.Decimal, clientID string) ([]byte, error) {
	return json.Marshal(struct {
		Sym      string `json:"sym"`
		Amt      num    `json:"amt"`
		Rat      num    `json:"rat"`
		Typ      string `json:"typ"`
		ClientID string `json:"client_id,omitempty"`
	}{sym, num(amt), num(rat), "limit", clientID})
}

func (c *Client) get(ctx context.Context, g group, path string, q map[string]string, signed bool) ([]byte, error) {
	v := url.Values{}
	for k, val := range q {
		v.Set(k, val)
	}
	return c.do(ctx, g, http.MethodGet, path, v.Encode(), nil, signed)
}

// post is always signed. A failure that leaves the order's fate unknown wraps domain.ErrUncertain (Principle VII).
func (c *Client) post(ctx context.Context, g group, path string, body []byte) ([]byte, error) {
	return c.do(ctx, g, http.MethodPost, path, "", body, true)
}

func (c *Client) do(ctx context.Context, g group, method, path, query string, body []byte, signed bool) ([]byte, error) {
	if err := c.admit(ctx, g); err != nil {
		return nil, err
	}
	var key, sec secret.Secret
	var ts string
	if signed {
		if key, sec = c.creds(); !key.IsSet() || !sec.IsSet() {
			return nil, errors.New("not connected: no credentials")
		}
		ms, err := c.ServerTime(ctx)
		if err != nil {
			return nil, err // nothing was sent yet, so this is not uncertain
		}
		ts = strconv.FormatInt(ms, 10)
	}

	u := c.base + path
	if query != "" {
		u += "?" + query
	}
	req, err := http.NewRequestWithContext(ctx, method, u, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if signed {
		req.Header.Set("X-BTK-APIKEY", key.Reveal())
		req.Header.Set("X-BTK-TIMESTAMP", ts)
		req.Header.Set("X-BTK-SIGN", sign(sec.Reveal(), signPayload(ts, method, path, query, body)))
	}

	// From here a POST may have reached Bitkub.
	uncertain := method == http.MethodPost
	fail := func(err error) error {
		if uncertain {
			return fmt.Errorf("%w: %s", domain.ErrUncertain, err)
		}
		return err
	}

	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, fail(errors.New(redactURL(err)))
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fail(err)
	}

	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		c.mu.Lock()
		c.blockedUntil = c.now().Add(blockFor)
		c.mu.Unlock()
		return nil, &domain.ExchangeError{Code: "rate_limited", Message: "HTTP 429"} // rejected, so not uncertain
	case resp.StatusCode >= 500:
		return nil, fail(&domain.ExchangeError{Code: "bitkub_90", Message: "HTTP " + strconv.Itoa(resp.StatusCode)})
	}

	if xe := apiError(resp.StatusCode, data); xe != nil {
		return nil, xe
	}
	if resp.StatusCode >= 400 {
		return nil, &domain.ExchangeError{Code: "http_" + strconv.Itoa(resp.StatusCode), Message: "unexpected HTTP status"}
	}
	if method == http.MethodPost && !json.Valid(data) {
		return nil, fail(errors.New("unreadable response"))
	}
	return data, nil
}

// admit refuses during a 429 block and otherwise waits for the group's limiter.
func (c *Client) admit(ctx context.Context, g group) error {
	c.mu.Lock()
	blocked := c.now().Before(c.blockedUntil)
	c.mu.Unlock()
	if blocked {
		return &domain.ExchangeError{Code: "rate_limited", Message: "blocked after HTTP 429"}
	}
	return c.limiters[g].Wait(ctx)
}

// apiError maps v3 `{"error":N}` and v4 `{"code":"...","message":"..."}` bodies. v4 success is
// `{"code":"0","message":"success","data":...}` (rest-v4.md), so any other code is an error.
func apiError(status int, data []byte) *domain.ExchangeError {
	var e struct {
		Error   json.Number `json:"error"`
		Code    string      `json:"code"`
		Message string      `json:"message"`
	}
	if len(data) == 0 || data[0] != '{' || json.Unmarshal(data, &e) != nil {
		return nil
	}
	if n, err := e.Error.Int64(); err == nil && n != 0 {
		return &domain.ExchangeError{Code: "bitkub_" + strconv.FormatInt(n, 10), Message: "Bitkub error " + strconv.FormatInt(n, 10)}
	}
	if e.Code != "" && e.Code != "0" {
		return &domain.ExchangeError{Code: "bitkub_" + e.Code, Message: e.Message}
	}
	return nil
}

// ServerTime returns Bitkub's clock in milliseconds; every signed call uses it (D15).
func (c *Client) ServerTime(ctx context.Context) (int64, error) {
	data, err := c.do(ctx, grpServerTime, http.MethodGet, "/api/v3/servertime", "", nil, false)
	if err != nil {
		return 0, err
	}
	ms, err := strconv.ParseInt(strings.TrimSpace(string(data)), 10, 64)
	if err != nil || ms <= 0 {
		return 0, errors.New("servertime: unexpected response")
	}
	return ms, nil
}

// redactURL keeps a transport error's reason but drops the URL (it can hold a query string).
func redactURL(err error) string {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err.Error()
	}
	return err.Error()
}
