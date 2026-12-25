package groupadmin

import "context"

// Access is granted only by the authenticated admin group router, for one actor,
// group and operation. It never substitutes the identity of a group member.
type Action uint8

const (
	Read Action = iota + 1
	ModeratePoll
	DeleteDraw
	DeleteChecklistItem
	DeleteGalleryMedia
	Cover
	ManageGroup
	ListGroups
	DeleteGalleryAlbum
)

type grant struct {
	actorID, groupID int64
	action           Action
}
type key struct{}

func WithAccess(ctx context.Context, actorID, groupID int64, action Action) context.Context {
	return context.WithValue(ctx, key{}, grant{actorID, groupID, action})
}

// IsScoped reports an authenticated moderation request. Other service operations
// must reject a scoped call unless their own grant explicitly authorizes it.
func IsScoped(ctx context.Context) bool {
	_, ok := ctx.Value(key{}).(grant)
	return ok
}
func Allows(ctx context.Context, actorID, groupID int64, action Action) bool {
	g, ok := ctx.Value(key{}).(grant)
	return ok && actorID > 0 && groupID > 0 && g.actorID == actorID && g.groupID == groupID && g.action == action
}

// IsList grants only access to group covers and owner profiles for the admin table.
func IsList(ctx context.Context, actorID int64) bool {
	g, ok := ctx.Value(key{}).(grant)
	return ok && actorID > 0 && g.actorID == actorID && g.groupID == 0 && g.action == ListGroups
}
func Group(ctx context.Context, actorID int64, action Action) int64 {
	g, ok := ctx.Value(key{}).(grant)
	if ok && Allows(ctx, actorID, g.groupID, action) {
		return g.groupID
	}
	return 0
}
func Actor(ctx context.Context, groupID int64, action Action) int64 {
	g, ok := ctx.Value(key{}).(grant)
	if ok && Allows(ctx, g.actorID, groupID, action) {
		return g.actorID
	}
	return 0
}
