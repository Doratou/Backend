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
