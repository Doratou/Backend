package decorator

import (
	"context"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/enum"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
)

type groupLogging struct {
	adapter.GroupService
	log domainlogger.Logger
}

func NewGroupLoggingDecorator(next adapter.GroupService, log domainlogger.Logger) adapter.GroupService {
	return &groupLogging{GroupService: next, log: domainlogger.OrNop(log).With(domainlogger.String("component", "group.service"))}
}

func (s *groupLogging) ChangeStatus(ctx context.Context, userID int64, role enum.UserRole, groupID int64, req dto.ChangeGroupStatusRequest) (result0 *dto.GroupResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID), domainlogger.Any("group_id", groupID)}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.GroupService.ChangeStatus(ctx, userID, role, groupID, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "group.change_status"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *groupLogging) Create(ctx context.Context, userID int64, req dto.CreateGroupRequest) (result0 *dto.GroupResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID)}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.GroupService.Create(ctx, userID, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "group.create"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *groupLogging) RemoveMember(ctx context.Context, userID int64, role enum.UserRole, groupID, memberID int64) (err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID), domainlogger.Any("group_id", groupID), domainlogger.Any("member_id", memberID)}
	started := time.Now()
	err = s.GroupService.RemoveMember(ctx, userID, role, groupID, memberID)
	if err == nil {
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "group.remove_member"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *groupLogging) LeaveGroup(ctx context.Context, userID, groupID int64) (err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID), domainlogger.Any("group_id", groupID)}
	started := time.Now()
	err = s.GroupService.LeaveGroup(ctx, userID, groupID)
	if err == nil {
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "group.leave_group"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *groupLogging) TransferOwnership(ctx context.Context, userID int64, role enum.UserRole, groupID, newOwnerID int64) (err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID), domainlogger.Any("group_id", groupID), domainlogger.Any("new_owner_id", newOwnerID)}
	started := time.Now()
	err = s.GroupService.TransferOwnership(ctx, userID, role, groupID, newOwnerID)
	if err == nil {
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "group.transfer_ownership"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *groupLogging) Update(ctx context.Context, userID int64, role enum.UserRole, groupID int64, req dto.UpdateGroupRequest) (result0 *dto.GroupResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID), domainlogger.Any("group_id", groupID)}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.GroupService.Update(ctx, userID, role, groupID, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "group.update"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *groupLogging) ChangeCover(ctx context.Context, userID int64, role enum.UserRole, groupID int64, coverAttachmentID int64) (result0 *dto.GroupResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID), domainlogger.Any("group_id", groupID), domainlogger.Any("cover_attachment_id", coverAttachmentID)}
	started := time.Now()
	result0, err = s.GroupService.ChangeCover(ctx, userID, role, groupID, coverAttachmentID)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "group.change_cover"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *groupLogging) Archive(ctx context.Context, userID int64, role enum.UserRole, groupID int64) (err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID), domainlogger.Any("group_id", groupID)}
	started := time.Now()
	err = s.GroupService.Archive(ctx, userID, role, groupID)
	if err == nil {
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "group.archive"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *groupLogging) Delete(ctx context.Context, userID int64, role enum.UserRole, groupID int64) (err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID), domainlogger.Any("group_id", groupID)}
	started := time.Now()
	err = s.GroupService.Delete(ctx, userID, role, groupID)
	if err == nil {
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "group.delete"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *groupLogging) Clone(ctx context.Context, userID int64, role enum.UserRole, groupID int64, req dto.CloneGroupRequest) (result0 *dto.GroupResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID), domainlogger.Any("group_id", groupID)}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.GroupService.Clone(ctx, userID, role, groupID, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "group.clone"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}
