package postgres

import "time"

type UserModel struct {
	ID       int64  `gorm:"primaryKey;autoIncrement:false"`
	Nickname string `gorm:"not null"`
	PhotoURL string `gorm:"not null"`
}

func (UserModel) TableName() string {
	return "users"
}

type PostModel struct {
	ID        int64     `gorm:"primaryKey"`
	AuthorID  int64     `gorm:"not null;index"`
	Author    UserModel `gorm:"foreignKey:AuthorID;constraint:OnUpdate:CASCADE,OnDelete:RESTRICT"`
	Body      string    `gorm:"type:text;not null"`
	CreatedAt time.Time `gorm:"not null;index"`
}

func (PostModel) TableName() string {
	return "posts"
}
