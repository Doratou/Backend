package event

// ExpenseCreated is raised after an expense is created inside a group.
type ExpenseCreated struct {
	BaseEvent
	ExpenseID        int64
	GroupID          int64
	CreatorUserID    int64
	CreatorMemberID  int64
	TotalAmountToman int64
}

func (ExpenseCreated) EventType() EventType { return "expense.created" }
