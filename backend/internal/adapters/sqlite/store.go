// Package sqlite implements domain.Store on SQLite (modernc.org/sqlite, no cgo). History only, never secrets.
package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/shopspring/decimal"
	_ "modernc.org/sqlite" // registers the "sqlite" driver

	schema "moon/db"
	sqlcdb "moon/internal/adapters/sqlite/db"
	"moon/internal/domain"
)

// timeLayout is fixed width so text order is time order.
const timeLayout = "2006-01-02T15:04:05.000000000Z"

// Store implements domain.Store on SQLite.
type Store struct {
	db    *sql.DB
	q     *sqlcdb.Queries
	clock domain.Clock
}

var _ domain.Store = (*Store)(nil)

// Open opens (creating if needed) the database at path and applies the schema. Use ":memory:" only with
// a single connection; tests use a temp file.
func Open(path string, clock domain.Clock) (*Store, error) {
	d, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, err
	}
	if _, err := d.Exec(schema.Schema); err != nil {
		d.Close()
		return nil, fmt.Errorf("apply schema: %w", err)
	}
	return &Store{db: d, q: sqlcdb.New(d), clock: clock}, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

func ts(t time.Time) string { return t.UTC().Format(timeLayout) }

func parseTime(v string) (time.Time, error) { return time.ParseInLocation(timeLayout, v, time.UTC) }

func nullStr(v string) sql.NullString { return sql.NullString{String: v, Valid: v != ""} }

func b2i(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

// SaveAttempt implements domain.Store.
func (s *Store) SaveAttempt(ctx context.Context, a domain.Attempt) error {
	return s.q.InsertAttempt(ctx, sqlcdb.InsertAttemptParams{
		ID: a.ID, CreatedAt: ts(a.CreatedAt), Coin: a.Coin, Side: string(a.Side),
		AmountThb: a.AmountTHB.String(), AmountCoin: a.AmountCoin.String(), Price: a.Price.String(),
		DryRun: b2i(a.DryRun), BitkubOrderID: nullStr(a.BitkubOrderID), Status: string(a.Status),
		RejectReason: nullStr(a.RejectReason), UpdatedAt: ts(a.UpdatedAt),
	})
}

// UpdateAttempt implements domain.Store.
func (s *Store) UpdateAttempt(ctx context.Context, id string, status domain.Status, bitkubID, rejectReason string) error {
	n, err := s.q.UpdateAttempt(ctx, sqlcdb.UpdateAttemptParams{
		Status: string(status), BitkubOrderID: nullStr(bitkubID), RejectReason: nullStr(rejectReason), UpdatedAt: ts(s.clock.Now()), ID: id,
	})
	if err != nil {
		return err
	}
	if n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// SaveRiskResults implements domain.Store.
func (s *Store) SaveRiskResults(ctx context.Context, attemptID string, rs []domain.RiskResult) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := s.q.WithTx(tx)
	for _, r := range rs {
		if err := q.InsertRiskResult(ctx, sqlcdb.InsertRiskResultParams{
			AttemptID: attemptID, Check: string(r.Check), Passed: b2i(r.Passed), Detail: r.Detail, CreatedAt: ts(r.CreatedAt),
		}); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SaveFill implements domain.Store.
func (s *Store) SaveFill(ctx context.Context, f domain.Fill) error {
	return s.q.InsertFill(ctx, sqlcdb.InsertFillParams{
		ID: f.ID, AttemptID: f.AttemptID, Quantity: f.Quantity.String(), Price: f.Price.String(),
		FeeThb: f.FeeTHB.String(), FilledAt: ts(f.FilledAt),
	})
}

// SaveMismatch implements domain.Store.
func (s *Store) SaveMismatch(ctx context.Context, m domain.Mismatch) error {
	return s.q.InsertMismatch(ctx, sqlcdb.InsertMismatchParams{
		ID: m.ID, DetectedAt: ts(m.DetectedAt), AttemptID: nullStr(m.AttemptID), Kind: string(m.Kind),
		LocalValue: m.LocalValue, BitkubValue: m.BitkubValue, Resolution: m.Resolution,
	})
}

// Attempts implements domain.Store.
func (s *Store) Attempts(ctx context.Context, limit int, before time.Time) ([]domain.Attempt, error) {
	b := "9999-12-31T23:59:59.999999999Z"
	if !before.IsZero() {
		b = ts(before)
	}
	if limit <= 0 {
		limit = -1 // SQLite: no limit
	}
	rows, err := s.q.ListAttempts(ctx, sqlcdb.ListAttemptsParams{Before: b, MaxRows: int64(limit)})
	if err != nil {
		return nil, err
	}
	out := make([]domain.Attempt, 0, len(rows))
	for _, r := range rows {
		a, err := toAttempt(r)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

// InFlight implements domain.Store.
func (s *Store) InFlight(ctx context.Context, coin string, side domain.Side) (bool, error) {
	n, err := s.q.CountInFlight(ctx, sqlcdb.CountInFlightParams{Coin: coin, Side: string(side)})
	return n > 0, err
}

// NonTerminal implements domain.Store.
func (s *Store) NonTerminal(ctx context.Context) ([]domain.Attempt, error) {
	rows, err := s.q.ListNonTerminalAttempts(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Attempt, 0, len(rows))
	for _, r := range rows {
		a, err := toAttempt(r)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

// Fills implements domain.Store.
func (s *Store) Fills(ctx context.Context, attemptID string) ([]domain.Fill, error) {
	rows, err := s.q.ListFillsByAttempt(ctx, attemptID)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Fill, 0, len(rows))
	for _, r := range rows {
		f := domain.Fill{ID: r.ID, AttemptID: r.AttemptID}
		for _, p := range []struct {
			in  string
			out *decimal.Decimal
		}{{r.Quantity, &f.Quantity}, {r.Price, &f.Price}, {r.FeeThb, &f.FeeTHB}} {
			if *p.out, err = decimal.NewFromString(p.in); err != nil {
				return nil, fmt.Errorf("fill %s: bad decimal %q: %w", r.ID, p.in, err)
			}
		}
		if f.FilledAt, err = parseTime(r.FilledAt); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, nil
}

// RiskResults implements domain.Store.
func (s *Store) RiskResults(ctx context.Context, attemptID string) ([]domain.RiskResult, error) {
	rows, err := s.q.ListRiskResultsByAttempt(ctx, attemptID)
	if err != nil {
		return nil, err
	}
	out := make([]domain.RiskResult, 0, len(rows))
	for _, r := range rows {
		at, err := parseTime(r.CreatedAt)
		if err != nil {
			return nil, err
		}
		out = append(out, domain.RiskResult{AttemptID: r.AttemptID, Check: domain.Check(r.Check), Passed: r.Passed == 1, Detail: r.Detail, CreatedAt: at})
	}
	return out, nil
}

// ListMismatches implements domain.Store.
func (s *Store) ListMismatches(ctx context.Context, limit int) ([]domain.Mismatch, error) {
	if limit <= 0 {
		limit = -1 // SQLite: no limit
	}
	rows, err := s.q.ListMismatches(ctx, int64(limit))
	if err != nil {
		return nil, err
	}
	out := make([]domain.Mismatch, 0, len(rows))
	for _, r := range rows {
		at, err := parseTime(r.DetectedAt)
		if err != nil {
			return nil, err
		}
		out = append(out, domain.Mismatch{ID: r.ID, DetectedAt: at, AttemptID: r.AttemptID.String, Kind: domain.MismatchKind(r.Kind),
			LocalValue: r.LocalValue, BitkubValue: r.BitkubValue, Resolution: r.Resolution})
	}
	return out, nil
}

func toAttempt(r sqlcdb.Attempt) (domain.Attempt, error) {
	var err error
	a := domain.Attempt{
		ID: r.ID, Coin: r.Coin, Side: domain.Side(r.Side), DryRun: r.DryRun == 1,
		BitkubOrderID: r.BitkubOrderID.String, Status: domain.Status(r.Status), RejectReason: r.RejectReason.String,
	}
	if a.CreatedAt, err = parseTime(r.CreatedAt); err != nil {
		return a, err
	}
	if a.UpdatedAt, err = parseTime(r.UpdatedAt); err != nil {
		return a, err
	}
	for _, f := range []struct {
		in  string
		out *decimal.Decimal
	}{{r.AmountThb, &a.AmountTHB}, {r.AmountCoin, &a.AmountCoin}, {r.Price, &a.Price}} {
		if *f.out, err = decimal.NewFromString(f.in); err != nil {
			return a, fmt.Errorf("attempt %s: bad decimal %q: %w", r.ID, f.in, err)
		}
	}
	return a, nil
}
