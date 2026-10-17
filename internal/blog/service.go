package blog

import (
	"context"
	blogv1 "goblog/gen/go/blog/v1"
	"strings"
	"time"

	"goblog/internal/auth"

	"google.golang.org/protobuf/types/known/timestamppb"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Service struct {
	blogv1.UnimplementedBlogServiceServer
}

func NewService() *Service {
	return &Service{}
}

func (s *Service) ListPosts(ctx context.Context, req *blogv1.ListPostsRequest) (*blogv1.ListPostsResponse, error) {
	userID, ok := auth.UserIDFromContext(ctx)
	if !ok {
		return nil, status.Error(
			codes.Unauthenticated,
			"user id is missing",
		)
	}

	createdAt := time.Date(2026, time.March, 29, 12, 30, 0, 0, time.UTC)

	limit := req.GetLimit()
	offset := req.GetOffset()

	if limit == 0 {
		limit = 20
	}

	if limit < 0 || limit > 100 {
		return nil, status.Error(codes.InvalidArgument, "limit must be between 1 and 100")
	}

	if offset < 0 {
		return nil, status.Error(codes.InvalidArgument, "offset must be greater or equal to 0")
	}

	posts := []*blogv1.Post{
		{
			Id: 1,
			Author: &blogv1.Author{
				Id:       42,
				Nickname: "pythonista",
				PhotoUrl: "https://example.com/avatar.jpg",
			},
			Body:       "Мой первый пост",
			CreatedAt:  timestamppb.New(createdAt),
			LikesCount: 7,
			LikedByMe:  userID == 42,
		},
	}

	if int64(offset) >= int64(len(posts)) {
		return &blogv1.ListPostsResponse{
			Posts: []*blogv1.Post{},
		}, nil
	}

	start := int(offset)
	pageSize := int(limit)

	remaining := len(posts) - start
	if pageSize > remaining {
		pageSize = remaining
	}

	end := start + pageSize

	return &blogv1.ListPostsResponse{
		Posts: posts[start:end],
	}, nil
}

func (s *Service) CreatePost(ctx context.Context, req *blogv1.CreatePostRequest) (*blogv1.CreatePostResponse, error) {
	userID, ok := auth.UserIDFromContext(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "user id is missing")
	}

	body := strings.TrimSpace(req.GetBody())
	if body == "" {
		return nil, status.Error(
			codes.InvalidArgument,
			"post body must not be empty",
		)
	}

	post := &blogv1.Post{
		Id: 2,
		Author: &blogv1.Author{
			Id:       userID,
			Nickname: "current-user",
			PhotoUrl: "https://example.com/current-user.jpg",
		},
		Body:       body,
		CreatedAt:  timestamppb.Now(),
		LikesCount: 0,
		LikedByMe:  false,
	}

	return &blogv1.CreatePostResponse{
		Post: post,
	}, nil
}

func (s *Service) UpdatePost(
	ctx context.Context,
	req *blogv1.UpdatePostRequest,
) (*blogv1.UpdatePostResponse, error) {
	userID, ok := auth.UserIDFromContext(ctx)
	if !ok {
		return nil, status.Error(
			codes.Unauthenticated,
			"user id is missing",
		)
	}

	postID := req.GetPostId()
	if postID <= 0 {
		return nil, status.Error(
			codes.InvalidArgument,
			"post id must be a positive integer",
		)
	}

	body := strings.TrimSpace(req.GetBody())
	if body == "" {
		return nil, status.Error(
			codes.InvalidArgument,
			"post body must not be empty",
		)
	}

	if postID != 1 {
		return nil, status.Error(
			codes.NotFound,
			"post not found",
		)
	}

	if userID != 42 {
		return nil, status.Error(
			codes.PermissionDenied,
			"only the author can update the post",
		)
	}

	createdAt := time.Date(
		2026,
		time.March,
		29,
		12,
		30,
		0,
		0,
		time.UTC,
	)

	post := &blogv1.Post{
		Id: 1,
		Author: &blogv1.Author{
			Id:       42,
			Nickname: "pythonista",
			PhotoUrl: "https://example.com/avatar.jpg",
		},
		Body:       body,
		CreatedAt:  timestamppb.New(createdAt),
		LikesCount: 7,
		LikedByMe:  userID == 42,
	}

	return &blogv1.UpdatePostResponse{
		Post: post,
	}, nil
}

func (s *Service) DeletePost(
	ctx context.Context,
	req *blogv1.DeletePostRequest,
) (*blogv1.DeletePostResponse, error) {
	userID, ok := auth.UserIDFromContext(ctx)
	if !ok {
		return nil, status.Error(
			codes.Unauthenticated,
			"user id is missing",
		)
	}

	postID := req.GetPostId()
	if postID <= 0 {
		return nil, status.Error(
			codes.InvalidArgument,
			"post id must be a positive integer",
		)
	}

	if postID != 1 {
		return nil, status.Error(
			codes.NotFound,
			"post not found",
		)
	}

	if userID != 42 {
		return nil, status.Error(
			codes.PermissionDenied,
			"only the author can delete the post",
		)
	}

	return &blogv1.DeletePostResponse{}, nil
}

func (s *Service) LikePost(
	ctx context.Context,
	req *blogv1.LikePostRequest,
) (*blogv1.LikePostResponse, error) {
	if _, ok := auth.UserIDFromContext(ctx); !ok {
		return nil, status.Error(
			codes.Unauthenticated,
			"user id is missing",
		)
	}

	postID := req.GetPostId()
	if postID <= 0 {
		return nil, status.Error(
			codes.InvalidArgument,
			"post id must be a positive integer",
		)
	}

	if postID != 1 {
		return nil, status.Error(
			codes.NotFound,
			"post not found",
		)
	}

	return &blogv1.LikePostResponse{}, nil
}

func (s *Service) UnlikePost(ctx context.Context, req *blogv1.UnlikePostRequest) (*blogv1.UnlikePostResponse, error) {
	if _, ok := auth.UserIDFromContext(ctx); !ok {
		return nil, status.Error(
			codes.Unauthenticated,
			"user id is missing",
		)
	}

	postID := req.GetPostId()
	if postID <= 0 {
		return nil, status.Error(
			codes.InvalidArgument,
			"post id must be a positive integer",
		)
	}

	if postID != 1 {
		return nil, status.Error(
			codes.NotFound,
			"post not found",
		)
	}

	return &blogv1.UnlikePostResponse{}, nil
}
