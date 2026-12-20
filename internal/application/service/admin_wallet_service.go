package service

import (
	"context"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
)

func (s *walletService) AdminSummary(ctx context.Context, userID int64) (*dto.AdminWalletSummaryResponse, error) {
	response := &dto.AdminWalletSummaryResponse{
		WalletSummaryResponse: dto.WalletSummaryResponse{Currency: walletCurrency},
		UserID:                userID,
	}
	err := s.read.WithTransaction(ctx, func(tx context.Context) error {
		account, err := s.users.FindByID(tx, userID)
		if err != nil {
			return err
		}
		response.Name = account.Name
		response.AvatarAttachmentID = account.AvatarAttachmentID
		return s.populateWalletSummary(tx, account, &response.WalletSummaryResponse)
	})
	if err != nil {
		return nil, err
	}
	return response, nil
}

func (s *walletService) AdminListTransactions(ctx context.Context, userID int64, kind enum.WalletTransactionType, page, limit, offset int) (*dto.PaginatedResponse[dto.AdminWalletTransactionResponse], error) {
	if kind != "" && !kind.IsValid() {
		return nil, exception.ErrBadRequest
	}
	result := &dto.PaginatedResponse[dto.AdminWalletTransactionResponse]{
		Pagination: dto.PaginationResponse{Page: page, Limit: limit},
	}
	err := s.read.WithTransaction(ctx, func(tx context.Context) error {
		exists, err := s.users.ExistsByID(tx, userID)
		if err != nil {
			return err
		}
		if !exists {
			return exception.ErrUserNotFound
		}
		transactions, total, err := s.repo.ListTransactions(tx, userID, kind, limit, offset)
		if err != nil {
			return err
		}
		ids := make([]int64, 0)
		for _, transaction := range transactions {
			if transaction.AdjustedByUserID != nil {
				ids = append(ids, *transaction.AdjustedByUserID)
			}
		}
		names := make(map[int64]string, len(ids))
		if len(ids) > 0 {
			admins, err := s.users.FindByIDs(tx, ids)
			if err != nil {
				return err
			}
			for _, admin := range admins {
				names[admin.ID] = admin.Name
			}
		}
		result.Pagination.Total = total
		result.Items = make([]dto.AdminWalletTransactionResponse, 0, len(transactions))
		for _, transaction := range transactions {
			item := adminWalletTransactionResponse(transaction)
			if transaction.AdjustedByUserID != nil {
				if name, ok := names[*transaction.AdjustedByUserID]; ok {
					item.AdjustedByName = &name
				}
			}
			result.Items = append(result.Items, item)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *walletService) AdminAdjust(ctx context.Context, adminID, targetID int64, key string, req dto.AdminWalletAdjustmentRequest) (*dto.AdminWalletTransactionResponse, bool, error) {
	if adminID <= 0 || targetID <= 0 || len(key) == 0 || len(key) > 128 || strings.ContainsFunc(key, func(c rune) bool { return c < '!' || c > '~' }) {
		return nil, false, exception.ErrBadRequest
	}
	if req.TokenAmount <= 0 || !req.Reason.IsValid() ||
		req.Direction != enum.WalletAdjustmentIncrease && req.Direction != enum.WalletAdjustmentDecrease {
		return nil, false, exception.ErrWalletInvalidAdjustment
	}
	if req.Note != nil {
		note := strings.TrimSpace(*req.Note)
		if !utf8.ValidString(note) || utf8.RuneCountInString(note) > 1000 || strings.ContainsRune(note, '\x00') {
			return nil, false, exception.ErrWalletInvalidAdjustment
		}
		req.Note = nil
		if note != "" {
			req.Note = &note
		}
	}

	var transaction *entity.WalletTransaction
	created := false
	err := s.write.WithTransaction(ctx, func(tx context.Context) error {
		account, err := s.repo.LockAccount(tx, targetID)
		if err != nil {
			return err
		}
		transaction, err = s.repo.FindByIdempotencyKey(tx, targetID, key)
		if err != nil {
			return err
		}
		if transaction != nil {
			if !matchesWalletAdjustment(transaction, adminID, req) {
				return exception.ErrWalletAdjustmentConflict
			}
			return nil
		}

		transaction = &entity.WalletTransaction{
			UserID: targetID, Type: enum.WalletTransactionAdjustment, Status: enum.WalletTransactionSucceeded,
			Description: "Administrative balance adjustment", TokenAmount: req.TokenAmount, IdempotencyKey: &key,
			AdjustedByUserID: &adminID, AdjustmentDirection: &req.Direction, AdjustmentReason: &req.Reason,
			AdjustmentNote: req.Note, CreatedAt: time.Now().UTC().Truncate(time.Microsecond),
		}
		delta := transaction.TokenDelta()
		if delta < 0 && account.Wallet < -delta {
			return exception.ErrWalletInsufficientBalance
		}
		if delta > 0 && account.Wallet > math.MaxInt64-delta {
			return exception.ErrWalletBalanceOverflow
		}
		transaction.BalanceAfter = account.Wallet + delta
		if err := s.users.UpdateWallet(tx, targetID, delta); err != nil {
			return err
		}
		if err := s.repo.CreateTransaction(tx, transaction); err != nil {
			return err
		}
		created = true
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	response := adminWalletTransactionResponse(*transaction)
	return &response, created, nil
}

func matchesWalletAdjustment(transaction *entity.WalletTransaction, adminID int64, req dto.AdminWalletAdjustmentRequest) bool {
	if transaction.Type != enum.WalletTransactionAdjustment || transaction.TokenAmount != req.TokenAmount ||
		transaction.AdjustedByUserID == nil || *transaction.AdjustedByUserID != adminID ||
		transaction.AdjustmentDirection == nil || *transaction.AdjustmentDirection != req.Direction ||
		transaction.AdjustmentReason == nil || *transaction.AdjustmentReason != req.Reason {
		return false
	}
	if transaction.AdjustmentNote == nil || req.Note == nil {
		return transaction.AdjustmentNote == nil && req.Note == nil
	}
	return *transaction.AdjustmentNote == *req.Note
}

func adminWalletTransactionResponse(transaction entity.WalletTransaction) dto.AdminWalletTransactionResponse {
	return dto.AdminWalletTransactionResponse{
		WalletTransactionResponse: walletTransactionResponse(transaction),
		AdjustedByUserID:          transaction.AdjustedByUserID, AdjustmentDirection: transaction.AdjustmentDirection,
		AdjustmentReason: transaction.AdjustmentReason, AdjustmentNote: transaction.AdjustmentNote,
	}
}
