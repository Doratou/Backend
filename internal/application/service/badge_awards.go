package service

import (
	"time"

	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/finance"
	domain_db "github.com/Doratou/Backend/internal/domain/repository/DB"
)

type groupAwardContext struct {
	input           *domain_db.GroupAwardCalculationInput
	awardedAt       time.Time
	memberByID      map[int64]domain_db.GroupAwardMemberInput
	netByMember     map[int64]int64
	expenseByMember map[int64]domain_db.GroupAwardExpenseSummary
	shareByMember   map[int64]domain_db.GroupAwardShareSummary
}

var groupAwardEvaluators = []func(*groupAwardContext) (entity.GroupAward, bool){
	(*groupAwardContext).evalSponsor,
	(*groupAwardContext).evalFastSettler,
	(*groupAwardContext).evalAccountant,
	(*groupAwardContext).evalAllRounder,
	(*groupAwardContext).evalPhotographer,
	(*groupAwardContext).evalDemocrat,
	(*groupAwardContext).evalLuckyOne,
	(*groupAwardContext).evalSpecialGuest,
}

// evaluateGroupAwards computes deterministic single-winner awards for a closed group
// purely from repository aggregates and the group's settlement ledger.
func evaluateGroupAwards(input *domain_db.GroupAwardCalculationInput, awardedAt time.Time) ([]entity.GroupAward, error) {
	ctx, err := newGroupAwardContext(input, awardedAt)
	if err != nil || ctx == nil {
		return nil, err
	}

	awards := make([]entity.GroupAward, 0, len(groupAwardEvaluators))
	for _, evaluate := range groupAwardEvaluators {
		if award, ok := evaluate(ctx); ok {
			awards = append(awards, award)
		}
	}
	return awards, nil
}

func newGroupAwardContext(input *domain_db.GroupAwardCalculationInput, awardedAt time.Time) (*groupAwardContext, error) {
	if input == nil || len(input.ActiveMembers) == 0 {
		return nil, nil
	}

	netByMember, err := computeMemberNetBalances(input)
	if err != nil {
		return nil, err
	}

	memberByID := make(map[int64]domain_db.GroupAwardMemberInput, len(input.ActiveMembers))
	for _, m := range input.ActiveMembers {
		memberByID[m.MemberID] = m
	}

	expenseByMember := make(map[int64]domain_db.GroupAwardExpenseSummary, len(input.Expenses))
	for _, e := range input.Expenses {
		expenseByMember[e.MemberID] = e
	}

	shareByMember := make(map[int64]domain_db.GroupAwardShareSummary, len(input.Shares))
	for _, sh := range input.Shares {
		shareByMember[sh.MemberID] = sh
	}

	return &groupAwardContext{
		input:           input,
		awardedAt:       awardedAt,
		memberByID:      memberByID,
		netByMember:     netByMember,
		expenseByMember: expenseByMember,
		shareByMember:   shareByMember,
	}, nil
}

func (c *groupAwardContext) isActive(memberID int64) bool {
	_, ok := c.memberByID[memberID]
	return ok
}

func (c *groupAwardContext) buildAward(key enum.GroupAwardKey, memberID, metricValue int64) (entity.GroupAward, bool) {
	m, ok := c.memberByID[memberID]
	if !ok {
		return entity.GroupAward{}, false
	}
	return entity.GroupAward{
		GroupID:     c.input.GroupID,
		MemberID:    m.MemberID,
		UserID:      m.UserID,
		AwardKey:    key,
		MetricValue: metricValue,
		AwardedAt:   c.awardedAt,
	}, true
}

func (c *groupAwardContext) evalSponsor() (entity.GroupAward, bool) {
	if c.input.ExpenseTotalCount < 2 {
		return entity.GroupAward{}, false
	}
	w, ok := pickBestCandidate(
		c.input.Expenses,
		func(e domain_db.GroupAwardExpenseSummary) bool {
			return c.isActive(e.MemberID) && e.TotalAmountToman > 0
		},
		func(a, b domain_db.GroupAwardExpenseSummary) bool {
			if a.TotalAmountToman != b.TotalAmountToman {
				return a.TotalAmountToman > b.TotalAmountToman
			}
			if a.ExpenseCount != b.ExpenseCount {
				return a.ExpenseCount > b.ExpenseCount
			}
			return earlierTimeThenMember(a.LastExpenseAt, a.MemberID, b.LastExpenseAt, b.MemberID)
		},
	)
	if !ok {
		return entity.GroupAward{}, false
	}
	return c.buildAward(enum.GroupAwardKeySponsor, w.MemberID, w.TotalAmountToman)
}

func (c *groupAwardContext) evalFastSettler() (entity.GroupAward, bool) {
	w, ok := pickBestCandidate(
		c.input.Settlements,
		func(s domain_db.GroupAwardSettlementSummary) bool {
			return c.isActive(s.MemberID) && s.SuccessCount >= 1 && !s.LastConfirmedAt.IsZero() && c.netByMember[s.MemberID] >= 0
		},
		func(a, b domain_db.GroupAwardSettlementSummary) bool {
			if !a.LastConfirmedAt.Equal(b.LastConfirmedAt) {
				return a.LastConfirmedAt.Before(b.LastConfirmedAt)
			}
			if a.TotalAmountToman != b.TotalAmountToman {
				return a.TotalAmountToman > b.TotalAmountToman
			}
			return a.MemberID < b.MemberID
		},
	)
	if !ok {
		return entity.GroupAward{}, false
	}
	elapsedSec := max(int64(w.LastConfirmedAt.Sub(c.input.GroupCreatedAt).Seconds()), 0)
	return c.buildAward(enum.GroupAwardKeyFastSettler, w.MemberID, elapsedSec)
}

func (c *groupAwardContext) evalAccountant() (entity.GroupAward, bool) {
	w, ok := pickBestCandidate(
		c.input.Expenses,
		func(e domain_db.GroupAwardExpenseSummary) bool {
			return c.isActive(e.MemberID) && e.ExpenseCount >= 3
		},
		func(a, b domain_db.GroupAwardExpenseSummary) bool {
			if a.ExpenseCount != b.ExpenseCount {
				return a.ExpenseCount > b.ExpenseCount
			}
			if a.ReceiptCount != b.ReceiptCount {
				return a.ReceiptCount > b.ReceiptCount
			}
			return earlierTimeThenMember(a.LastExpenseAt, a.MemberID, b.LastExpenseAt, b.MemberID)
		},
	)
	if !ok {
		return entity.GroupAward{}, false
	}
	return c.buildAward(enum.GroupAwardKeyAccountant, w.MemberID, w.ExpenseCount)
}

func (c *groupAwardContext) evalAllRounder() (entity.GroupAward, bool) {
	w, ok := pickBestCandidate(
		c.input.Checklists,
		func(item domain_db.GroupAwardChecklistSummary) bool {
			return c.isActive(item.MemberID) && item.ClaimedCount >= 2
		},
		func(a, b domain_db.GroupAwardChecklistSummary) bool {
			if a.ClaimedCount != b.ClaimedCount {
				return a.ClaimedCount > b.ClaimedCount
			}
			return earlierTimeThenMember(a.LastUpdatedAt, a.MemberID, b.LastUpdatedAt, b.MemberID)
		},
	)
	if !ok {
		return entity.GroupAward{}, false
	}
	return c.buildAward(enum.GroupAwardKeyAllRounder, w.MemberID, w.ClaimedCount)
}

func (c *groupAwardContext) evalPhotographer() (entity.GroupAward, bool) {
	w, ok := pickBestCandidate(
		c.input.GalleryImages,
		func(g domain_db.GroupAwardGallerySummary) bool {
			return c.isActive(g.MemberID) && g.ImageCount >= 5
		},
		func(a, b domain_db.GroupAwardGallerySummary) bool {
			if a.ImageCount != b.ImageCount {
				return a.ImageCount > b.ImageCount
			}
			return earlierTimeThenMember(a.LastCreatedAt, a.MemberID, b.LastCreatedAt, b.MemberID)
		},
	)
	if !ok {
		return entity.GroupAward{}, false
	}
	return c.buildAward(enum.GroupAwardKeyPhotographer, w.MemberID, w.ImageCount)
}

func (c *groupAwardContext) evalDemocrat() (entity.GroupAward, bool) {
	if c.input.PollTotalCount < 2 {
		return entity.GroupAward{}, false
	}
	w, ok := pickBestCandidate(
		c.input.Polls,
		func(p domain_db.GroupAwardPollSummary) bool {
			return c.isActive(p.MemberID) && (p.CreatedCount+p.VotedPollCount) > 0
		},
		func(a, b domain_db.GroupAwardPollSummary) bool {
			sa, sb := a.CreatedCount+a.VotedPollCount, b.CreatedCount+b.VotedPollCount
			if sa != sb {
				return sa > sb
			}
			if a.VotedPollCount != b.VotedPollCount {
				return a.VotedPollCount > b.VotedPollCount
			}
			return earlierTimeThenMember(a.LastActivityAt, a.MemberID, b.LastActivityAt, b.MemberID)
		},
	)
	if !ok {
		return entity.GroupAward{}, false
	}
	return c.buildAward(enum.GroupAwardKeyDemocrat, w.MemberID, w.CreatedCount+w.VotedPollCount)
}

func (c *groupAwardContext) evalLuckyOne() (entity.GroupAward, bool) {
	if c.input.LuckyDrawTotal < 1 {
		return entity.GroupAward{}, false
	}
	w, ok := pickBestCandidate(
		c.input.LuckyDraws,
		func(d domain_db.GroupAwardLuckyDrawSummary) bool {
			return c.isActive(d.MemberID) && d.WinCount >= 1
		},
		func(a, b domain_db.GroupAwardLuckyDrawSummary) bool {
			if a.WinCount != b.WinCount {
				return a.WinCount > b.WinCount
			}
			return earlierTimeThenMember(a.LastDrawAt, a.MemberID, b.LastDrawAt, b.MemberID)
		},
	)
	if !ok {
		return entity.GroupAward{}, false
	}
	return c.buildAward(enum.GroupAwardKeyLuckyOne, w.MemberID, w.WinCount)
}

func (c *groupAwardContext) evalSpecialGuest() (entity.GroupAward, bool) {
	if len(c.input.ActiveMembers) < 3 || c.input.ExpenseTotalCount < 2 {
		return entity.GroupAward{}, false
	}
	type guestCandidate struct {
		memberID   int64
		paidToman  int64
		shareToman int64
		joinedAt   time.Time
	}
	candidates := make([]guestCandidate, 0, len(c.input.ActiveMembers))
	for _, m := range c.input.ActiveMembers {
		if c.netByMember[m.MemberID] < 0 {
			continue
		}
		exp := c.expenseByMember[m.MemberID]
		sh := c.shareByMember[m.MemberID]
		if exp.ExpenseCount == 0 && sh.ShareCount == 0 {
			continue
		}
		candidates = append(candidates, guestCandidate{
			memberID:   m.MemberID,
			paidToman:  exp.TotalAmountToman,
			shareToman: sh.TotalShareToman,
			joinedAt:   m.JoinedAt,
		})
	}
	w, ok := pickBestCandidate(
		candidates,
		nil,
		func(a, b guestCandidate) bool {
			if a.paidToman != b.paidToman {
				return a.paidToman < b.paidToman
			}
			if a.shareToman != b.shareToman {
				return a.shareToman > b.shareToman
			}
			return earlierTimeThenMember(a.joinedAt, a.memberID, b.joinedAt, b.memberID)
		},
	)
	if !ok {
		return entity.GroupAward{}, false
	}
	return c.buildAward(enum.GroupAwardKeySpecialGuest, w.memberID, w.paidToman)
}

func pickBestCandidate[T any](items []T, eligible func(T) bool, better func(cand, best T) bool) (T, bool) {
	var best T
	found := false
	for _, item := range items {
		if eligible != nil && !eligible(item) {
			continue
		}
		if !found || better(item, best) {
			best = item
			found = true
		}
	}
	return best, found
}

func earlierTimeThenMember(aTime time.Time, aMember int64, bTime time.Time, bMember int64) bool {
	if !aTime.Equal(bTime) {
		return aTime.Before(bTime)
	}
	return aMember < bMember
}

func computeMemberNetBalances(input *domain_db.GroupAwardCalculationInput) (map[int64]int64, error) {
	net := make(map[int64]int64, len(input.ActiveMembers))
	if input.LedgerData == nil {
		return net, nil
	}
	ledger, err := finance.NewLedger(*input.LedgerData)
	if err != nil {
		return nil, err
	}
	positions, err := ledger.Positions()
	if err != nil {
		return nil, err
	}
	for _, pos := range positions {
		net[pos.MemberID] = pos.NetToman
	}
	return net, nil
}
