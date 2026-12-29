package decorator

import (
	"context"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
)

type notificationLogging struct {
	adapter.NotificationService
	log domainlogger.Logger
}

func NewNotificationLoggingDecorator(next adapter.NotificationService, log domainlogger.Logger) adapter.NotificationService {
	return &notificationLogging{NotificationService: next, log: domainlogger.OrNop(log).With(domainlogger.String("component", "notification.service"))}
}

func (s *notificationLogging) MarkAsRead(ctx context.Context, userID int64, req dto.MarkAsReadRequest) (result0 *dto.MarkAsReadResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID)}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.NotificationService.MarkAsRead(ctx, userID, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "notification.mark_as_read"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *notificationLogging) MarkSingleAsRead(ctx context.Context, userID, id int64) (result0 *dto.MarkAsReadResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID), domainlogger.Any("id", id)}
	started := time.Now()
	result0, err = s.NotificationService.MarkSingleAsRead(ctx, userID, id)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "notification.mark_single_as_read"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *notificationLogging) DeleteNotification(ctx context.Context, userID, id int64) (err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID), domainlogger.Any("id", id)}
	started := time.Now()
	err = s.NotificationService.DeleteNotification(ctx, userID, id)
	if err == nil {
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "notification.delete_notification"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *notificationLogging) ClearNotifications(ctx context.Context, userID int64, onlyRead bool) (err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID), domainlogger.Bool("only_read", onlyRead)}
	started := time.Now()
	err = s.NotificationService.ClearNotifications(ctx, userID, onlyRead)
	if err == nil {
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "notification.clear_notifications"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *notificationLogging) CreateGroupAnnouncement(ctx context.Context, ownerUserID, groupID int64, req dto.GroupAnnouncementRequest) (result0 *dto.GroupAnnouncementResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("owner_user_id", ownerUserID), domainlogger.Any("group_id", groupID)}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.NotificationService.CreateGroupAnnouncement(ctx, ownerUserID, groupID, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "notification.create_group_announcement"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *notificationLogging) DispatchToUser(ctx context.Context, recipientID int64, actorID *int64, groupID *int64, event payload.NotificationEvent, data any, opts ...adapter.DispatchOption) (err error) {
	fields := []domainlogger.Field{domainlogger.Any("recipient_id", recipientID), domainlogger.Any("actor_id", actorID), domainlogger.Any("group_id", groupID)}
	started := time.Now()
	err = s.NotificationService.DispatchToUser(ctx, recipientID, actorID, groupID, event, data, opts...)
	if err == nil {
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "notification.dispatch_to_user"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *notificationLogging) DispatchToUsers(ctx context.Context, recipientIDs []int64, actorID *int64, groupID *int64, event payload.NotificationEvent, data any, opts ...adapter.DispatchOption) (err error) {
	fields := []domainlogger.Field{domainlogger.Any("recipient_i_ds", recipientIDs), domainlogger.Any("actor_id", actorID), domainlogger.Any("group_id", groupID)}
	started := time.Now()
	err = s.NotificationService.DispatchToUsers(ctx, recipientIDs, actorID, groupID, event, data, opts...)
	if err == nil {
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "notification.dispatch_to_users"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *notificationLogging) DispatchToGroup(ctx context.Context, groupID int64, actorID *int64, recipientUserIDs []int64, event payload.NotificationEvent, data any, opts ...adapter.DispatchOption) (err error) {
	fields := []domainlogger.Field{domainlogger.Any("group_id", groupID), domainlogger.Any("actor_id", actorID), domainlogger.Any("recipient_user_i_ds", recipientUserIDs)}
	started := time.Now()
	err = s.NotificationService.DispatchToGroup(ctx, groupID, actorID, recipientUserIDs, event, data, opts...)
	if err == nil {
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "notification.dispatch_to_group"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *notificationLogging) Broadcast(ctx context.Context, actorID *int64, event payload.NotificationEvent, data any, opts ...adapter.DispatchOption) (err error) {
	fields := []domainlogger.Field{domainlogger.Any("actor_id", actorID)}
	started := time.Now()
	err = s.NotificationService.Broadcast(ctx, actorID, event, data, opts...)
	if err == nil {
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "notification.broadcast"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}
