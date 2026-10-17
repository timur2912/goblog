package postgres

import (
	"context"
	"errors"
	"fmt"

	"goblog/internal/blog"

	"gorm.io/gorm"
)

type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) List(ctx context.Context, limit, offset int) ([]blog.Post, error) {
	var models []PostModel

	result := r.db.WithContext(ctx).
		Preload("Author").
		Order("created_at DESC").
		Limit(limit).
		Offset(offset).
		Find(&models)
	if result.Error != nil {
		return nil, fmt.Errorf("list posts: %w", result.Error)
	}

	posts := make([]blog.Post, 0, len(models))
	for _, model := range models {
		posts = append(posts, postFromModel(model))
	}

	return posts, nil
}

func (r *Repository) GetByID(ctx context.Context, id int64) (blog.Post, error) {
	var model PostModel

	result := r.db.WithContext(ctx).
		Preload("Author").
		First(&model, id)
	if errors.Is(result.Error, gorm.ErrRecordNotFound) {
		return blog.Post{}, blog.ErrNotFound
	}
	if result.Error != nil {
		return blog.Post{}, fmt.Errorf("get post: %w", result.Error)
	}

	return postFromModel(model), nil
}

func (r *Repository) Create(ctx context.Context, post blog.Post) (blog.Post, error) {
	model := PostModel{
		AuthorID: post.AuthorID,
		Body:     post.Body,
	}

	if err := r.db.WithContext(ctx).Create(&model).Error; err != nil {
		return blog.Post{}, fmt.Errorf("create post: %w", err)
	}

	return r.GetByID(ctx, model.ID)
}

func (r *Repository) Update(ctx context.Context, post blog.Post) (blog.Post, error) {
	result := r.db.WithContext(ctx).
		Model(&PostModel{}).
		Where("id = ?", post.ID).
		Update("body", post.Body)
	if result.Error != nil {
		return blog.Post{}, fmt.Errorf("update post: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return blog.Post{}, blog.ErrNotFound
	}

	return r.GetByID(ctx, post.ID)
}

func (r *Repository) Delete(ctx context.Context, id int64) error {
	result := r.db.WithContext(ctx).Delete(&PostModel{}, id)
	if result.Error != nil {
		return fmt.Errorf("delete post: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return blog.ErrNotFound
	}

	return nil
}

func (r *Repository) GetUserByID(ctx context.Context, id int64) (blog.User, error) {
	var model UserModel

	result := r.db.WithContext(ctx).First(&model, id)
	if errors.Is(result.Error, gorm.ErrRecordNotFound) {
		return blog.User{}, blog.ErrNotFound
	}
	if result.Error != nil {
		return blog.User{}, fmt.Errorf("get user: %w", result.Error)
	}

	return userFromModel(model), nil
}

func postFromModel(model PostModel) blog.Post {
	return blog.Post{
		ID:        model.ID,
		AuthorID:  model.AuthorID,
		Author:    userFromModel(model.Author),
		Body:      model.Body,
		CreatedAt: model.CreatedAt,
	}
}

func userFromModel(model UserModel) blog.User {
	return blog.User{
		ID:       model.ID,
		Nickname: model.Nickname,
		PhotoURL: model.PhotoURL,
	}
}
