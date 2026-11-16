package grpcserver

import (
	"context"
	"strconv"

	"goblog/internal/auth"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func userIDInterceptor(
	ctx context.Context,
	req any,
	_ *grpc.UnaryServerInfo,
	handler grpc.UnaryHandler,
) (any, error) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return nil, status.Error(
			codes.Unauthenticated,
			"x-user-id header is required",
		)
	}

	values := md.Get(auth.GRPCUserIDMetadataKey)
	if len(values) != 1 {
		return nil, status.Error(
			codes.Unauthenticated,
			"exactly one x-user-id header is required",
		)
	}

	userID, err := strconv.ParseInt(values[0], 10, 64)
	if err != nil || userID <= 0 {
		return nil, status.Error(
			codes.Unauthenticated,
			"x-user-id must be a positive integer",
		)
	}

	ctx = auth.WithUserID(ctx, userID)

	return handler(ctx, req)
}
