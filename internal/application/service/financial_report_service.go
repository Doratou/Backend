package service

import (
	"context"
	"errors"
	"math"
	"slices"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/Doratou/Backend/internal/domain/finance"
	"github.com/Doratou/Backend/internal/domain/groupadmin"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
	domainDB "github.com/Doratou/Backend/internal/domain/repository/DB"
	"github.com/Doratou/Backend/internal/infrastructure/database"
)

const settlementOptimizationTimeout = 2 * time.Second

type financialReportService struct {
	repo    domainDB.FinancialReportRepository
	users   domainDB.UserRepository
	readTrx database.TrxManager
	urls    adapter.AttachmentURLResolver
	plans   domainDB.GroupPlanRepository
	friends domainDB.FriendshipRepository
	planner adapter.SettlementPlanner
}

type directSettlementPlanner struct{}

// NewDirectSettlementPlanner returns the default CPU-backed settlement planner.
func NewDirectSettlementPlanner() adapter.SettlementPlanner {
	return &directSettlementPlanner{}
}

func (p *directSettlementPlanner) Plan(ctx context.Context, _ int64, _ string, positions []finance.Position) ([]finance.Transfer, bool, error) {
	solverCtx, cancel := context.WithTimeout(ctx, settlementOptimizationTimeout)
	defer cancel()
	return finance.SettlementTransfers(solverCtx, positions)
}

func NewFinancialReportService(repo domainDB.FinancialReportRepository, users domainDB.UserRepository, readTrx database.TrxManager, urls adapter.AttachmentURLResolver, plans domainDB.GroupPlanRepository, friends domainDB.FriendshipRepository, planners ...adapter.SettlementPlanner) adapter.FinancialReportService {
	planner := NewDirectSettlementPlanner()
	if len(planners) > 0 && planners[0] != nil {
		planner = planners[0]
	}
	return &financialReportService{repo: repo, users: users, readTrx: readTrx, urls: urls, plans: plans, friends: friends, planner: planner}
}

func (s *financialReportService) readGroup(ctx context.Context, userID, groupID int64, read func(context.Context, dto.FinancialReportContext, *entity.Group) error) error {
	if userID <= 0 || groupID <= 0 {
		return exception.ErrBadRequest
	}
	return s.readTrx.WithTransaction(ctx, func(txCtx context.Context) error {
		user, err := s.users.FindByID(txCtx, userID)
		if err != nil {
			return err
		}
		if user.Status != enum.UserStatusActive {
			return exception.ErrUserInactive
		}
		group, err := s.repo.FindGroup(txCtx, groupID)
		if err != nil {
			return err
		}
		if groupadmin.Allows(txCtx, userID, groupID, groupadmin.Read) {
			if user.SystemRole != enum.UserRoleAdmin {
				return exception.ErrForbiddenRole
			}
			return read(txCtx, dto.FinancialReportContext{GroupID: groupID, GroupStatus: group.Status, Currency: "TOMAN"}, group)
		}
		viewer, err := s.repo.FindViewerMemberID(txCtx, groupID, userID)
		if err != nil {
			return err
		}
		return read(txCtx, dto.FinancialReportContext{GroupID: groupID, GroupStatus: group.Status, ViewerMemberID: viewer, Currency: "TOMAN"}, group)
	})
}

func (s *financialReportService) Overview(ctx context.Context, userID, groupID int64) (*dto.FinancialOverviewResponse, error) {
	var report dto.FinancialOverviewResponse
	err := s.readGroup(ctx, userID, groupID, func(tx context.Context, scope dto.FinancialReportContext, group *entity.Group) error {
		totals, err := s.repo.OverviewTotals(tx, groupID, scope.ViewerMemberID)
		if err != nil {
			return err
		}
		counts, err := s.repo.CountPersonalSettlements(tx, groupID, scope.ViewerMemberID)
		if err != nil {
			return err
		}
		positions, _, _, err := s.settlementPositions(tx, groupID, group.Status == enum.GroupStatusClosed)
		if err != nil {
			return err
		}
		netSettlements := totals.MyConfirmedSentToman - totals.MyConfirmedReceivedToman
		if netSettlements > 0 && totals.MyExpensePaidToman > math.MaxInt64-netSettlements {
			return exception.ErrFinancialAmountOutOfRange
		}
		now := time.Now()
		report = dto.FinancialOverviewResponse{
			FinancialReportContext: scope,
			GroupExpensesToman:     totals.GroupExpensesToman, MyExpenseShareToman: totals.MyExpenseShareToman,
			MyExpensePaidToman: totals.MyExpensePaidToman, MyConfirmedSentToman: totals.MyConfirmedSentToman,
			MyConfirmedReceivedToman: totals.MyConfirmedReceivedToman, MyNetPaidToman: totals.MyExpensePaidToman + netSettlements,
			ReceiptCounts: counts, CanCreateExpenses: group.IsActiveAt(now), CanRegisterPayments: group.AcceptsSettlementAt(now),
			SettlementDeadlineAt: group.SettlementDeadlineAt,
		}
		if scope.ViewerMemberID == 0 {
			report.CanCreateExpenses, report.CanRegisterPayments = false, false
			counts, err := s.repo.CountGroupSettlements(tx, groupID)
			if err != nil {
				return err
			}
			report.GroupReceiptCounts = &counts
		}
		for _, position := range positions {
			if position.MemberID == scope.ViewerMemberID {
				report.NetAmountToman = position.NetToman
				break
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &report, nil
}

func (s *financialReportService) ExpenseShares(ctx context.Context, userID, groupID int64, owedByMe bool, pagination dto.ExpensePaginationRequest) (*dto.ExpenseShareReport, error) {
	page, limit, offset, err := expensePagination(pagination.Page, pagination.Limit)
	if err != nil {
		return nil, err
	}
	report, edges, members, total, err := s.expenseReport(ctx, userID, groupID, owedByMe, limit, offset)
	if err != nil {
		return nil, err
	}
	items := make([]dto.ExpenseReportItem, 0, len(edges))
	for _, edge := range edges {
		party := edge.FromMemberID
		if owedByMe {
			party = edge.ToMemberID
		}
		items = append(items, dto.ExpenseReportItem{ExpenseReportEdge: edge, Counterparty: members[party]})
	}
	return &dto.ExpenseShareReport{FinancialReportContext: report, Items: items,
		Pagination: dto.PaginationResponse{Page: page, Limit: limit, Total: total}}, nil
}

func (s *financialReportService) ExpenseGraph(ctx context.Context, userID, groupID int64) (*dto.ExpenseGraphReport, error) {
	var report dto.ExpenseGraphReport
	var members []entity.GroupMember
	err := s.readGroup(ctx, userID, groupID, func(tx context.Context, scope dto.FinancialReportContext, _ *entity.Group) error {
		shares, _, err := s.repo.ListExpenseShares(tx, groupID, 0, 0, 0, 0)
		if err != nil {
			return err
		}
		settlements, err := s.repo.ListConfirmedSettlements(tx, groupID)
		if err != nil {
			return err
		}
		report.FinancialReportContext = scope
		report.Edges = make([]dto.ExpenseGraphEdge, 0, len(shares))
		report.SettlementEdges = make([]dto.ConfirmedSettlementEdge, 0, len(settlements))
		memberIDs := make(map[int64]bool)
		for _, share := range shares {
			if err := addGraphAmount(&report.Summary.ExpenseShares, share.AmountToman); err != nil {
				return err
			}
			report.Edges = append(report.Edges, dto.ExpenseGraphEdge{
				ExpenseReportEdge: toExpenseReportEdge(share), Type: enum.FinancialGraphEdgeExpenseShare,
			})
			memberIDs[share.FromMemberID], memberIDs[share.ToMemberID] = true, true
		}
		for _, settlement := range settlements {
			if err := addGraphAmount(&report.Summary.ConfirmedSettlements, settlement.AmountToman); err != nil {
				return err
			}
			report.SettlementEdges = append(report.SettlementEdges, dto.ConfirmedSettlementEdge{
				Transfer: settlement.Transfer, SettlementID: settlement.SettlementID, Type: enum.FinancialGraphEdgeConfirmedSettlement,
				PaidAt: settlement.PaidAt, ConfirmedAt: settlement.ConfirmedAt,
			})
			memberIDs[settlement.FromMemberID], memberIDs[settlement.ToMemberID] = true, true
		}
		ids := make([]int64, 0, len(memberIDs))
		for id := range memberIDs {
			ids = append(ids, id)
		}
		members, err = s.repo.ListMembers(tx, groupID, ids)
		return err
	})
	if err != nil {
		return nil, err
	}
	profiles, err := s.memberProfiles(ctx, userID, members)
	if err != nil {
		return nil, err
	}
	report.Nodes = make([]dto.FinancialReportMember, 0, len(members))
	for _, member := range members {
		report.Nodes = append(report.Nodes, profiles[member.ID])
	}
	domainlogger.FromContext(ctx).Debug(ctx, "raw expense graph loaded",
		domainlogger.String("event", "finance.expense_graph"), domainlogger.Int64("group_id", groupID),
		domainlogger.Int("expense_edges", len(report.Edges)), domainlogger.Int("settlement_edges", len(report.SettlementEdges)))
	return &report, nil
}

func toExpenseReportEdge(share domainDB.ExpenseReportShare) dto.ExpenseReportEdge {
	return dto.ExpenseReportEdge{Transfer: share.Transfer, ShareID: share.ShareID,
		ExpenseID: share.ExpenseID, ExpenseTitle: share.ExpenseTitle, OccurredAt: share.OccurredAt}
}

func addGraphAmount(totals *dto.GraphTotals, amount int64) error {
	if amount > math.MaxInt64-totals.TotalAmountToman {
		return exception.ErrFinancialAmountOutOfRange
	}
	totals.Count++
	totals.TotalAmountToman += amount
	return nil
}

func (s *financialReportService) expenseReport(ctx context.Context, userID, groupID int64, owedByMe bool, limit, offset int) (dto.FinancialReportContext, []dto.ExpenseReportEdge, map[int64]dto.FinancialReportMember, int64, error) {
	var report dto.FinancialReportContext
	var shares []domainDB.ExpenseReportShare
	var members []entity.GroupMember
	var total int64
	err := s.readGroup(ctx, userID, groupID, func(txCtx context.Context, scope dto.FinancialReportContext, _ *entity.Group) error {
		report = scope
		var from, to int64
		if owedByMe {
			from = scope.ViewerMemberID
		} else {
			to = scope.ViewerMemberID
		}
		var err error
		shares, total, err = s.repo.ListExpenseShares(txCtx, groupID, from, to, limit, offset)
		if err != nil {
			return err
		}
		ids := make(map[int64]bool)
		for _, share := range shares {
			ids[share.FromMemberID], ids[share.ToMemberID] = true, true
		}
		memberIDs := make([]int64, 0, len(ids))
		for id := range ids {
			memberIDs = append(memberIDs, id)
		}
		members, err = s.repo.ListMembers(txCtx, groupID, memberIDs)
		return err
	})
	if err != nil {
		return report, nil, nil, 0, err
	}

	profiles, err := s.memberProfiles(ctx, userID, members)
	if err != nil {
		return report, nil, nil, 0, err
	}
	edges := make([]dto.ExpenseReportEdge, 0, len(shares))
	for _, share := range shares {
		edges = append(edges, toExpenseReportEdge(share))
	}
	return report, edges, profiles, total, nil
}

func (s *financialReportService) SettlementGraph(ctx context.Context, userID, groupID int64) (*dto.SettlementGraphReport, error) {
	scope, positions, edges, members, err := s.settlementPlan(ctx, userID, groupID)
	if err != nil {
		return nil, err
	}
	profiles, err := s.memberProfiles(ctx, userID, members)
	if err != nil {
		return nil, err
	}
	nodes := make([]dto.SettlementGraphNode, 0, len(positions))
	for _, position := range positions {
		nodes = append(nodes, dto.SettlementGraphNode{FinancialReportMember: profiles[position.MemberID], NetAmountToman: position.NetToman})
	}
	var totals dto.GraphTotals
	for _, edge := range edges {
		if err := addGraphAmount(&totals, edge.AmountToman); err != nil {
			return nil, err
		}
	}
	return &dto.SettlementGraphReport{SettlementReportContext: scope, Nodes: nodes, Edges: edges, Summary: totals}, nil
}

func (s *financialReportService) MySettlements(ctx context.Context, userID, groupID int64) (*dto.MySettlementReport, error) {
	scope, positions, edges, members, err := s.settlementPlan(ctx, userID, groupID)
	if err != nil {
		return nil, err
	}
	viewer := scope.ViewerMemberID
	report := &dto.MySettlementReport{SettlementReportContext: scope, Outgoing: make([]dto.SettlementReportItem, 0), Incoming: make([]dto.SettlementReportItem, 0)}
	counterparties := make(map[int64]bool)
	for _, edge := range edges {
		if edge.FromMemberID == viewer {
			counterparties[edge.ToMemberID] = true
		} else if edge.ToMemberID == viewer {
			counterparties[edge.FromMemberID] = true
		}
	}
	members = slices.DeleteFunc(members, func(member entity.GroupMember) bool { return !counterparties[member.ID] })
	profiles, err := s.memberProfiles(ctx, userID, members)
	if err != nil {
		return nil, err
	}
	for _, edge := range edges {
		if edge.FromMemberID == viewer {
			report.Outgoing = append(report.Outgoing, dto.SettlementReportItem{Transfer: edge, Counterparty: profiles[edge.ToMemberID]})
			report.TotalToPayToman += edge.AmountToman
		} else if edge.ToMemberID == viewer {
			report.Incoming = append(report.Incoming, dto.SettlementReportItem{Transfer: edge, Counterparty: profiles[edge.FromMemberID]})
			report.TotalToReceiveToman += edge.AmountToman
		}
	}
	for _, position := range positions {
		if position.MemberID == viewer {
			report.NetAmountToman = position.NetToman
			break
		}
	}
	return report, nil
}

func (s *financialReportService) settlementPlan(ctx context.Context, userID, groupID int64) (dto.SettlementReportContext, []finance.Position, []finance.Transfer, []entity.GroupMember, error) {
	var report dto.SettlementReportContext
	var members []entity.GroupMember
	var positions []finance.Position
	var snapshot *entity.GroupSettlementSnapshot
	err := s.readGroup(ctx, userID, groupID, func(txCtx context.Context, scope dto.FinancialReportContext, group *entity.Group) error {
		var err error
		report = dto.SettlementReportContext{FinancialReportContext: scope,
			CanRegisterPayments: scope.ViewerMemberID != 0 && group.AcceptsSettlementAt(time.Now()), IsFinal: scope.GroupStatus == enum.GroupStatusClosed}
		positions, snapshot, report.BalanceRevision, err = s.settlementPositions(txCtx, groupID, report.IsFinal)
		if err != nil {
			return err
		}
		if snapshot != nil {
			report.IsOptimal = snapshot.IsOptimal
		}
		ids := make([]int64, 0, len(positions))
		for _, position := range positions {
			ids = append(ids, position.MemberID)
		}
		members, err = s.repo.ListMembers(txCtx, groupID, ids)
		return err
	})
	if err != nil {
		return report, nil, nil, nil, err
	}
	log := domainlogger.FromContext(ctx)
	fields := []domainlogger.Field{domainlogger.Int64("group_id", groupID), domainlogger.Int("position_count", len(positions))}
	if snapshot != nil {
		log.Debug(ctx, "archived settlement plan loaded", append(fields,
			domainlogger.String("event", "finance.settlement_snapshot_loaded"), domainlogger.Int("edge_count", len(snapshot.Edges)))...)
		return report, positions, snapshot.Edges, members, nil
	}
	started := time.Now()
	edges, optimal, err := s.planner.Plan(ctx, groupID, report.BalanceRevision, positions)
	if err != nil {
		return report, nil, nil, nil, financialCalculationError(err)
	}
	report.IsOptimal = optimal
	fields = append(fields, domainlogger.String("event", "finance.settlement_plan_ready"),
		domainlogger.Int("edge_count", len(edges)), domainlogger.Bool("is_optimal", optimal),
		domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))
	if optimal {
		log.Debug(ctx, "settlement plan ready", fields...)
	} else {
		log.Info(ctx, "settlement plan ready without optimality guarantee", fields...)
	}
	return report, positions, edges, members, nil
}

func (s *financialReportService) settlementPositions(ctx context.Context, groupID int64, final bool) ([]finance.Position, *entity.GroupSettlementSnapshot, string, error) {
	if final && s.plans != nil {
		snapshot, err := s.plans.FindSettlementSnapshot(ctx, groupID)
		if err != nil {
			return nil, nil, "", err
		}
		if snapshot != nil {
			return snapshot.Positions, snapshot, snapshot.BalanceRevision, nil
		}
	}
	ledger, err := loadFinancialLedger(ctx, s.repo, groupID)
	if err != nil {
		return nil, nil, "", err
	}
	positions, err := ledger.Positions()
	if err != nil {
		return nil, nil, "", financialCalculationError(err)
	}
	return positions, nil, ledger.Revision(), nil
}

func (s *financialReportService) memberProfiles(ctx context.Context, userID int64, members []entity.GroupMember) (map[int64]dto.FinancialReportMember, error) {
	ids := make([]int64, 0, len(members))
	users := make([]*entity.User, 0, len(members))
	for _, member := range members {
		if member.User != nil {
			users = append(users, member.User)
			if member.User.AvatarAttachmentID != nil {
				ids = append(ids, *member.User.AvatarAttachmentID)
			}
		}
	}
	cardNumbers, err := resolveVisibleCardNumbers(ctx, userID, users, s.friends)
	if err != nil {
		return nil, err
	}
	var urls map[int64]string
	if len(ids) > 0 {
		var err error
		urls, err = s.urls.ResolveAccessURLs(ctx, userID, ids)
		var appErr *exception.AppError
		if err != nil && (!errors.As(err, &appErr) || appErr.Code != exception.ErrStorageUnavailable.Code) {
			return nil, err
		}
	}
	profiles := make(map[int64]dto.FinancialReportMember, len(members))
	for _, member := range members {
		profile := dto.FinancialReportMember{MemberID: member.ID, UserID: member.UserID, IsFormerMember: !activeSettlementMember(&member)}
		if member.User != nil {
			profile.Name = member.User.Name
			profile.CardNumber = cardNumbers[member.UserID]
			if member.User.AvatarAttachmentID != nil {
				if url := urls[*member.User.AvatarAttachmentID]; url != "" {
					profile.AvatarURL = &url
				}
			}
		}
		profiles[member.ID] = profile
	}
	return profiles, nil
}

func loadFinancialLedger(ctx context.Context, repo domainDB.FinancialBalanceRepository, groupID int64) (*finance.Ledger, error) {
	data, err := repo.LoadBalanceData(ctx, groupID)
	if err != nil {
		return nil, err
	}
	ledger, err := finance.NewLedger(data)
	if err != nil {
		return nil, financialCalculationError(err)
	}
	return ledger, nil
}

func financialCalculationError(err error) error {
	switch {
	case errors.Is(err, finance.ErrAmountOutOfRange):
		return exception.ErrFinancialAmountOutOfRange
	case errors.Is(err, context.DeadlineExceeded):
		return exception.ErrSettlementPlanTimeout
	default:
		return exception.Wrap(exception.ErrInternal, err)
	}
}
