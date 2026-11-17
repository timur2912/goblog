package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	defaultBaseURL = "http://localhost:8080"
	defaultUserID  = "42"

	createRequestCount = 100
	listRequestCount   = 1000
	requestTimeout     = 5 * time.Second
	readinessTimeout   = time.Minute
	readinessInterval  = 500 * time.Millisecond
)

type config struct {
	baseURL           string
	userID            string
	createRequests    int
	listRequests      int
	requestTimeout    time.Duration
	readinessTimeout  time.Duration
	readinessInterval time.Duration
	randomSeed        int64
}

type loadClient struct {
	baseURL    string
	userID     string
	httpClient *http.Client
}

type requestResult struct {
	duration time.Duration
	err      error
	timeout  bool
}

type phaseStats struct {
	total         int
	successful    int
	failed        int
	timedOut      int
	totalDuration time.Duration
}

type loadTestResult struct {
	create phaseStats
	list   phaseStats
}

type pagination struct {
	limit  int
	offset int
}

func main() {
	log.SetFlags(0)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg := defaultConfig()
	_, err := runLoadTest(ctx, cfg)
	if err != nil {
		log.Fatalf("load test failed: %v", err)
	}
}

func defaultConfig() config {
	baseURL := strings.TrimSpace(os.Getenv("BLOG_BASE_URL"))
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	userID := strings.TrimSpace(os.Getenv("BLOG_USER_ID"))
	if userID == "" {
		userID = defaultUserID
	}

	return config{
		baseURL:           baseURL,
		userID:            userID,
		createRequests:    createRequestCount,
		listRequests:      listRequestCount,
		requestTimeout:    requestTimeout,
		readinessTimeout:  readinessTimeout,
		readinessInterval: readinessInterval,
		randomSeed:        time.Now().UnixNano(),
	}
}

func runLoadTest(ctx context.Context, cfg config) (loadTestResult, error) {
	client := &loadClient{
		baseURL:    strings.TrimRight(cfg.baseURL, "/"),
		userID:     cfg.userID,
		httpClient: &http.Client{},
	}

	readyCtx, cancel := context.WithTimeout(ctx, cfg.readinessTimeout)
	err := client.waitUntilReady(readyCtx, cfg.readinessInterval)
	cancel()
	if err != nil {
		return loadTestResult{}, fmt.Errorf("wait for API: %w", err)
	}

	runID := time.Now().UnixNano()
	createStats := runPhase(ctx, cfg.createRequests, cfg.requestTimeout, func(requestCtx context.Context, index int) error {
		return client.createPost(requestCtx, fmt.Sprintf("load-test-post-%d-%d", runID, index))
	})
	logPhase("create_posts", createStats)

	pages := randomPagination(cfg.listRequests, rand.New(rand.NewSource(cfg.randomSeed)))
	listStats := runPhase(ctx, cfg.listRequests, cfg.requestTimeout, func(requestCtx context.Context, index int) error {
		return client.listPosts(requestCtx, pages[index])
	})
	logPhase("list_posts", listStats)

	return loadTestResult{create: createStats, list: listStats}, nil
}

func runPhase(
	ctx context.Context,
	requestCount int,
	timeout time.Duration,
	request func(context.Context, int) error,
) phaseStats {
	start := make(chan struct{})
	results := make(chan requestResult, requestCount)

	var workers sync.WaitGroup
	workers.Add(requestCount)
	for index := 0; index < requestCount; index++ {
		go func(index int) {
			defer workers.Done()
			<-start

			requestCtx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()

			startedAt := time.Now()
			err := request(requestCtx, index)
			results <- requestResult{
				duration: time.Since(startedAt),
				err:      err,
				timeout:  errors.Is(err, context.DeadlineExceeded),
			}
		}(index)
	}

	close(start)
	workers.Wait()
	close(results)

	var stats phaseStats
	for result := range results {
		stats.total++
		stats.totalDuration += result.duration
		if result.err == nil {
			stats.successful++
			continue
		}
		stats.failed++
		if result.timeout {
			stats.timedOut++
		}
	}

	return stats
}

func randomPagination(count int, random *rand.Rand) []pagination {
	pages := make([]pagination, count)
	for index := range pages {
		pages[index] = pagination{
			limit:  random.Intn(100) + 1,
			offset: random.Intn(100),
		}
	}
	return pages
}

func (c *loadClient) waitUntilReady(ctx context.Context, interval time.Duration) error {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		requestCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		req, err := http.NewRequestWithContext(requestCtx, http.MethodGet, c.baseURL+"/metrics", nil)
		if err != nil {
			cancel()
			return err
		}

		response, err := c.httpClient.Do(req)
		if err == nil {
			_, _ = io.Copy(io.Discard, response.Body)
			_ = response.Body.Close()
			if response.StatusCode >= http.StatusOK && response.StatusCode < http.StatusMultipleChoices {
				cancel()
				return nil
			}
		}
		cancel()

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func (c *loadClient) createPost(ctx context.Context, body string) error {
	payload, err := json.Marshal(struct {
		Body string `json:"body"`
	}{Body: body})
	if err != nil {
		return err
	}

	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		c.baseURL+"/api/v1/posts",
		bytes.NewReader(payload),
	)
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	return c.do(request)
}

func (c *loadClient) listPosts(ctx context.Context, page pagination) error {
	endpoint, err := url.Parse(c.baseURL + "/api/v1/posts")
	if err != nil {
		return err
	}
	query := endpoint.Query()
	query.Set("limit", strconv.Itoa(page.limit))
	query.Set("offset", strconv.Itoa(page.offset))
	endpoint.RawQuery = query.Encode()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return err
	}
	return c.do(request)
}

func (c *loadClient) do(request *http.Request) error {
	request.Header.Set("X-User-ID", c.userID)
	response, err := c.httpClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()

	if _, err := io.Copy(io.Discard, response.Body); err != nil {
		return fmt.Errorf("read response: %w", err)
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("unexpected HTTP status: %s", response.Status)
	}
	return nil
}

func logPhase(name string, stats phaseStats) {
	var successPercent float64
	var averageDuration time.Duration
	if stats.total > 0 {
		successPercent = float64(stats.successful) / float64(stats.total) * 100
		averageDuration = stats.totalDuration / time.Duration(stats.total)
	}

	log.Printf(
		"phase=%s total=%d successful=%d failed=%d timeouts=%d success_percent=%.2f%% average_response_time=%s",
		name,
		stats.total,
		stats.successful,
		stats.failed,
		stats.timedOut,
		successPercent,
		averageDuration,
	)
}
