package main

import (
	"context"
	"log"
	"net"
	"net/http"
	"time"

	"goblog/internal/blog"
	"goblog/internal/config"
	postgresstorage "goblog/internal/storage/postgres"
	redisstorage "goblog/internal/storage/redis"
	grpcserver "goblog/internal/transport/grpc"
	httpserver "goblog/internal/transport/http"
)

const (
	grpcAddress  = ":50051"
	grpcEndpoint = "localhost:50051"
	httpAddress  = ":8080"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	db, err := postgresstorage.Open(context.Background(), cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("connect to database: %v", err)
	}

	if err := postgresstorage.Migrate(db); err != nil {
		log.Fatalf("migrate database: %v", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		log.Fatalf("get database connection: %v", err)
	}
	defer func() {
		if err := sqlDB.Close(); err != nil {
			log.Printf("close database: %v", err)
		}
	}()

	redisClient, err := redisstorage.Open(context.Background(), cfg.RedisURL)
	if err != nil {
		log.Fatalf("connect to Redis: %v", err)
	}
	defer func() {
		if err := redisClient.Close(); err != nil {
			log.Printf("close Redis: %v", err)
		}
	}()

	listener, err := net.Listen("tcp", grpcAddress)
	if err != nil {
		log.Fatalf("listen on %s: %v", grpcAddress, err)
	}

	postgresRepository := postgresstorage.NewRepository(db)
	redisRepository := redisstorage.NewRepository(redisClient)
	blogService := blog.NewService(
		postgresRepository,
		postgresRepository,
		redisRepository,
		redisRepository,
	)
	grpcServer := grpcserver.New(blogService)

	go func() {
		log.Printf("gRPC server is listening on %s", grpcAddress)

		if err := grpcServer.Serve(listener); err != nil {
			log.Fatalf("serve gRPC: %v", err)
		}
	}()

	gateway, err := httpserver.NewGateway(
		context.Background(),
		grpcEndpoint,
	)
	if err != nil {
		log.Fatalf("create HTTP gateway: %v", err)
	}

	httpServer := &http.Server{
		Addr:              httpAddress,
		Handler:           gateway,
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("HTTP server is listening on %s", httpAddress)

	if err := httpServer.ListenAndServe(); err != nil {
		log.Fatalf("serve HTTP: %v", err)
	}
}
