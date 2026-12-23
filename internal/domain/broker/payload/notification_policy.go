package payload

import "github.com/Doratou/Backend/internal/domain/enum"

// NotificationEventPolicy describes support and mutability of an event on a specific platform.
type NotificationEventPolicy struct {
	Supported  bool
	Toggleable bool
}

// NotificationEventSpec represents an ordered event entry supported on a platform.
type NotificationEventSpec struct {
	Event      NotificationEvent `json:"event"`
	Toggleable bool              `json:"toggleable"`
	Mandatory  bool              `json:"mandatory"`
}

var websocketEventOrder = []NotificationEvent{
	NotificationEventFriendRequestReceived,
	NotificationEventFriendRequestResponded,
	NotificationEventPollCreated,
	NotificationEventPollClosed,
	NotificationEventDrawCreated,
	NotificationEventDrawResult,
	NotificationEventChecklistUpdated,
	NotificationEventAdminReportAnswered,
	NotificationEventGroupMemberJoined,
	NotificationEventGroupMemberLeft,
	NotificationEventGroupInviteReceived,
	NotificationEventGroupPremiumExpiring,
	NotificationEventHamyarTripSuggestionReady,
	NotificationEventSettlementPaid,
	NotificationEventSettlementDebtReminder,
	NotificationEventSettlementReviewReminder,
	NotificationEventSettlementDongReminder,
	NotificationEventGroupAnnouncement,
	NotificationEventTokenPriceUpdated,
	NotificationEventUserAppReviewReminder,
}

var telegramEventOrder = []NotificationEvent{
	NotificationEventFriendRequestReceived,
	NotificationEventFriendRequestResponded,
	NotificationEventPollCreated,
	NotificationEventAdminReportAnswered,
	NotificationEventGroupInviteReceived,
	NotificationEventGroupPremiumExpiring,
	NotificationEventSettlementPaid,
	NotificationEventSettlementDebtReminder,
	NotificationEventSettlementReviewReminder,
	NotificationEventSettlementDongReminder,
	NotificationEventGroupAnnouncement,
	NotificationEventUserAppReviewReminder,
}

var platformEventPolicies = map[enum.NotificationPlatform]map[NotificationEvent]NotificationEventPolicy{
	enum.NotificationPlatformWebSocket: {
		NotificationEventFriendRequestReceived:     {Supported: true, Toggleable: true},
		NotificationEventFriendRequestResponded:    {Supported: true, Toggleable: true},
		NotificationEventPollCreated:               {Supported: true, Toggleable: true},
		NotificationEventPollClosed:                {Supported: true, Toggleable: true},
		NotificationEventDrawCreated:               {Supported: true, Toggleable: true},
		NotificationEventDrawResult:                {Supported: true, Toggleable: true},
		NotificationEventChecklistUpdated:          {Supported: true, Toggleable: true},
		NotificationEventAdminReportAnswered:       {Supported: true, Toggleable: true},
		NotificationEventGroupMemberJoined:         {Supported: true, Toggleable: true},
		NotificationEventGroupMemberLeft:           {Supported: true, Toggleable: true},
		NotificationEventGroupInviteReceived:       {Supported: true, Toggleable: true},
		NotificationEventGroupPremiumExpiring:      {Supported: true, Toggleable: true},
		NotificationEventHamyarTripSuggestionReady: {Supported: true, Toggleable: true},
		NotificationEventSettlementDongReminder:    {Supported: true, Toggleable: true},
		NotificationEventSettlementPaid:            {Supported: true, Toggleable: false},
		NotificationEventSettlementDebtReminder:    {Supported: true, Toggleable: false},
		NotificationEventSettlementReviewReminder:  {Supported: true, Toggleable: false},
		NotificationEventGroupAnnouncement:         {Supported: true, Toggleable: false},
		NotificationEventTokenPriceUpdated:         {Supported: true, Toggleable: false},
		NotificationEventUserAppReviewReminder:     {Supported: true, Toggleable: false},
	},
	enum.NotificationPlatformTelegram: {
		NotificationEventFriendRequestReceived:    {Supported: true, Toggleable: true},
		NotificationEventFriendRequestResponded:   {Supported: true, Toggleable: true},
		NotificationEventPollCreated:              {Supported: true, Toggleable: true},
		NotificationEventAdminReportAnswered:      {Supported: true, Toggleable: true},
		NotificationEventGroupInviteReceived:      {Supported: true, Toggleable: true},
		NotificationEventGroupPremiumExpiring:     {Supported: true, Toggleable: true},
		NotificationEventSettlementDongReminder:   {Supported: true, Toggleable: true},
		NotificationEventSettlementPaid:           {Supported: true, Toggleable: false},
		NotificationEventSettlementDebtReminder:   {Supported: true, Toggleable: false},
		NotificationEventSettlementReviewReminder: {Supported: true, Toggleable: false},
		NotificationEventGroupAnnouncement:        {Supported: true, Toggleable: false},
		NotificationEventUserAppReviewReminder:    {Supported: true, Toggleable: false},
	},
}

// GetNotificationEventPolicy returns whether event is supported and user-toggleable on platform.
func GetNotificationEventPolicy(platform enum.NotificationPlatform, event NotificationEvent) NotificationEventPolicy {
	events, ok := platformEventPolicies[platform]
	if !ok {
		return NotificationEventPolicy{}
	}
	policy, ok := events[event]
	if !ok {
		return NotificationEventPolicy{}
	}
	return policy
}

// IsEventSupportedOnPlatform reports whether event is emitted on platform.
func IsEventSupportedOnPlatform(platform enum.NotificationPlatform, event NotificationEvent) bool {
	return GetNotificationEventPolicy(platform, event).Supported
}

// IsEventToggleableOnPlatform reports whether users can enable/disable event on platform.
func IsEventToggleableOnPlatform(platform enum.NotificationPlatform, event NotificationEvent) bool {
	policy := GetNotificationEventPolicy(platform, event)
	return policy.Supported && policy.Toggleable
}

// SupportedEventsForPlatform returns the deterministic list of supported events and their mutability for platform.
func SupportedEventsForPlatform(platform enum.NotificationPlatform) []NotificationEventSpec {
	var order []NotificationEvent
	switch platform {
	case enum.NotificationPlatformWebSocket:
		order = websocketEventOrder
	case enum.NotificationPlatformTelegram:
		order = telegramEventOrder
	default:
		return nil
	}

	policies := platformEventPolicies[platform]
	out := make([]NotificationEventSpec, 0, len(order))
	for _, ev := range order {
		p := policies[ev]
		out = append(out, NotificationEventSpec{
			Event:      ev,
			Toggleable: p.Toggleable,
			Mandatory:  !p.Toggleable,
		})
	}
	return out
}
