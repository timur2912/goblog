package httpserver

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	blogv1 "goblog/gen/go/blog/v1"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func NewGateway(
	ctx context.Context,
	grpcEndpoint string,
	metricsHandler http.Handler,
) (http.Handler, error) {
	gateway := runtime.NewServeMux(
		runtime.WithIncomingHeaderMatcher(incomingHeaderMatcher),
	)

	dialOptions := []grpc.DialOption{
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	}

	err := blogv1.RegisterBlogServiceHandlerFromEndpoint(
		ctx,
		gateway,
		grpcEndpoint,
		dialOptions,
	)
	if err != nil {
		return nil, fmt.Errorf("register blog gateway: %w", err)
	}

	return newRouter(gateway, metricsHandler), nil
}

func incomingHeaderMatcher(header string) (string, bool) {
	if strings.EqualFold(header, "X-User-ID") {
		return "x-user-id", true
	}

	return runtime.DefaultHeaderMatcher(header)
}
