package blog

import (
	"context"
	"errors"
	"strings"

	blogv1 "goblog/gen/go/blog/v1"
	"goblog/internal/auth"

	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Service struct {
	blogv1.UnimplementedBlogServiceServer
	posts     PostRepository
	users     UserRepository
	likes     LikeRepository
	feedCache FeedCache
	logger    *zap.Logger
}

func NewService(
	posts PostRepository,
	users UserRepository,
	likes LikeRepository,
	feedCache FeedCache,
	logger *zap.Logger,
) *Service {
	return &Service{
		posts:     posts,
		users:     users,
		likes:     likes,
		feedCache: feedCache,
		logger:    logger,
	}
}

func (s *Service) ListPosts(ctx context.Context, req *blogv1.ListPostsRequest) (*blogv1.ListPostsResponse, error) {
	userID, ok := auth.UserIDFromContext(ctx)
	if !ok {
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

	posts, err := s.listBasePosts(ctx, int(limit), int(offset))
	if err != nil {
		return nil, s.internalError(err)
	}
	if err := s.enrichLikes(ctx, posts, userID); err != nil {
		return nil, s.internalError(err)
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
		return nil, s.internalError(err)
	}

	post, err := s.posts.Create(ctx, Post{AuthorID: userID, Body: body})
	if err != nil {
		return nil, s.internalError(err)
	}
	s.invalidateMainFeed(ctx)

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
		return nil, s.postError(err)
	}
	if post.AuthorID != userID {
		return nil, status.Error(codes.PermissionDenied, "only the author can update the post")
	}

	post.Body = body
	post, err = s.posts.Update(ctx, post)
	if err != nil {
		return nil, s.postError(err)
	}
	s.invalidateMainFeed(ctx)

	posts := []Post{post}
	if err := s.enrichLikes(ctx, posts, userID); err != nil {
		return nil, s.internalError(err)
	}
	post = posts[0]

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
		return nil, s.postError(err)
	}
	if post.AuthorID != userID {
		return nil, status.Error(codes.PermissionDenied, "only the author can delete the post")
	}

	if err := s.posts.Delete(ctx, postID); err != nil {
		return nil, s.postError(err)
	}
	s.invalidateMainFeed(ctx)
	if err := s.likes.DeletePost(ctx, postID); err != nil {
		s.logger.Error("delete Redis data for post", zap.Int64("post_id", postID), zap.Error(err))
	}

	return &blogv1.DeletePostResponse{}, nil
}

func (s *Service) LikePost(ctx context.Context, req *blogv1.LikePostRequest) (*blogv1.LikePostResponse, error) {
	userID, ok := auth.UserIDFromContext(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "user id is missing")
	}

	if err := s.validatePostExists(ctx, req.GetPostId()); err != nil {
		return nil, err
	}
	if err := s.likes.Like(ctx, req.GetPostId(), userID); err != nil {
		return nil, s.internalError(err)
	}

	return &blogv1.LikePostResponse{}, nil
}

func (s *Service) UnlikePost(ctx context.Context, req *blogv1.UnlikePostRequest) (*blogv1.UnlikePostResponse, error) {
	userID, ok := auth.UserIDFromContext(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "user id is missing")
	}

	if err := s.validatePostExists(ctx, req.GetPostId()); err != nil {
		return nil, err
	}
	if err := s.likes.Unlike(ctx, req.GetPostId(), userID); err != nil {
		return nil, s.internalError(err)
	}

	return &blogv1.UnlikePostResponse{}, nil
}

func (s *Service) validatePostExists(ctx context.Context, postID int64) error {
	if postID <= 0 {
		return status.Error(codes.InvalidArgument, "post id must be a positive integer")
	}
	if _, err := s.posts.GetByID(ctx, postID); err != nil {
		return s.postError(err)
	}

	return nil
}

func (s *Service) listBasePosts(ctx context.Context, limit, offset int) ([]Post, error) {
	if limit != 10 || offset != 0 {
		return s.posts.List(ctx, limit, offset)
	}

	posts, hit, err := s.feedCache.GetMainFeed(ctx)
	if err != nil {
		s.logger.Error("read main feed cache", zap.Error(err))
	} else if hit {
		return posts, nil
	}

	posts, err = s.posts.List(ctx, limit, offset)
	if err != nil {
		return nil, err
	}

	if err := s.feedCache.SetMainFeed(ctx, posts); err != nil {
		s.logger.Error("write main feed cache", zap.Error(err))
	}

	return posts, nil
}

func (s *Service) enrichLikes(ctx context.Context, posts []Post, userID int64) error {
	postIDs := make([]int64, 0, len(posts))
	for _, post := range posts {
		postIDs = append(postIDs, post.ID)
	}

	stats, err := s.likes.GetStats(ctx, postIDs, userID)
	if err != nil {
		return err
	}

	for index := range posts {
		postStats := stats[posts[index].ID]
		posts[index].LikesCount = postStats.Count
		posts[index].LikedByMe = postStats.LikedByMe
	}

	return nil
}

func (s *Service) invalidateMainFeed(ctx context.Context) {
	if err := s.feedCache.InvalidateMainFeed(ctx); err != nil {
		s.logger.Error("invalidate main feed cache", zap.Error(err))
	}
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
		LikesCount: post.LikesCount,
		LikedByMe:  post.LikedByMe,
	}
}

func (s *Service) postError(err error) error {
	if errors.Is(err, ErrNotFound) {
		return status.Error(codes.NotFound, "post not found")
	}

	return s.internalError(err)
}

func (s *Service) internalError(err error) error {
	s.logger.Error("internal error", zap.Error(err))
	return status.Error(codes.Internal, "internal error")
}
