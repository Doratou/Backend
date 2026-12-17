package templates

// CommandTemplateData binds a strongly-typed data struct to its embedded command template file.
type CommandTemplateData interface {
	TemplateName() string
}

// StartLinkedData holds fields for commands/start_linked.html.
type StartLinkedData struct {
	DisplayName string
	WebBaseURL  string
}

func (StartLinkedData) TemplateName() string { return "start_linked.html" }

// StartUnlinkedData holds fields for commands/start_unlinked.html.
type StartUnlinkedData struct {
	WebBaseURL string
}

func (StartUnlinkedData) TemplateName() string { return "start_unlinked.html" }

// LinkSuccessData holds fields for commands/link_success.html.
type LinkSuccessData struct {
	DisplayName string
}

func (LinkSuccessData) TemplateName() string { return "link_success.html" }

// LinkPromptData renders commands/link_prompt.html.
type LinkPromptData struct{}

func (LinkPromptData) TemplateName() string { return "link_prompt.html" }

// LinkErrorData holds fields for commands/link_error.html.
type LinkErrorData struct {
	Message string
}

func (LinkErrorData) TemplateName() string { return "link_error.html" }

// ProfileLinkedData holds fields for commands/profile_linked.html.
type ProfileLinkedData struct {
	Name          string
	FriendCode    string
	Wallet        int64
	Email         string
	EmailVerified bool
	Phone         string
	PhoneVerified bool
}

func (ProfileLinkedData) TemplateName() string { return "profile_linked.html" }

// ProfileUnlinkedData renders commands/profile_unlinked.html.
type ProfileUnlinkedData struct{}

func (ProfileUnlinkedData) TemplateName() string { return "profile_unlinked.html" }

// SettingsData renders commands/settings.html.
type SettingsData struct{}

func (SettingsData) TemplateName() string { return "settings.html" }

// UnlinkConfirmData renders commands/unlink_confirm.html.
type UnlinkConfirmData struct{}

func (UnlinkConfirmData) TemplateName() string { return "unlink_confirm.html" }

// UnlinkSuccessData renders commands/unlink_success.html.
type UnlinkSuccessData struct{}

func (UnlinkSuccessData) TemplateName() string { return "unlink_success.html" }

// UnlinkCancelledData renders commands/unlink_cancelled.html.
type UnlinkCancelledData struct{}

func (UnlinkCancelledData) TemplateName() string { return "unlink_cancelled.html" }

// SupportData holds fields for commands/support.html.
type SupportData struct {
	SupportUsername string
	SupportEmail    string
}

func (SupportData) TemplateName() string { return "support.html" }

// MaramData holds fields for commands/maram.html.
type MaramData struct {
	MaramURL string
}

func (MaramData) TemplateName() string { return "maram.html" }

// HelpData renders commands/help.html.
type HelpData struct{}

func (HelpData) TemplateName() string { return "help.html" }

// PingData renders commands/ping.html.
type PingData struct{}

func (PingData) TemplateName() string { return "ping.html" }

// FallbackPrivateData renders commands/fallback_private.html.
type FallbackPrivateData struct{}

func (FallbackPrivateData) TemplateName() string { return "fallback_private.html" }

// FriendActionResultData holds fields for commands/action_friend_result.html.
type FriendActionResultData struct {
	Accepted   bool
	SenderName string
}

func (FriendActionResultData) TemplateName() string { return "action_friend_result.html" }

// InviteActionResultData holds fields for commands/action_invite_result.html.
type InviteActionResultData struct {
	Accepted  bool
	GroupName string
}

func (InviteActionResultData) TemplateName() string { return "action_invite_result.html" }

// ActionErrorData holds fields for commands/action_error.html.
type ActionErrorData struct {
	Message string
}

func (ActionErrorData) TemplateName() string { return "action_error.html" }
