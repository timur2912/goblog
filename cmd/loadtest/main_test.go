package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRunLoadTest(t *testing.T) {
	const (
		createCount = 12
		listCount   = 25
	)

	var created atomic.Int64
	var listed atomic.Int64
	var activeCreates atomic.Int64
	var maxActiveCreates atomic.Int64
	var listStartedTooEarly atomic.Bool
	var invalidRequest atomic.Bool

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/metrics":
			writer.WriteHeader(http.StatusOK)
		case "/api/v1/posts":
			if request.Header.Get("X-User-ID") != defaultUserID {
				invalidRequest.Store(true)
				writer.WriteHeader(http.StatusUnauthorized)
				return
			}

			switch request.Method {
			case http.MethodPost:
				active := activeCreates.Add(1)
				setMaximum(&maxActiveCreates, active)
				time.Sleep(10 * time.Millisecond)
				activeCreates.Add(-1)
				created.Add(1)
				writer.WriteHeader(http.StatusOK)
			case http.MethodGet:
				if created.Load() != createCount {
					listStartedTooEarly.Store(true)
				}
				limit, limitErr := strconv.Atoi(request.URL.Query().Get("limit"))
				offset, offsetErr := strconv.Atoi(request.URL.Query().Get("offset"))
				if limitErr != nil || limit < 1 || limit > 100 || offsetErr != nil || offset < 0 || offset > 99 {
					invalidRequest.Store(true)
					writer.WriteHeader(http.StatusBadRequest)
					return
				}
				listed.Add(1)
				writer.WriteHeader(http.StatusOK)
			default:
				writer.WriteHeader(http.StatusMethodNotAllowed)
			}
		default:
			writer.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)

	result, err := runLoadTest(context.Background(), config{
		baseURL:           server.URL,
		userID:            defaultUserID,
		createRequests:    createCount,
		listRequests:      listCount,
		requestTimeout:    time.Second,
		readinessTimeout:  time.Second,
		readinessInterval: time.Millisecond,
		randomSeed:        1,
	})
	require.NoError(t, err)
	require.Equal(t, createCount, result.create.total)
	require.Equal(t, createCount, result.create.successful)
	require.Zero(t, result.create.failed)
	require.Equal(t, listCount, result.list.total)
	require.Equal(t, listCount, result.list.successful)
	require.Zero(t, result.list.failed)
	require.EqualValues(t, createCount, created.Load())
	require.EqualValues(t, listCount, listed.Load())
	require.Greater(t, maxActiveCreates.Load(), int64(1))
	require.False(t, listStartedTooEarly.Load())
	require.False(t, invalidRequest.Load())
}

func TestRunPhaseCountsTimeouts(t *testing.T) {
	stats := runPhase(context.Background(), 4, 10*time.Millisecond, func(ctx context.Context, _ int) error {
		<-ctx.Done()
		return ctx.Err()
	})

	require.Equal(t, 4, stats.total)
	require.Zero(t, stats.successful)
	require.Equal(t, 4, stats.failed)
	require.Equal(t, 4, stats.timedOut)
	require.GreaterOrEqual(t, stats.totalDuration, 40*time.Millisecond)
}

func setMaximum(target *atomic.Int64, value int64) {
	for {
		current := target.Load()
		if value <= current || target.CompareAndSwap(current, value) {
			return
		}
	}
}
