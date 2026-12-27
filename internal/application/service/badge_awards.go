package service

import (
	"time"

	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/finance"
	domain_db "github.com/Doratou/Backend/internal/domain/repository/DB"
)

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

// evaluateGroupAwards computes the deterministic single-winner awards for a closed group
// purely from repository aggregates and the group's settlement ledger.
func evaluateGroupAwards(input *domain_db.GroupAwardCalculationInput, awardedAt time.Time) ([]entity.GroupAward, error) {
	if input == nil || len(input.ActiveMembers) == 0 {
		return nil, nil
	}

	memberByID := make(map[int64]domain_db.GroupAwardMemberInput, len(input.ActiveMembers))
	for _, m := range input.ActiveMembers {
		memberByID[m.MemberID] = m
	}

	netByMember, err := computeMemberNetBalances(input)
	if err != nil {
		return nil, err
	}

	expenseByMember := make(map[int64]domain_db.GroupAwardExpenseSummary, len(input.Expenses))
	for _, e := range input.Expenses {
		expenseByMember[e.MemberID] = e
	}
	shareByMember := make(map[int64]domain_db.GroupAwardShareSummary, len(input.Shares))
	for _, sh := range input.Shares {
		shareByMember[sh.MemberID] = sh
	}

	awards := make([]entity.GroupAward, 0, 8)
	appendAward := func(key enum.GroupAwardKey, memberID, metricValue int64) {
		m, ok := memberByID[memberID]
		if !ok {
			return
		}
		awards = append(awards, entity.GroupAward{
			GroupID:     input.GroupID,
			MemberID:    m.MemberID,
			UserID:      m.UserID,
			AwardKey:    key,
			MetricValue: metricValue,
			AwardedAt:   awardedAt,
		})
	}

	// 1. GROUP_SPONSOR: highest total expense amount paid across at least 2 group expenses.
	if input.ExpenseTotalCount >= 2 {
		if w, ok := pickBestCandidate(
			input.Expenses,
			func(c domain_db.GroupAwardExpenseSummary) bool {
				_, active := memberByID[c.MemberID]
				return active && c.TotalAmountToman > 0
			},
			func(a, b domain_db.GroupAwardExpenseSummary) bool {
				if a.TotalAmountToman != b.TotalAmountToman {
					return a.TotalAmountToman > b.TotalAmountToman
				}
				if a.ExpenseCount != b.ExpenseCount {
					return a.ExpenseCount > b.ExpenseCount
				}
				if !a.LastExpenseAt.Equal(b.LastExpenseAt) {
					return a.LastExpenseAt.Before(b.LastExpenseAt)
				}
				return a.MemberID < b.MemberID
			},
		); ok {
			appendAward(enum.GroupAwardKeySponsor, w.MemberID, w.TotalAmountToman)
		}
	}

	// 2. GROUP_FAST_SETTLER: earliest debtor with >= 1 confirmed settlement and net balance >= 0.
	if w, ok := pickBestCandidate(
		input.Settlements,
		func(c domain_db.GroupAwardSettlementSummary) bool {
			_, active := memberByID[c.MemberID]
			return active && c.SuccessCount >= 1 && !c.LastConfirmedAt.IsZero() && netByMember[c.MemberID] >= 0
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
	); ok {
		elapsedSec := int64(w.LastConfirmedAt.Sub(input.GroupCreatedAt).Seconds())
		if elapsedSec < 0 {
			elapsedSec = 0
		}
		appendAward(enum.GroupAwardKeyFastSettler, w.MemberID, elapsedSec)
	}

	// 3. GROUP_ACCOUNTANT: most logged expenses (>= 3), tie-broken by expenses with receipts.
	if w, ok := pickBestCandidate(
		input.Expenses,
		func(c domain_db.GroupAwardExpenseSummary) bool {
			_, active := memberByID[c.MemberID]
			return active && c.ExpenseCount >= 3
		},
		func(a, b domain_db.GroupAwardExpenseSummary) bool {
			if a.ExpenseCount != b.ExpenseCount {
				return a.ExpenseCount > b.ExpenseCount
			}
			if a.ReceiptCount != b.ReceiptCount {
				return a.ReceiptCount > b.ReceiptCount
			}
			if !a.LastExpenseAt.Equal(b.LastExpenseAt) {
				return a.LastExpenseAt.Before(b.LastExpenseAt)
			}
			return a.MemberID < b.MemberID
		},
	); ok {
		appendAward(enum.GroupAwardKeyAccountant, w.MemberID, w.ExpenseCount)
	}

	// 4. GROUP_ALL_ROUNDER: most claimed GROUP checklist items (>= 2).
	if w, ok := pickBestCandidate(
		input.Checklists,
		func(c domain_db.GroupAwardChecklistSummary) bool {
			_, active := memberByID[c.MemberID]
			return active && c.ClaimedCount >= 2
		},
		func(a, b domain_db.GroupAwardChecklistSummary) bool {
			if a.ClaimedCount != b.ClaimedCount {
				return a.ClaimedCount > b.ClaimedCount
			}
			if !a.LastUpdatedAt.Equal(b.LastUpdatedAt) {
				return a.LastUpdatedAt.Before(b.LastUpdatedAt)
			}
			return a.MemberID < b.MemberID
		},
	); ok {
		appendAward(enum.GroupAwardKeyAllRounder, w.MemberID, w.ClaimedCount)
	}

	// 5. GROUP_PHOTOGRAPHER: most uploaded GALLERY_IMAGE items (>= 5).
	if w, ok := pickBestCandidate(
		input.GalleryImages,
		func(c domain_db.GroupAwardGallerySummary) bool {
			_, active := memberByID[c.MemberID]
			return active && c.ImageCount >= 5
		},
		func(a, b domain_db.GroupAwardGallerySummary) bool {
			if a.ImageCount != b.ImageCount {
				return a.ImageCount > b.ImageCount
			}
			if !a.LastCreatedAt.Equal(b.LastCreatedAt) {
				return a.LastCreatedAt.Before(b.LastCreatedAt)
			}
			return a.MemberID < b.MemberID
		},
	); ok {
		appendAward(enum.GroupAwardKeyPhotographer, w.MemberID, w.ImageCount)
	}

	// 6. GROUP_DEMOCRAT: highest created + distinct voted polls when >= 2 polls exist in the group.
	if input.PollTotalCount >= 2 {
		if w, ok := pickBestCandidate(
			input.Polls,
			func(c domain_db.GroupAwardPollSummary) bool {
				_, active := memberByID[c.MemberID]
				return active && (c.CreatedCount+c.VotedPollCount) > 0
			},
			func(a, b domain_db.GroupAwardPollSummary) bool {
				sa := a.CreatedCount + a.VotedPollCount
				sb := b.CreatedCount + b.VotedPollCount
				if sa != sb {
					return sa > sb
				}
				if a.VotedPollCount != b.VotedPollCount {
					return a.VotedPollCount > b.VotedPollCount
				}
				if !a.LastActivityAt.Equal(b.LastActivityAt) {
					return a.LastActivityAt.Before(b.LastActivityAt)
				}
				return a.MemberID < b.MemberID
			},
		); ok {
			appendAward(enum.GroupAwardKeyDemocrat, w.MemberID, w.CreatedCount+w.VotedPollCount)
		}
	}

	// 7. GROUP_LUCKY_ONE: most user lucky draw wins when >= 1 completed draw exists in the group.
	if input.LuckyDrawTotal >= 1 {
		if w, ok := pickBestCandidate(
			input.LuckyDraws,
			func(c domain_db.GroupAwardLuckyDrawSummary) bool {
				_, active := memberByID[c.MemberID]
				return active && c.WinCount >= 1
			},
			func(a, b domain_db.GroupAwardLuckyDrawSummary) bool {
				if a.WinCount != b.WinCount {
					return a.WinCount > b.WinCount
				}
				if !a.LastDrawAt.Equal(b.LastDrawAt) {
					return a.LastDrawAt.Before(b.LastDrawAt)
				}
				return a.MemberID < b.MemberID
			},
		); ok {
			appendAward(enum.GroupAwardKeyLuckyOne, w.MemberID, w.WinCount)
		}
	}

	// 8. GROUP_SPECIAL_GUEST: lowest direct spend among settled expense participants in >= 3-member groups with >= 2 expenses.
	if len(input.ActiveMembers) >= 3 && input.ExpenseTotalCount >= 2 {
		type guestCandidate struct {
			memberID   int64
			paidToman  int64
			shareToman int64
			joinedAt   time.Time
		}
		candidates := make([]guestCandidate, 0, len(input.ActiveMembers))
		for _, m := range input.ActiveMembers {
			if netByMember[m.MemberID] < 0 {
				continue
			}
			exp := expenseByMember[m.MemberID]
			sh := shareByMember[m.MemberID]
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
		if w, ok := pickBestCandidate(
			candidates,
			nil,
			func(a, b guestCandidate) bool {
				if a.paidToman != b.paidToman {
					return a.paidToman < b.paidToman
				}
				if a.shareToman != b.shareToman {
					return a.shareToman > b.shareToman
				}
				if !a.joinedAt.Equal(b.joinedAt) {
					return a.joinedAt.Before(b.joinedAt)
				}
				return a.memberID < b.memberID
			},
		); ok {
			appendAward(enum.GroupAwardKeySpecialGuest, w.memberID, w.paidToman)
		}
	}

	return awards, nil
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
