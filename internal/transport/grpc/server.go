package grpcserver

import (
	blogv1 "goblog/gen/go/blog/v1"

	"github.com/grpc-ecosystem/go-grpc-middleware/v2/interceptors/logging"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func New(blogService blogv1.BlogServiceServer, logger *zap.Logger) *grpc.Server {
	server := grpc.NewServer(
		grpc.ChainUnaryInterceptor(
			logging.UnaryServerInterceptor(
				interceptorLogger(logger),
				logging.WithLogOnEvents(
					logging.StartCall,
					logging.PayloadReceived,
					logging.PayloadSent,
					logging.FinishCall,
				),
			),
			userIDInterceptor,
		),
	)

	blogv1.RegisterBlogServiceServer(server, blogService)
	reflection.Register(server)

	return server
}
