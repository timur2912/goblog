package blog

import (
	"context"
	"errors"
)

var ErrNotFound = errors.New("not found")

type UserRepository interface {
	GetUserByID(ctx context.Context, id int64) (User, error)
}

type PostRepository interface {
	List(ctx context.Context, limit, offset int) ([]Post, error)
	GetByID(ctx context.Context, id int64) (Post, error)
	Create(ctx context.Context, post Post) (Post, error)
	Update(ctx context.Context, post Post) (Post, error)
	Delete(ctx context.Context, id int64) error
}

type LikeRepository interface {
	Like(ctx context.Context, postID, userID int64) error
	Unlike(ctx context.Context, postID, userID int64) error
	GetStats(ctx context.Context, postIDs []int64, userID int64) (map[int64]LikeStats, error)
	DeletePost(ctx context.Context, postID int64) error
}

type FeedCache interface {
	GetMainFeed(ctx context.Context) ([]Post, bool, error)
	SetMainFeed(ctx context.Context, posts []Post) error
	InvalidateMainFeed(ctx context.Context) error
}
