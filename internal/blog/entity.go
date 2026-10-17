package blog

import "time"

type User struct {
	ID       int64
	Nickname string
	PhotoURL string
}

type Post struct {
	ID        int64
	AuthorID  int64
	Author    User
	Body      string
	CreatedAt time.Time
}
