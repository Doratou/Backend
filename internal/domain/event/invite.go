package event

// GroupInviteSent is raised after a direct group invitation is created for a recipient.
type GroupInviteSent struct {
	BaseEvent
	InviteID        int64
	GroupID         int64
	GroupTitle      string
	SenderUserID    int64
	RecipientUserID int64
}

func (GroupInviteSent) EventType() EventType { return "invite.group_sent" }

// GroupMemberJoined is raised after a user joins a group via direct invite or invite link.
type GroupMemberJoined struct {
	BaseEvent
	GroupID    int64
	GroupTitle string
	UserID     int64
	UserName   string
	Source     string
}

func (GroupMemberJoined) EventType() EventType { return "invite.group_member_joined" }
