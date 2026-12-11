package exception

import "net/http"

var (
	ErrGroupMemberCapacity         = &AppError{Code: "GROUP_MEMBER_CAPACITY", Message: "the group has reached its active member limit", HTTPStatus: http.StatusConflict}
	ErrFreeGroupMembershipCapacity = &AppError{Code: "FREE_GROUP_MEMBERSHIP_CAPACITY", Message: "you can belong to at most 10 active free groups", HTTPStatus: http.StatusConflict}
	ErrGroupStorageCapacity        = &AppError{Code: "GROUP_STORAGE_CAPACITY", Message: "the group has insufficient storage for this file", HTTPStatus: http.StatusConflict}
	ErrPremiumInvalidSelection     = &AppError{Code: "PREMIUM_INVALID_SELECTION", Message: "select valid plan resources that cover the current members and storage", HTTPStatus: http.StatusBadRequest}
	ErrPremiumQuoteNotFound        = &AppError{Code: "PREMIUM_QUOTE_NOT_FOUND", Message: "premium quote not found", HTTPStatus: http.StatusNotFound}
	ErrPremiumQuoteStale           = &AppError{Code: "PREMIUM_QUOTE_STALE", Message: "request a new quote for the current group plan", HTTPStatus: http.StatusConflict}
	ErrWalletInsufficientBalance   = &AppError{Code: "WALLET_INSUFFICIENT_BALANCE", Message: "your wallet does not have enough tokens", HTTPStatus: http.StatusConflict}
	ErrGroupHamyarQuota            = &AppError{Code: "GROUP_HAMYAR_QUOTA", Message: "the group needs an active premium plan and another Hamyar use", HTTPStatus: http.StatusConflict}
	ErrPremiumExpenseManaged       = &AppError{Code: "PREMIUM_EXPENSE_MANAGED", Message: "premium expenses are managed from group premium payments", HTTPStatus: http.StatusConflict}
)
