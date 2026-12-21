package dto

import (
	"time"

	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/finance"
	domainDB "github.com/Doratou/Backend/internal/domain/repository/DB"
)

type FinancialReportContext struct {
	GroupID        int64            `json:"group_id"`
	GroupStatus    enum.GroupStatus `json:"group_status"`
	ViewerMemberID int64            `json:"viewer_member_id"`
	Currency       string           `json:"currency"`
}

type FinancialReportMember struct {
	MemberID       int64   `json:"member_id"`
	UserID         int64   `json:"user_id"`
	Name           string  `json:"name"`
	AvatarURL      *string `json:"avatar_url"`
	CardNumber     *string `json:"card_number,omitempty"`
	IsFormerMember bool    `json:"is_former_member"`
}

type ExpenseReportEdge struct {
	finance.Transfer
	ShareID      int64      `json:"share_id"`
	ExpenseID    int64      `json:"expense_id"`
	ExpenseTitle string     `json:"expense_title"`
	OccurredAt   *time.Time `json:"occurred_at"`
}

type ExpenseGraphEdge struct {
	ExpenseReportEdge
	Type enum.FinancialGraphEdgeType `json:"type"`
}

type ConfirmedSettlementEdge struct {
	finance.Transfer
	SettlementID int64                       `json:"settlement_id"`
	Type         enum.FinancialGraphEdgeType `json:"type"`
	PaidAt       time.Time                   `json:"paid_at"`
	ConfirmedAt  time.Time                   `json:"confirmed_at"`
}

type GraphTotals struct {
	Count            int64 `json:"count"`
	TotalAmountToman int64 `json:"total_amount_toman"`
}

type ExpenseGraphSummary struct {
	ExpenseShares        GraphTotals `json:"expense_shares"`
	ConfirmedSettlements GraphTotals `json:"confirmed_settlements"`
}

type ExpenseReportItem struct {
	ExpenseReportEdge
	Counterparty FinancialReportMember `json:"counterparty"`
}

type ExpenseShareReport struct {
	FinancialReportContext
	Items      []ExpenseReportItem `json:"items"`
	Pagination PaginationResponse  `json:"pagination"`
}

type ExpenseGraphReport struct {
	FinancialReportContext
	Nodes           []FinancialReportMember   `json:"nodes"`
	Edges           []ExpenseGraphEdge        `json:"edges"`
	SettlementEdges []ConfirmedSettlementEdge `json:"settlement_edges"`
	Summary         ExpenseGraphSummary       `json:"summary"`
}

type SettlementReportContext struct {
	FinancialReportContext
	BalanceRevision     string `json:"balance_revision"`
	CanRegisterPayments bool   `json:"can_register_payments"`
	IsOptimal           bool   `json:"is_optimal"`
	IsFinal             bool   `json:"is_final"`
}

type SettlementGraphNode struct {
	FinancialReportMember
	NetAmountToman int64 `json:"net_amount_toman"`
}

type SettlementGraphReport struct {
	SettlementReportContext
	Nodes   []SettlementGraphNode `json:"nodes"`
	Edges   []finance.Transfer    `json:"edges"`
	Summary GraphTotals           `json:"summary"`
}

type FinancialOverviewResponse struct {
	FinancialReportContext
	GroupExpensesToman       int64                             `json:"group_expenses_toman"`
	MyExpenseShareToman      int64                             `json:"my_expense_share_toman"`
	MyExpensePaidToman       int64                             `json:"my_expense_paid_toman"`
	MyConfirmedSentToman     int64                             `json:"my_confirmed_sent_toman"`
	MyConfirmedReceivedToman int64                             `json:"my_confirmed_received_toman"`
	MyNetPaidToman           int64                             `json:"my_net_paid_toman"`
	NetAmountToman           int64                             `json:"net_amount_toman"`
	ReceiptCounts            domainDB.PersonalSettlementCounts `json:"receipt_counts"`
	GroupReceiptCounts       *domainDB.SettlementStatusCounts  `json:"group_receipt_counts,omitempty"`
	CanCreateExpenses        bool                              `json:"can_create_expenses"`
	CanRegisterPayments      bool                              `json:"can_register_payments"`
	SettlementDeadlineAt     *time.Time                        `json:"settlement_deadline_at"`
}

type SettlementReportItem struct {
	finance.Transfer
	Counterparty FinancialReportMember `json:"counterparty"`
}

type MySettlementReport struct {
	SettlementReportContext
	Outgoing            []SettlementReportItem `json:"outgoing"`
	Incoming            []SettlementReportItem `json:"incoming"`
	NetAmountToman      int64                  `json:"net_amount_toman"`
	TotalToPayToman     int64                  `json:"total_to_pay_toman"`
	TotalToReceiveToman int64                  `json:"total_to_receive_toman"`
}
