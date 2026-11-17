package grpcserver

import (
	blogv1 "goblog/gen/go/blog/v1"

	grpcprom "github.com/grpc-ecosystem/go-grpc-middleware/providers/prometheus"
	"github.com/grpc-ecosystem/go-grpc-middleware/v2/interceptors/logging"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func New(
	blogService blogv1.BlogServiceServer,
	logger *zap.Logger,
	serverMetrics *grpcprom.ServerMetrics,
) *grpc.Server {
	server := grpc.NewServer(
		grpc.ChainUnaryInterceptor(
			serverMetrics.UnaryServerInterceptor(),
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
		grpc.ChainStreamInterceptor(serverMetrics.StreamServerInterceptor()),
	)

	blogv1.RegisterBlogServiceServer(server, blogService)
	reflection.Register(server)
	serverMetrics.InitializeMetrics(server)

	return server
}
