package blog_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	blogv1 "goblog/gen/go/blog/v1"
	"goblog/internal/auth"
	"goblog/internal/blog"
	postgresstorage "goblog/internal/storage/postgres"
	redisstorage "goblog/internal/storage/redis"

	"github.com/go-redis/redismock/v9"
	"github.com/google/go-cmp/cmp"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"google.golang.org/protobuf/testing/protocmp"
	"google.golang.org/protobuf/types/known/timestamppb"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

const mainFeedCacheKey = "goblog:v1:feed:0:10"

func TestService_ListPosts_FromDatabase(t *testing.T) {
	db, err := gorm.Open(
		sqlite.Open("file:list-posts-test?mode=memory&cache=shared"),
		&gorm.Config{},
	)
	require.NoError(t, err)

	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() {
		require.NoError(t, sqlDB.Close())
	})

	require.NoError(t, postgresstorage.Migrate(db))

	author := postgresstorage.UserModel{
		ID:       42,
		Nickname: "db-author",
		PhotoURL: "https://example.com/db-author.png",
	}
	require.NoError(t, db.Create(&author).Error)

	baseTime := time.Date(2026, time.November, 17, 12, 0, 0, 0, time.UTC)
	posts := []postgresstorage.PostModel{
		{ID: 101, AuthorID: author.ID, Body: "oldest", CreatedAt: baseTime},
		{ID: 102, AuthorID: author.ID, Body: "second", CreatedAt: baseTime.Add(time.Minute)},
		{ID: 103, AuthorID: author.ID, Body: "third", CreatedAt: baseTime.Add(2 * time.Minute)},
		{ID: 104, AuthorID: author.ID, Body: "newest", CreatedAt: baseTime.Add(3 * time.Minute)},
	}
	require.NoError(t, db.Create(&posts).Error)

	cache := &unexpectedFeedCache{}
	service := blog.NewService(
		postgresstorage.NewRepository(db),
		nil,
		staticLikeRepository{
			stats: map[int64]blog.LikeStats{
				103: {Count: 7, LikedByMe: true},
				102: {Count: 2, LikedByMe: false},
			},
		},
		cache,
		zap.NewNop(),
	)

	ctx := auth.WithUserID(context.Background(), 9001)
	response, err := service.ListPosts(ctx, &blogv1.ListPostsRequest{
		Limit:  2,
		Offset: 1,
	})
	require.NoError(t, err)

	expected := &blogv1.ListPostsResponse{Posts: []*blogv1.Post{
		{
			Id: 103,
			Author: &blogv1.Author{
				Id:       author.ID,
				Nickname: author.Nickname,
				PhotoUrl: author.PhotoURL,
			},
			Body:       "third",
			CreatedAt:  timestamppb.New(baseTime.Add(2 * time.Minute)),
			LikesCount: 7,
			LikedByMe:  true,
		},
		{
			Id: 102,
			Author: &blogv1.Author{
				Id:       author.ID,
				Nickname: author.Nickname,
				PhotoUrl: author.PhotoURL,
			},
			Body:       "second",
			CreatedAt:  timestamppb.New(baseTime.Add(time.Minute)),
			LikesCount: 2,
			LikedByMe:  false,
		},
	}}
	require.Empty(t, cmp.Diff(expected, response, protocmp.Transform()))
	require.Zero(t, cache.calls, "Redis cache must not be used for non-standard pagination")
}

func TestService_ListPosts_FromRedis(t *testing.T) {
	redisClient, redisMock := redismock.NewClientMock()
	t.Cleanup(func() {
		require.NoError(t, redisClient.Close())
	})

	createdAt := time.Date(2026, time.November, 17, 15, 30, 0, 0, time.UTC)
	cachedPosts := []cachedPostFixture{
		{
			ID:       501,
			AuthorID: 77,
			Author: cachedUserFixture{
				ID:       77,
				Nickname: "redis-author",
				PhotoURL: "https://example.com/redis-author.png",
			},
			Body:      "served from Redis",
			CreatedAt: createdAt,
		},
	}
	cachedJSON, err := json.Marshal(cachedPosts)
	require.NoError(t, err)
	redisMock.ExpectGet(mainFeedCacheKey).SetVal(string(cachedJSON))

	posts := &unexpectedPostRepository{}
	service := blog.NewService(
		posts,
		nil,
		staticLikeRepository{
			stats: map[int64]blog.LikeStats{
				501: {Count: 11, LikedByMe: true},
			},
		},
		redisstorage.NewRepository(redisClient, nil),
		zap.NewNop(),
	)

	ctx := auth.WithUserID(context.Background(), 9001)
	response, err := service.ListPosts(ctx, &blogv1.ListPostsRequest{
		Limit:  10,
		Offset: 0,
	})
	require.NoError(t, err)

	expected := &blogv1.ListPostsResponse{Posts: []*blogv1.Post{
		{
			Id: 501,
			Author: &blogv1.Author{
				Id:       77,
				Nickname: "redis-author",
				PhotoUrl: "https://example.com/redis-author.png",
			},
			Body:       "served from Redis",
			CreatedAt:  timestamppb.New(createdAt),
			LikesCount: 11,
			LikedByMe:  true,
		},
	}}
	require.Empty(t, cmp.Diff(expected, response, protocmp.Transform()))
	require.Zero(t, posts.listCalls, "database must not be used on a Redis cache hit")
	require.NoError(t, redisMock.ExpectationsWereMet())
}

type staticLikeRepository struct {
	stats map[int64]blog.LikeStats
}

func (r staticLikeRepository) Like(context.Context, int64, int64) error {
	return errors.New("unexpected Like call")
}

func (r staticLikeRepository) Unlike(context.Context, int64, int64) error {
	return errors.New("unexpected Unlike call")
}

func (r staticLikeRepository) GetStats(
	_ context.Context,
	postIDs []int64,
	_ int64,
) (map[int64]blog.LikeStats, error) {
	result := make(map[int64]blog.LikeStats, len(postIDs))
	for _, postID := range postIDs {
		result[postID] = r.stats[postID]
	}
	return result, nil
}

func (r staticLikeRepository) DeletePost(context.Context, int64) error {
	return errors.New("unexpected DeletePost call")
}

type unexpectedFeedCache struct {
	calls int
}

func (c *unexpectedFeedCache) GetMainFeed(context.Context) ([]blog.Post, bool, error) {
	c.calls++
	return nil, false, errors.New("unexpected GetMainFeed call")
}

func (c *unexpectedFeedCache) SetMainFeed(context.Context, []blog.Post) error {
	c.calls++
	return errors.New("unexpected SetMainFeed call")
}

func (c *unexpectedFeedCache) InvalidateMainFeed(context.Context) error {
	c.calls++
	return errors.New("unexpected InvalidateMainFeed call")
}

type unexpectedPostRepository struct {
	listCalls int
}

func (r *unexpectedPostRepository) List(context.Context, int, int) ([]blog.Post, error) {
	r.listCalls++
	return nil, errors.New("unexpected database List call")
}

func (r *unexpectedPostRepository) GetByID(context.Context, int64) (blog.Post, error) {
	return blog.Post{}, errors.New("unexpected GetByID call")
}

func (r *unexpectedPostRepository) Create(context.Context, blog.Post) (blog.Post, error) {
	return blog.Post{}, errors.New("unexpected Create call")
}

func (r *unexpectedPostRepository) Update(context.Context, blog.Post) (blog.Post, error) {
	return blog.Post{}, errors.New("unexpected Update call")
}

func (r *unexpectedPostRepository) Delete(context.Context, int64) error {
	return errors.New("unexpected Delete call")
}

type cachedPostFixture struct {
	ID        int64             `json:"id"`
	AuthorID  int64             `json:"author_id"`
	Author    cachedUserFixture `json:"author"`
	Body      string            `json:"body"`
	CreatedAt time.Time         `json:"created_at"`
}

type cachedUserFixture struct {
	ID       int64  `json:"id"`
	Nickname string `json:"nickname"`
	PhotoURL string `json:"photo_url"`
}
