package main

import (
	"context"
	"log"
	"net"
	"net/http"
	"time"

	"goblog/internal/blog"
	grpcserver "goblog/internal/transport/grpc"
	httpserver "goblog/internal/transport/http"
)

const (
	grpcAddress  = ":50051"
	grpcEndpoint = "localhost:50051"
	httpAddress  = ":8080"
)

func main() {
	listener, err := net.Listen("tcp", grpcAddress)
	if err != nil {
		log.Fatalf("listen on %s: %v", grpcAddress, err)
	}

	blogService := blog.NewService()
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
