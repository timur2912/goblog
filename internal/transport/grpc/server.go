package grpcserver

import (
	blogv1 "goblog/gen/go/blog/v1"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func New(blogService blogv1.BlogServiceServer) *grpc.Server {
	server := grpc.NewServer(grpc.UnaryInterceptor(userIDInterceptor))

	blogv1.RegisterBlogServiceServer(server, blogService)
	reflection.Register(server)

	return server
}
