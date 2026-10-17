package blog

import (
	"context"
	"errors"
	"strings"

	blogv1 "goblog/gen/go/blog/v1"
	"goblog/internal/auth"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Service struct {
	blogv1.UnimplementedBlogServiceServer
	posts PostRepository
	users UserRepository
}

func NewService(posts PostRepository, users UserRepository) *Service {
	return &Service{posts: posts, users: users}
}

func (s *Service) ListPosts(ctx context.Context, req *blogv1.ListPostsRequest) (*blogv1.ListPostsResponse, error) {
	if _, ok := auth.UserIDFromContext(ctx); !ok {
		return nil, status.Error(codes.Unauthenticated, "user id is missing")
	}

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

	posts, err := s.posts.List(ctx, int(limit), int(offset))
	if err != nil {
		return nil, internalError(err)
	}

	responsePosts := make([]*blogv1.Post, 0, len(posts))
	for _, post := range posts {
		responsePosts = append(responsePosts, postToProto(post))
	}

	return &blogv1.ListPostsResponse{Posts: responsePosts}, nil
}

func (s *Service) CreatePost(ctx context.Context, req *blogv1.CreatePostRequest) (*blogv1.CreatePostResponse, error) {
	userID, ok := auth.UserIDFromContext(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "user id is missing")
	}

	body := strings.TrimSpace(req.GetBody())
	if body == "" {
		return nil, status.Error(codes.InvalidArgument, "post body must not be empty")
	}

	if _, err := s.users.GetUserByID(ctx, userID); err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, status.Error(codes.NotFound, "user not found")
		}
		return nil, internalError(err)
	}

	post, err := s.posts.Create(ctx, Post{AuthorID: userID, Body: body})
	if err != nil {
		return nil, internalError(err)
	}

	return &blogv1.CreatePostResponse{Post: postToProto(post)}, nil
}

func (s *Service) UpdatePost(ctx context.Context, req *blogv1.UpdatePostRequest) (*blogv1.UpdatePostResponse, error) {
	userID, ok := auth.UserIDFromContext(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "user id is missing")
	}

	postID := req.GetPostId()
	if postID <= 0 {
		return nil, status.Error(codes.InvalidArgument, "post id must be a positive integer")
	}
	body := strings.TrimSpace(req.GetBody())
	if body == "" {
		return nil, status.Error(codes.InvalidArgument, "post body must not be empty")
	}

	post, err := s.posts.GetByID(ctx, postID)
	if err != nil {
		return nil, postError(err)
	}
	if post.AuthorID != userID {
		return nil, status.Error(codes.PermissionDenied, "only the author can update the post")
	}

	post.Body = body
	post, err = s.posts.Update(ctx, post)
	if err != nil {
		return nil, postError(err)
	}

	return &blogv1.UpdatePostResponse{Post: postToProto(post)}, nil
}

func (s *Service) DeletePost(ctx context.Context, req *blogv1.DeletePostRequest) (*blogv1.DeletePostResponse, error) {
	userID, ok := auth.UserIDFromContext(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "user id is missing")
	}

	postID := req.GetPostId()
	if postID <= 0 {
		return nil, status.Error(codes.InvalidArgument, "post id must be a positive integer")
	}

	post, err := s.posts.GetByID(ctx, postID)
	if err != nil {
		return nil, postError(err)
	}
	if post.AuthorID != userID {
		return nil, status.Error(codes.PermissionDenied, "only the author can delete the post")
	}

	if err := s.posts.Delete(ctx, postID); err != nil {
		return nil, postError(err)
	}

	return &blogv1.DeletePostResponse{}, nil
}

func (s *Service) LikePost(ctx context.Context, req *blogv1.LikePostRequest) (*blogv1.LikePostResponse, error) {
	if _, ok := auth.UserIDFromContext(ctx); !ok {
		return nil, status.Error(codes.Unauthenticated, "user id is missing")
	}

	if err := s.validatePostExists(ctx, req.GetPostId()); err != nil {
		return nil, err
	}

	return &blogv1.LikePostResponse{}, nil
}

func (s *Service) UnlikePost(ctx context.Context, req *blogv1.UnlikePostRequest) (*blogv1.UnlikePostResponse, error) {
	if _, ok := auth.UserIDFromContext(ctx); !ok {
		return nil, status.Error(codes.Unauthenticated, "user id is missing")
	}

	if err := s.validatePostExists(ctx, req.GetPostId()); err != nil {
		return nil, err
	}

	return &blogv1.UnlikePostResponse{}, nil
}

func (s *Service) validatePostExists(ctx context.Context, postID int64) error {
	if postID <= 0 {
		return status.Error(codes.InvalidArgument, "post id must be a positive integer")
	}
	if _, err := s.posts.GetByID(ctx, postID); err != nil {
		return postError(err)
	}

	return nil
}

func postToProto(post Post) *blogv1.Post {
	return &blogv1.Post{
		Id: post.ID,
		Author: &blogv1.Author{
			Id:       post.Author.ID,
			Nickname: post.Author.Nickname,
			PhotoUrl: post.Author.PhotoURL,
		},
		Body:       post.Body,
		CreatedAt:  timestamppb.New(post.CreatedAt),
		LikesCount: 0,
		LikedByMe:  false,
	}
}

func postError(err error) error {
	if errors.Is(err, ErrNotFound) {
		return status.Error(codes.NotFound, "post not found")
	}

	return internalError(err)
}

func internalError(err error) error {
	return status.Error(codes.Internal, err.Error())
}
