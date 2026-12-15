package event

import "github.com/Doratou/Backend/internal/domain/enum"

// FriendRequestSent is raised after a new or reopened friend request is persisted.
type FriendRequestSent struct {
	BaseEvent
	RequestID       int64
	RequesterUserID int64
	ReceiverUserID  int64
}

func (FriendRequestSent) EventType() EventType { return "friendship.request_sent" }

// FriendRequestResponded is raised after the receiver accepts or rejects a friend request.
type FriendRequestResponded struct {
	BaseEvent
	RequestID       int64
	RequesterUserID int64
	ResponderUserID int64
	Status          enum.FriendshipStatus
}

func (FriendRequestResponded) EventType() EventType { return "friendship.request_responded" }
