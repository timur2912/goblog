package redisstorage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"goblog/internal/blog"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/redis/go-redis/v9"
)

const (
	mainFeedKey = "goblog:v1:feed:0:10"
	mainFeedTTL = time.Minute
)

type Repository struct {
	client                  *redis.Client
	redisLikesFetchDuration prometheus.Observer
}

func NewRepository(client *redis.Client, redisLikesFetchDuration prometheus.Observer) *Repository {
	return &Repository{
		client:                  client,
		redisLikesFetchDuration: redisLikesFetchDuration,
	}
}

func (r *Repository) Like(ctx context.Context, postID, userID int64) error {
	if err := r.client.SAdd(ctx, likesKey(postID), userID).Err(); err != nil {
		return fmt.Errorf("add like: %w", err)
	}

	return nil
}

func (r *Repository) Unlike(ctx context.Context, postID, userID int64) error {
	if err := r.client.SRem(ctx, likesKey(postID), userID).Err(); err != nil {
		return fmt.Errorf("remove like: %w", err)
	}

	return nil
}

func (r *Repository) GetStats(
	ctx context.Context,
	postIDs []int64,
	userID int64,
) (map[int64]blog.LikeStats, error) {
	stats := make(map[int64]blog.LikeStats, len(postIDs))
	if len(postIDs) == 0 {
		return stats, nil
	}

	type commands struct {
		postID int64
		count  *redis.IntCmd
		liked  *redis.BoolCmd
	}

	pipe := r.client.Pipeline()
	pending := make([]commands, 0, len(postIDs))
	for _, postID := range postIDs {
		key := likesKey(postID)
		pending = append(pending, commands{
			postID: postID,
			count:  pipe.SCard(ctx, key),
			liked:  pipe.SIsMember(ctx, key, userID),
		})
	}

	startedAt := time.Now()
	_, err := pipe.Exec(ctx)
	r.redisLikesFetchDuration.Observe(time.Since(startedAt).Seconds())
	if err != nil {
		return nil, fmt.Errorf("get like stats: %w", err)
	}

	for _, command := range pending {
		stats[command.postID] = blog.LikeStats{
			Count:     command.count.Val(),
			LikedByMe: command.liked.Val(),
		}
	}

	return stats, nil
}

func (r *Repository) DeletePost(ctx context.Context, postID int64) error {
	if err := r.client.Del(ctx, likesKey(postID)).Err(); err != nil {
		return fmt.Errorf("delete post likes: %w", err)
	}

	return nil
}

func (r *Repository) GetMainFeed(ctx context.Context) ([]blog.Post, bool, error) {
	data, err := r.client.Get(ctx, mainFeedKey).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("get main feed cache: %w", err)
	}

	var cached []cachedPost
	if err := json.Unmarshal(data, &cached); err != nil {
		return nil, false, fmt.Errorf("decode main feed cache: %w", err)
	}

	posts := make([]blog.Post, 0, len(cached))
	for _, post := range cached {
		posts = append(posts, post.toBlogPost())
	}

	return posts, true, nil
}

func (r *Repository) SetMainFeed(ctx context.Context, posts []blog.Post) error {
	cached := make([]cachedPost, 0, len(posts))
	for _, post := range posts {
		cached = append(cached, cachedPostFromBlog(post))
	}

	data, err := json.Marshal(cached)
	if err != nil {
		return fmt.Errorf("encode main feed cache: %w", err)
	}

	if err := r.client.Set(ctx, mainFeedKey, data, mainFeedTTL).Err(); err != nil {
		return fmt.Errorf("set main feed cache: %w", err)
	}

	return nil
}

func (r *Repository) InvalidateMainFeed(ctx context.Context) error {
	if err := r.client.Del(ctx, mainFeedKey).Err(); err != nil {
		return fmt.Errorf("invalidate main feed cache: %w", err)
	}

	return nil
}

func likesKey(postID int64) string {
	return fmt.Sprintf("goblog:v1:post:%d:likes", postID)
}

type cachedPost struct {
	ID        int64      `json:"id"`
	AuthorID  int64      `json:"author_id"`
	Author    cachedUser `json:"author"`
	Body      string     `json:"body"`
	CreatedAt time.Time  `json:"created_at"`
}

type cachedUser struct {
	ID       int64  `json:"id"`
	Nickname string `json:"nickname"`
	PhotoURL string `json:"photo_url"`
}

func cachedPostFromBlog(post blog.Post) cachedPost {
	return cachedPost{
		ID:       post.ID,
		AuthorID: post.AuthorID,
		Author: cachedUser{
			ID:       post.Author.ID,
			Nickname: post.Author.Nickname,
			PhotoURL: post.Author.PhotoURL,
		},
		Body:      post.Body,
		CreatedAt: post.CreatedAt,
	}
}

func (post cachedPost) toBlogPost() blog.Post {
	return blog.Post{
		ID:       post.ID,
		AuthorID: post.AuthorID,
		Author: blog.User{
			ID:       post.Author.ID,
			Nickname: post.Author.Nickname,
			PhotoURL: post.Author.PhotoURL,
		},
		Body:      post.Body,
		CreatedAt: post.CreatedAt,
	}
}
