package main

import (
	"context"
	"net"
	"net/http"
	"time"

	"goblog/internal/blog"
	"goblog/internal/config"
	appmetrics "goblog/internal/metrics"
	postgresstorage "goblog/internal/storage/postgres"
	redisstorage "goblog/internal/storage/redis"
	grpcserver "goblog/internal/transport/grpc"
	httpserver "goblog/internal/transport/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.uber.org/zap"
)

const (
	grpcAddress  = ":50051"
	grpcEndpoint = "localhost:50051"
	httpAddress  = ":8080"
)

func main() {
	logger, err := zap.NewProduction()
	if err != nil {
		panic(err)
	}
	defer func() {
		_ = logger.Sync()
	}()
	registry := prometheus.NewRegistry()
	metrics := appmetrics.New(registry)

	cfg, err := config.Load()
	if err != nil {
		logger.Fatal("load config", zap.Error(err))
	}

	db, err := postgresstorage.Open(context.Background(), cfg.DatabaseURL)
	if err != nil {
		logger.Fatal("connect to database", zap.Error(err))
	}

	if err := postgresstorage.Migrate(db); err != nil {
		logger.Fatal("migrate database", zap.Error(err))
	}

	sqlDB, err := db.DB()
	if err != nil {
		logger.Fatal("get database connection", zap.Error(err))
	}
	defer func() {
		if err := sqlDB.Close(); err != nil {
			logger.Error("close database", zap.Error(err))
		}
	}()

	redisClient, err := redisstorage.Open(context.Background(), cfg.RedisURL, logger)
	if err != nil {
		logger.Fatal("connect to Redis", zap.Error(err))
	}
	defer func() {
		if err := redisClient.Close(); err != nil {
			logger.Error("close Redis", zap.Error(err))
		}
	}()

	listener, err := net.Listen("tcp", grpcAddress)
	if err != nil {
		logger.Fatal("listen for gRPC", zap.String("address", grpcAddress), zap.Error(err))
	}

	postgresRepository := postgresstorage.NewRepository(db)
	redisRepository := redisstorage.NewRepository(redisClient, metrics.RedisLikesFetchDuration)
	blogService := blog.NewService(
		postgresRepository,
		postgresRepository,
		redisRepository,
		redisRepository,
		logger,
	)
	grpcServer := grpcserver.New(blogService, logger, metrics.GRPCServer)

	go func() {
		logger.Info("gRPC server is listening", zap.String("address", grpcAddress))

		if err := grpcServer.Serve(listener); err != nil {
			logger.Fatal("serve gRPC", zap.Error(err))
		}
	}()

	gateway, err := httpserver.NewGateway(
		context.Background(),
		grpcEndpoint,
		promhttp.HandlerFor(registry, promhttp.HandlerOpts{}),
	)
	if err != nil {
		logger.Fatal("create HTTP gateway", zap.Error(err))
	}

	httpServer := &http.Server{
		Addr:              httpAddress,
		Handler:           gateway,
		ReadHeaderTimeout: 5 * time.Second,
	}

	logger.Info("HTTP server is listening", zap.String("address", httpAddress))

	if err := httpServer.ListenAndServe(); err != nil {
		logger.Fatal("serve HTTP", zap.Error(err))
	}
}
