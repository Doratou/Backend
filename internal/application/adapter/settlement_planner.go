package adapter

import (
	"context"

	"github.com/Doratou/Backend/internal/domain/finance"
)

// SettlementPlanner computes optimal transfer edges for a group's net positions.
type SettlementPlanner interface {
	Plan(ctx context.Context, groupID int64, balanceRevision string, positions []finance.Position) ([]finance.Transfer, bool, error)
}
