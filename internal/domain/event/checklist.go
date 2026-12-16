package event

// ChecklistUpdated is raised after a checklist item is created, claimed, released, or deleted.
type ChecklistUpdated struct {
	BaseEvent
	GroupID     int64
	GroupTitle  string
	ItemID      int64
	ActorUserID int64
	ActorName   string
	Action      string
}

func (ChecklistUpdated) EventType() EventType { return "checklist.updated" }
