package service

import (
	"context"
	"errors"

	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
)

func sameReceiptBinding(a, b *int64) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

func (s *attachmentService) validateSettlementReceiptAccess(ctx context.Context, attachment *entity.Attachment, userID int64, write bool) error {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return err
	}
	if user.Status != enum.UserStatusActive {
		return exception.ErrUserInactive
	}
	if attachment.SettlementID == nil {
		if attachment.UploadedByUserID == nil || *attachment.UploadedByUserID != userID {
			return exception.ErrAttachmentForbidden
		}
		return nil
	}
	groupID, err := s.settlementRepo.FindGroupID(ctx, *attachment.SettlementID)
	if err != nil {
		return err
	}
	if attachment.GroupID == nil || *attachment.GroupID != groupID {
		return exception.ErrAttachmentForbidden
	}
	if _, err = s.settlementRepo.FindGroupByID(ctx, groupID, false); err != nil {
		return err
	}
	member, err := s.settlementRepo.FindMemberByUserID(ctx, groupID, userID)
	if errors.Is(err, exception.ErrSettlementForbidden) {
		return exception.ErrAttachmentForbidden
	}
	if err != nil {
		return err
	}
	payment, err := s.settlementRepo.FindByID(ctx, groupID, *attachment.SettlementID, false)
	if err != nil {
		return err
	}
	if !settlementVisible(payment, member.ID) {
		return exception.ErrAttachmentForbidden
	}
	if write {
		return exception.ErrSettlementReceiptLocked
	}
	return nil
}
