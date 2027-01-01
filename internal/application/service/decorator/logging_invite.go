package decorator

import (
	"context"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/enum"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
)

type inviteLogging struct {
	adapter.InviteService
	log domainlogger.Logger
}

func NewInviteLoggingDecorator(next adapter.InviteService, log domainlogger.Logger) adapter.InviteService {
	return &inviteLogging{InviteService: next, log: domainlogger.OrNop(log).With(domainlogger.String("component", "invite.service"))}
}

func (s *inviteLogging) SendDirect(ctx context.Context, userID int64, role enum.UserRole, req dto.CreateDirectInviteRequest) (result0 []dto.DirectInviteSendResult, err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID)}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.InviteService.SendDirect(ctx, userID, role, req)
	if err == nil {
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "invite.send_direct"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *inviteLogging) RespondToDirect(ctx context.Context, userID, inviteID int64, response string) (result0 *dto.DirectInviteResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID), domainlogger.Any("invite_id", inviteID)}
	started := time.Now()
	result0, err = s.InviteService.RespondToDirect(ctx, userID, inviteID, response)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "invite.respond_to_direct"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *inviteLogging) CreateLink(ctx context.Context, userID int64, role enum.UserRole, groupID int64, req dto.CreateLinkInviteRequest) (result0 *dto.LinkInviteResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID), domainlogger.Any("group_id", groupID)}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.InviteService.CreateLink(ctx, userID, role, groupID, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "invite.create_link"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *inviteLogging) DeactivateLink(ctx context.Context, userID int64, role enum.UserRole, groupID, inviteID int64) (err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID), domainlogger.Any("group_id", groupID), domainlogger.Any("invite_id", inviteID)}
	started := time.Now()
	err = s.InviteService.DeactivateLink(ctx, userID, role, groupID, inviteID)
	if err == nil {
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "invite.deactivate_link"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *inviteLogging) ChangeLinkPassword(ctx context.Context, userID int64, role enum.UserRole, groupID, inviteID int64, password string) (err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID), domainlogger.Any("group_id", groupID), domainlogger.Any("invite_id", inviteID)}
	started := time.Now()
	err = s.InviteService.ChangeLinkPassword(ctx, userID, role, groupID, inviteID, password)
	if err == nil {
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "invite.change_link_password"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *inviteLogging) UpdateLink(ctx context.Context, userID int64, role enum.UserRole, groupID, inviteID int64, req dto.UpdateLinkInviteRequest) (result0 *dto.LinkInviteResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID), domainlogger.Any("group_id", groupID), domainlogger.Any("invite_id", inviteID)}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.InviteService.UpdateLink(ctx, userID, role, groupID, inviteID, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "invite.update_link"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *inviteLogging) JoinByLink(ctx context.Context, userID int64, token, password string) (result0 *dto.GroupResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID)}
	started := time.Now()
	result0, err = s.InviteService.JoinByLink(ctx, userID, token, password)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "invite.join_by_link"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}
