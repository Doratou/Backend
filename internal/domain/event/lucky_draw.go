package event

import (
	"encoding/json"

	"github.com/Doratou/Backend/internal/domain/enum"
)

// LuckyDrawCandidateSnapshot carries a draw candidate's type and raw JSON value.
type LuckyDrawCandidateSnapshot struct {
	Type  enum.LuckyDrawCandidateType
	Value json.RawMessage
}

// LuckyDrawCreated is raised after a new lucky draw draft is created in a group.
type LuckyDrawCreated struct {
	BaseEvent
	DrawID        int64
	GroupID       int64
	GroupTitle    string
	CreatorUserID int64
	CreatorName   string
	Title         string
	Candidates    []LuckyDrawCandidateSnapshot
}

func (LuckyDrawCreated) EventType() EventType { return "lucky_draw.created" }

// LuckyDrawCompleted is raised after a draft lucky draw transitions to completed with a winner.
type LuckyDrawCompleted struct {
	BaseEvent
	DrawID      int64
	GroupID     int64
	GroupTitle  string
	ActorUserID int64
	Title       string
	Winner      LuckyDrawCandidateSnapshot
}

func (LuckyDrawCompleted) EventType() EventType { return "lucky_draw.completed" }
