package payload

import "time"

// ============================================================================
// 1. Friend Request Payloads
// ============================================================================

// FriendRequestReceivedData is the data contract for NotificationEventFriendRequestReceived.
// Dispatched to target user when a new friend request arrives.
type FriendRequestReceivedData struct {
	RequestID      int64     `json:"request_id"`
	SenderID       string    `json:"sender_id"`
	SenderName     string    `json:"sender_name"`
	SenderAvatarID int64     `json:"sender_avatar_id,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
}

// FriendRequestRespondedData is the data contract for NotificationEventFriendRequestResponded.
// Dispatched to initial sender when the target responds.
type FriendRequestRespondedData struct {
	RequestID         int64     `json:"request_id"`
	ResponderID       string    `json:"responder_id"`
	ResponderAvatarID int64     `json:"responder_avatar_id"`
	ResponderName     string    `json:"responder_name"`
	Status            string    `json:"status"` // "accepted" or "rejected"
	RespondedAt       time.Time `json:"responded_at"`
}

// ============================================================================
// 2. Settlement Payloads
// ============================================================================

// SettlementPaidData is the data contract for NotificationEventSettlementPaid.
// Dispatched to creditor when a debtor settles their balance.
type SettlementPaidData struct {
	SettlementID int64     `json:"settlement_id"`
	GroupID      int64     `json:"group_id"`
	GroupName    string    `json:"group_name"`
	DebtorID     string    `json:"debtor_id"`
	DebtorName   string    `json:"debtor_name"`
	CreditorID   string    `json:"creditor_id"`
	CreditorName string    `json:"creditor_name"`
	AmountToman  int64     `json:"amount_toman"`
	SettledAt    time.Time `json:"settled_at"`
}

// SettlementReminderData is the data contract for NotificationEventSettlementDebtReminder
// and NotificationEventSettlementReviewReminder.
type SettlementReminderData struct {
	GroupID     int64      `json:"group_id"`
	GroupName   string     `json:"group_name"`
	AmountToman int64      `json:"amount_toman"`
	DeadlineAt  *time.Time `json:"deadline_at"`
}

// SettlementDongReminderData is the data contract for NotificationEventSettlementDongReminder.
// Dispatched to a debtor with the specific creditor ("فلانی") and remaining transfer amount.
type SettlementDongReminderData struct {
	GroupID       int64      `json:"group_id"`
	GroupName     string     `json:"group_name"`
	DebtorID      string     `json:"debtor_id"`
	CreditorID    string     `json:"creditor_id"`
	CreditorName  string     `json:"creditor_name"`
	AmountToman   int64      `json:"amount_toman"`
	ReminderCount int        `json:"reminder_count"`
	DeadlineAt    *time.Time `json:"deadline_at,omitempty"`
}

// ============================================================================
// 3. Poll Payloads
// ============================================================================

// PollCreatedData is the data contract for NotificationEventPollCreated.
// Dispatched to all group members when a new poll is opened.
type PollCreatedData struct {
	PollID      int64      `json:"poll_id"`
	GroupID     int64      `json:"group_id"`
	GroupName   string     `json:"group_name"`
	CreatorID   string     `json:"creator_id"`
	CreatorName string     `json:"creator_name"`
	Question    string     `json:"question"`
	Options     []string   `json:"options"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
}

// PollOptionResult represents vote aggregation for an individual poll option.
type PollOptionResult struct {
	OptionID   int64   `json:"option_id"`
	Text       string  `json:"text"`
	VoteCount  int     `json:"vote_count"`
	Percentage float64 `json:"percentage"`
}

// PollClosedData is the data contract for NotificationEventPollClosed.
// Dispatched to all group members when a poll concludes with final tally.
type PollClosedData struct {
	PollID         int64              `json:"poll_id"`
	GroupID        int64              `json:"group_id"`
	GroupName      string             `json:"group_name"`
	Question       string             `json:"question"`
	TotalVotes     int                `json:"total_votes"`
	Results        []PollOptionResult `json:"results"`
	WinningOptions []PollOptionResult `json:"winning_option"`
	ClosedAt       time.Time          `json:"closed_at"`
}

// ============================================================================
// 4. Draw / Lottery Payloads
// ============================================================================

// DrawCreatedData is the data contract for NotificationEventDrawCreated.
// Dispatched to all group members when a new lottery/draw is established.
type DrawCreatedData struct {
	DrawID      int64     `json:"draw_id"`
	GroupID     int64     `json:"group_id"`
	GroupName   string    `json:"group_name"`
	CreatorID   string    `json:"creator_id"`
	CreatorName string    `json:"creator_name"`
	Title       string    `json:"title"`
	Candidates  []string  `json:"candidates"`
	CreatedAt   time.Time `json:"created_at"`
}

// DrawResultData is the data contract for NotificationEventDrawResult.
// Dispatched to all group members when winner(s) are selected.
type DrawResultData struct {
	DrawID     int64     `json:"draw_id"`
	GroupID    int64     `json:"group_id"`
	GroupName  string    `json:"group_name"`
	Title      string    `json:"title"`
	WinnerID   string    `json:"winner_id"`
	WinnerName string    `json:"winner_name"`
	DrawnAt    time.Time `json:"drawn_at"`
}

// ============================================================================
// 5. Checklist Payloads
// ============================================================================

// ChecklistUpdatedData is the data contract for NotificationEventChecklistUpdated.
// Dispatched to group members when a checklist item is added, toggled, or modified.
type ChecklistUpdatedData struct {
	GroupID       int64     `json:"group_id"`
	GroupName     string    `json:"group_name"`
	UpdatedByID   string    `json:"updated_by_id"`
	UpdatedByName string    `json:"updated_by_name"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// ============================================================================
// 6. Admin Report Payloads
// ============================================================================

// AdminReportAnsweredData is the data contract for NotificationEventAdminReportAnswered.
// Dispatched to reporting user when support/admin answers their report.
type AdminReportAnsweredData struct {
	ReportID   int64     `json:"report_id"`
	UserID     string    `json:"user_id"`
	Subject    string    `json:"subject"`
	Answer     string    `json:"answer"`
	AdminName  string    `json:"admin_name,omitempty"`
	AnsweredAt time.Time `json:"answered_at"`
}

// ============================================================================
// 7. Group Membership Payloads
// ============================================================================

// GroupMemberJoinedData is the data contract for NotificationEventGroupMemberJoined.
// Dispatched to group members when a new member joins.
type GroupMemberJoinedData struct {
	GroupID   int64     `json:"group_id"`
	GroupName string    `json:"group_name"`
	UserID    string    `json:"user_id"`
	UserName  string    `json:"user_name"`
	JoinedAt  time.Time `json:"joined_at"`
}

// GroupMemberLeftData is the data contract for NotificationEventGroupMemberLeft.
// Dispatched to group members when an existing member leaves or is removed.
type GroupMemberLeftData struct {
	GroupID   int64     `json:"group_id"`
	GroupName string    `json:"group_name"`
	UserID    string    `json:"user_id"`
	UserName  string    `json:"user_name"`
	Reason    string    `json:"reason,omitempty"` // "left" or "kicked"
	LeftAt    time.Time `json:"left_at"`
}

// GroupInviteReceivedData is the data contract for NotificationEventGroupInviteReceived.
// Dispatched to an invited user when they receive a direct group invitation.
type GroupInviteReceivedData struct {
	InviteID       int64     `json:"invite_id"`
	GroupID        int64     `json:"group_id"`
	GroupName      string    `json:"group_name"`
	SenderID       string    `json:"sender_id"`
	SenderName     string    `json:"sender_name"`
	SenderAvatarID int64     `json:"sender_avatar_id,omitempty"`
	InvitedAt      time.Time `json:"invited_at"`
}

// ============================================================================
// 8. Token Price Payloads
// ============================================================================

// TokenPriceUpdatedData is the data contract for NotificationEventTokenPriceUpdated.
// Broadcasted to all connected sessions when market pricing fluctuates.
type TokenPriceUpdatedData struct {
	NewPriceToman int64     `json:"new_price_toman"`
	OldPriceToman int64     `json:"old_price_toman"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// ============================================================================
// 9. Manual / Custom Announcement Payloads
// ============================================================================

// GroupAnnouncementData is the data contract for NotificationEventGroupAnnouncement.
// Dispatched to all group members when group owner broadcasts an arbitrary announcement.
type GroupAnnouncementData struct {
	GroupID    int64     `json:"group_id"`
	GroupName  string    `json:"group_name"`
	SenderID   string    `json:"sender_id"`
	SenderName string    `json:"sender_name"`
	Title      string    `json:"title"`
	Message    string    `json:"message"`
	SentAt     time.Time `json:"sent_at"`
}

// ============================================================================
// 10. Hamyar AI Payloads
// ============================================================================

// HamyarTripSuggestionReadyData is the data contract for NotificationEventHamyarTripSuggestionReady.
// Dispatched to the group owner who requested the trip suggestion once background processing completes or fails.
type HamyarTripSuggestionReadyData struct {
	SuggestionID int64     `json:"suggestion_id"`
	GroupID      int64     `json:"group_id"`
	CityName     string    `json:"city_name"`
	Status       string    `json:"status"`
	ErrorMessage *string   `json:"error_message,omitempty"`
	CompletedAt  time.Time `json:"completed_at"`
}

// ============================================================================
// 11. Group Plan & Lifecycle Payloads
// ============================================================================

// GroupPremiumExpiringData is the data contract for NotificationEventGroupPremiumExpiring.
// Dispatched to active group members when a group's premium duration reaches its final 20%.
type GroupPremiumExpiringData struct {
	GroupID          int64     `json:"group_id"`
	GroupName        string    `json:"group_name"`
	OwnerID          string    `json:"owner_id"`
	PremiumStartedAt time.Time `json:"premium_started_at"`
	PremiumUntil     time.Time `json:"premium_until"`
	RemainingHours   int64     `json:"remaining_hours"`
	RemainingDays    int64     `json:"remaining_days"`
	TotalDays        int64     `json:"total_days"`
	DetectedAt       time.Time `json:"detected_at"`
}

// ============================================================================
// 12. User Retention & App Feedback Payloads
// ============================================================================

// UserAppReviewReminderData is the data contract for NotificationEventUserAppReviewReminder.
// Dispatched once to active users after 30+ days since registration.
type UserAppReviewReminderData struct {
	UserID         string    `json:"user_id"`
	UserName       string    `json:"user_name"`
	RegisteredDays int64     `json:"registered_days"`
	RegisteredAt   time.Time `json:"registered_at"`
	ReviewURL      string    `json:"review_url,omitempty"`
	SentAt         time.Time `json:"sent_at"`
}

// ============================================================================
// 13. Badge & Achievement Payloads
// ============================================================================

// BadgeTierUpgradedData is the data contract for NotificationEventBadgeTierUpgraded.
// Dispatched to a user when permanent badge progress crosses a tier threshold.
type BadgeTierUpgradedData struct {
	BadgeKey      string    `json:"badge_key"`
	BadgeTitleFA  string    `json:"badge_title_fa"`
	OldTier       string    `json:"old_tier"`
	NewTier       string    `json:"new_tier"`
	ProgressCount int64     `json:"progress_count"`
	UpgradedAt    time.Time `json:"upgraded_at"`
}
