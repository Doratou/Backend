package event

import "time"

// PollCreated is raised after a new poll is created inside a group.
type PollCreated struct {
	BaseEvent
	PollID        int64
	GroupID       int64
	GroupTitle    string
	CreatorUserID int64
	CreatorName   string
	Question      string
	Options       []string
	ExpiresAt     *time.Time
}

func (PollCreated) EventType() EventType { return "poll.created" }

// PollOptionTally captures final vote counts and percentages for a single poll option.
type PollOptionTally struct {
	OptionID   int64
	Text       string
	VoteCount  int
	Percentage float64
}

// PollClosed is raised after an active poll is closed with final vote tallies.
type PollClosed struct {
	BaseEvent
	PollID         int64
	GroupID        int64
	GroupTitle     string
	ClosedByUserID int64
	Question       string
	TotalVotes     int
	Results        []PollOptionTally
	WinningOptions []PollOptionTally
}

func (PollClosed) EventType() EventType { return "poll.closed" }

// PollVoted is raised after a member casts or replaces their vote in a poll.
type PollVoted struct {
	BaseEvent
	PollID      int64
	GroupID     int64
	VoterUserID int64
	OptionIDs   []int64
}

func (PollVoted) EventType() EventType { return "poll.voted" }
