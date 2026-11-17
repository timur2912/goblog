package metrics

import (
	grpcprom "github.com/grpc-ecosystem/go-grpc-middleware/providers/prometheus"
	"github.com/prometheus/client_golang/prometheus"
)

type Metrics struct {
	GRPCServer              *grpcprom.ServerMetrics
	RedisLikesFetchDuration prometheus.Observer
}

func New(registerer prometheus.Registerer) *Metrics {
	grpcServer := grpcprom.NewServerMetrics(
		grpcprom.WithServerHandlingTimeHistogram(),
	)

	// Для измерения времени получения лайков из Redis используем Histogram.
	// Она группирует длительность запросов по диапазонам и помогает понять, сколько запросов выполняется быстро, а сколько медленно.
	// Counter и Gauge здесь не подходят, потому что не показывают распределение времени выполнения.
	// Histogram удобнее Summary, если метрики собираются с нескольких экземпляров приложения.
	redisLikesFetchDuration := prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "redis_likes_fetch_duration_seconds",
		Help:    "Time spent fetching like statistics from Redis.",
		Buckets: prometheus.ExponentialBuckets(0.0005, 2, 12),
	})

	registerer.MustRegister(grpcServer, redisLikesFetchDuration)

	return &Metrics{
		GRPCServer:              grpcServer,
		RedisLikesFetchDuration: redisLikesFetchDuration,
	}
}
