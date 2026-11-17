package redisstorage

import (
	"context"
	"errors"
	"net"
	"time"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

type loggingHook struct {
	logger *zap.Logger
}

func newLoggingHook(logger *zap.Logger) redis.Hook {
	return &loggingHook{logger: logger}
}

func (hook *loggingHook) DialHook(next redis.DialHook) redis.DialHook {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		return next(ctx, network, addr)
	}
}

func (hook *loggingHook) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, command redis.Cmder) error {
		startedAt := time.Now()
		hook.logger.Info("Redis request started", zap.String("command", command.Name()))

		err := next(ctx, command)
		hook.logFinished(
			"Redis request finished",
			err,
			zap.String("command", command.Name()),
			zap.Duration("duration", time.Since(startedAt)),
		)
		return err
	}
}

func (hook *loggingHook) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return func(ctx context.Context, commands []redis.Cmder) error {
		startedAt := time.Now()
		commandNames := make([]string, 0, len(commands))
		for _, command := range commands {
			commandNames = append(commandNames, command.Name())
		}

		hook.logger.Info(
			"Redis pipeline started",
			zap.Strings("commands", commandNames),
			zap.Int("command_count", len(commands)),
		)

		err := next(ctx, commands)
		hook.logFinished(
			"Redis pipeline finished",
			err,
			zap.Strings("commands", commandNames),
			zap.Int("command_count", len(commands)),
			zap.Duration("duration", time.Since(startedAt)),
		)
		return err
	}
}

func (hook *loggingHook) logFinished(message string, err error, fields ...zap.Field) {
	if err == nil {
		hook.logger.Info(message, fields...)
		return
	}
	if errors.Is(err, redis.Nil) {
		hook.logger.Info(message, append(fields, zap.String("result", "miss"))...)
		return
	}

	hook.logger.Error(message, append(fields, zap.Error(err))...)
}
