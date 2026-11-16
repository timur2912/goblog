package auth

import "context"

const (
	HTTPUserIDHeader      = "X-User-ID"
	GRPCUserIDMetadataKey = "x-user-id"
)

type userIDContextKey struct{}

func WithUserID(ctx context.Context, userID int64) context.Context {
	return context.WithValue(ctx, userIDContextKey{}, userID)
}

func UserIDFromContext(ctx context.Context) (int64, bool) {
	userID, ok := ctx.Value(userIDContextKey{}).(int64)
	return userID, ok
}
