package grpcserver

import (
	"context"
	"fmt"

	"github.com/grpc-ecosystem/go-grpc-middleware/v2/interceptors/logging"
	"go.uber.org/zap"
)

func interceptorLogger(logger *zap.Logger) logging.Logger {
	return logging.LoggerFunc(func(_ context.Context, level logging.Level, message string, fields ...any) {
		zapFields := make([]zap.Field, 0, len(fields)/2)
		for index := 0; index < len(fields); index += 2 {
			key, ok := fields[index].(string)
			if !ok || index+1 >= len(fields) {
				continue
			}
			zapFields = append(zapFields, zap.Any(key, fields[index+1]))
		}

		entry := logger.WithOptions(zap.AddCallerSkip(1)).With(zapFields...)
		switch level {
		case logging.LevelDebug:
			entry.Debug(message)
		case logging.LevelInfo:
			entry.Info(message)
		case logging.LevelWarn:
			entry.Warn(message)
		case logging.LevelError:
			entry.Error(message)
		default:
			entry.Error(message, zap.String("logging_level", fmt.Sprint(level)))
		}
	})
}
