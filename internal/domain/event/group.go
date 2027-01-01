package event

// GroupMemberLeft is raised after a member voluntarily leaves or is removed from a group.
type GroupMemberLeft struct {
	BaseEvent
	GroupID      int64
	GroupTitle   string
	ActorUserID  int64
	TargetUserID int64
	Reason       string
}

func (GroupMemberLeft) EventType() EventType { return "group.member_left" }

// GroupAnnouncementCreated is raised after a group owner creates an announcement for active members.
type GroupAnnouncementCreated struct {
	BaseEvent
	GroupID          int64
	GroupTitle       string
	OwnerUserID      int64
	OwnerName        string
	RecipientUserIDs []int64
	Title            string
	Message          string
}

func (GroupAnnouncementCreated) EventType() EventType { return "group.announcement_created" }

// GroupClosed is raised after a group transitions into the CLOSED status.
type GroupClosed struct {
	BaseEvent
	GroupID       int64
	GroupTitle    string
	OwnerUserID   int64
	MemberUserIDs []int64
}

func (GroupClosed) EventType() EventType { return "group.closed" }
