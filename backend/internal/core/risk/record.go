package risk

import (
	"context"

	"moon/internal/domain"
)

// Record stores every guard result under the attempt, passes and failures alike (Principles VI, XIII).
// The attempt row must already be saved: risk_results has a foreign key to attempts.
func Record(ctx context.Context, st domain.Store, attemptID string, rs []domain.RiskResult) error {
	out := make([]domain.RiskResult, len(rs))
	for i, r := range rs {
		r.AttemptID = attemptID
		out[i] = r
	}
	return st.SaveRiskResults(ctx, attemptID, out)
}
