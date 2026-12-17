package service

import (
	"context"
	"errors"

	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	domain_repo "github.com/Doratou/Backend/internal/domain/repository/DB"
)

var orderedNotificationPlatforms = []enum.NotificationPlatform{
	enum.NotificationPlatformWebSocket,
	enum.NotificationPlatformTelegram,
}

func (s *notificationService) requirePrefRepo() error {
	if s.prefRepo == nil {
		return exception.Wrap(exception.ErrInternal, errors.New("notification preference repository is not configured"))
	}
	return nil
}

func validateSupportedPreference(platform enum.NotificationPlatform, ev payload.NotificationEvent) error {
	if !platform.IsValid() || !ev.IsValid() {
		return exception.ErrBadRequest
	}
	if !payload.IsEventSupportedOnPlatform(platform, ev) {
		return exception.ErrNotificationPreferenceUnsupported
	}
	return nil
}

func validateToggleablePreference(platform enum.NotificationPlatform, ev payload.NotificationEvent) error {
	if err := validateSupportedPreference(platform, ev); err != nil {
		return err
	}
	if !payload.IsEventToggleableOnPlatform(platform, ev) {
		return exception.ErrNotificationPreferenceMandatory
	}
	return nil
}

func buildPreferenceItemResponse(
	platform enum.NotificationPlatform,
	spec payload.NotificationEventSpec,
	override *entity.UserNotificationPreference,
) dto.NotificationPreferenceItemResponse {
	item := dto.NotificationPreferenceItemResponse{
		Platform:   platform,
		Event:      spec.Event,
		Enabled:    true,
		Toggleable: spec.Toggleable,
		Mandatory:  spec.Mandatory,
		IsDefault:  true,
	}
	if override != nil && spec.Toggleable {
		id := override.ID
		updatedAt := override.UpdatedAt
		item.ID = &id
		item.Enabled = override.Enabled
		item.IsDefault = false
		item.UpdatedAt = &updatedAt
	}
	return item
}

func (s *notificationService) CreateNotificationPreference(
	ctx context.Context,
	userID int64,
	req dto.CreateNotificationPreferenceRequest,
) (*dto.NotificationPreferenceItemResponse, error) {
	if userID <= 0 || req.Enabled == nil {
		return nil, exception.ErrBadRequest
	}
	if err := s.requirePrefRepo(); err != nil {
		return nil, err
	}
	if err := validateToggleablePreference(req.Platform, req.Event); err != nil {
		return nil, err
	}

	pref := &entity.UserNotificationPreference{
		UserID:   userID,
		Platform: req.Platform,
		Event:    req.Event,
		Enabled:  *req.Enabled,
	}
	if err := s.prefRepo.Create(ctx, pref); err != nil {
		return nil, err
	}

	policy := payload.GetNotificationEventPolicy(req.Platform, req.Event)
	resp := buildPreferenceItemResponse(req.Platform, payload.NotificationEventSpec{
		Event:      req.Event,
		Toggleable: policy.Toggleable,
		Mandatory:  !policy.Toggleable,
	}, pref)
	return &resp, nil
}

func (s *notificationService) GetNotificationPreferences(
	ctx context.Context,
	userID int64,
	platform *enum.NotificationPlatform,
) (*dto.NotificationPreferencesResponse, error) {
	if userID <= 0 {
		return nil, exception.ErrBadRequest
	}
	if platform != nil && !platform.IsValid() {
		return nil, exception.ErrBadRequest
	}
	if err := s.requirePrefRepo(); err != nil {
		return nil, err
	}

	stored, err := s.prefRepo.ListByUser(ctx, userID, platform)
	if err != nil {
		return nil, err
	}

	overrideMap := make(map[enum.NotificationPlatform]map[payload.NotificationEvent]*entity.UserNotificationPreference)
	for _, pref := range stored {
		if pref == nil {
			continue
		}
		if overrideMap[pref.Platform] == nil {
			overrideMap[pref.Platform] = make(map[payload.NotificationEvent]*entity.UserNotificationPreference)
		}
		overrideMap[pref.Platform][pref.Event] = pref
	}

	targetPlatforms := orderedNotificationPlatforms
	if platform != nil {
		targetPlatforms = []enum.NotificationPlatform{*platform}
	}

	resp := &dto.NotificationPreferencesResponse{
		Platforms: make([]dto.PlatformNotificationPreferencesResponse, 0, len(targetPlatforms)),
	}
	for _, p := range targetPlatforms {
		specs := payload.SupportedEventsForPlatform(p)
		items := make([]dto.NotificationPreferenceItemResponse, 0, len(specs))
		for _, spec := range specs {
			var override *entity.UserNotificationPreference
			if byEvent := overrideMap[p]; byEvent != nil {
				override = byEvent[spec.Event]
			}
			items = append(items, buildPreferenceItemResponse(p, spec, override))
		}
		resp.Platforms = append(resp.Platforms, dto.PlatformNotificationPreferencesResponse{
			Platform: p,
			Events:   items,
		})
	}
	return resp, nil
}

func (s *notificationService) GetNotificationPreference(
	ctx context.Context,
	userID int64,
	platform enum.NotificationPlatform,
	ev payload.NotificationEvent,
) (*dto.NotificationPreferenceItemResponse, error) {
	if userID <= 0 {
		return nil, exception.ErrBadRequest
	}
	if err := s.requirePrefRepo(); err != nil {
		return nil, err
	}
	if err := validateSupportedPreference(platform, ev); err != nil {
		return nil, err
	}

	policy := payload.GetNotificationEventPolicy(platform, ev)
	spec := payload.NotificationEventSpec{
		Event:      ev,
		Toggleable: policy.Toggleable,
		Mandatory:  !policy.Toggleable,
	}

	var override *entity.UserNotificationPreference
	if policy.Toggleable {
		pref, err := s.prefRepo.FindByUserPlatformEvent(ctx, userID, platform, ev)
		if err != nil && !errors.Is(err, exception.ErrNotificationPreferenceNotFound) {
			return nil, err
		}
		if err == nil {
			override = pref
		}
	}

	resp := buildPreferenceItemResponse(platform, spec, override)
	return &resp, nil
}

func (s *notificationService) UpdateNotificationPreference(
	ctx context.Context,
	userID int64,
	platform enum.NotificationPlatform,
	ev payload.NotificationEvent,
	req dto.UpdateNotificationPreferenceRequest,
) (*dto.NotificationPreferenceItemResponse, error) {
	if userID <= 0 || req.Enabled == nil {
		return nil, exception.ErrBadRequest
	}
	if err := s.requirePrefRepo(); err != nil {
		return nil, err
	}
	if err := validateToggleablePreference(platform, ev); err != nil {
		return nil, err
	}

	rows, err := s.prefRepo.UpsertBatch(ctx, userID, []domain_repo.NotificationPreferenceUpsert{
		{Platform: platform, Event: ev, Enabled: *req.Enabled},
	})
	if err != nil {
		return nil, err
	}

	var saved *entity.UserNotificationPreference
	if len(rows) > 0 {
		saved = rows[0]
	} else {
		saved = &entity.UserNotificationPreference{
			UserID:   userID,
			Platform: platform,
			Event:    ev,
			Enabled:  *req.Enabled,
		}
	}

	policy := payload.GetNotificationEventPolicy(platform, ev)
	resp := buildPreferenceItemResponse(platform, payload.NotificationEventSpec{
		Event:      ev,
		Toggleable: policy.Toggleable,
		Mandatory:  !policy.Toggleable,
	}, saved)
	return &resp, nil
}

func (s *notificationService) UpdateNotificationPreferencesBatch(
	ctx context.Context,
	userID int64,
	req dto.UpdateNotificationPreferencesBatchRequest,
) (*dto.NotificationPreferencesResponse, error) {
	if userID <= 0 || len(req.Items) == 0 {
		return nil, exception.ErrBadRequest
	}
	if err := s.requirePrefRepo(); err != nil {
		return nil, err
	}

	upserts := make([]domain_repo.NotificationPreferenceUpsert, 0, len(req.Items))
	for _, item := range req.Items {
		if item.Enabled == nil {
			return nil, exception.ErrBadRequest
		}
		if err := validateToggleablePreference(item.Platform, item.Event); err != nil {
			return nil, err
		}
		upserts = append(upserts, domain_repo.NotificationPreferenceUpsert{
			Platform: item.Platform,
			Event:    item.Event,
			Enabled:  *item.Enabled,
		})
	}

	if _, err := s.prefRepo.UpsertBatch(ctx, userID, upserts); err != nil {
		return nil, err
	}
	return s.GetNotificationPreferences(ctx, userID, nil)
}

func (s *notificationService) DeleteNotificationPreference(
	ctx context.Context,
	userID int64,
	platform enum.NotificationPlatform,
	ev payload.NotificationEvent,
) error {
	if userID <= 0 {
		return exception.ErrBadRequest
	}
	if err := s.requirePrefRepo(); err != nil {
		return err
	}
	if err := validateToggleablePreference(platform, ev); err != nil {
		return err
	}
	return s.prefRepo.DeleteByUserPlatformEvent(ctx, userID, platform, ev)
}

func (s *notificationService) ResetNotificationPreferences(
	ctx context.Context,
	userID int64,
	platform *enum.NotificationPlatform,
) error {
	if userID <= 0 {
		return exception.ErrBadRequest
	}
	if platform != nil && !platform.IsValid() {
		return exception.ErrBadRequest
	}
	if err := s.requirePrefRepo(); err != nil {
		return err
	}
	return s.prefRepo.DeleteByUser(ctx, userID, platform)
}
