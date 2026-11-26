package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

type config struct {
	baseURL   string
	conns     int
	requests  int
	mode      string
	model     string
	priority  int
	timeout   time.Duration
	keepAlive bool
}

type jobResponse struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

type workerStats struct {
	codes        map[int]int
	transportErr int
	unexpected   int
	latencies    []time.Duration
}

type summary struct {
	codes        map[int]int
	transportErr int
	unexpected   int
	latencies    []time.Duration
}

func main() {
	cfg := parseFlags()
	if err := run(cfg); err != nil {
		fmt.Fprintln(os.Stderr, "loadgen:", err)
		os.Exit(1)
	}
}

func parseFlags() config {
	var cfg config
	flag.StringVar(&cfg.baseURL, "url", "http://localhost:8080", "base URL of the service")
	flag.IntVar(&cfg.conns, "conns", 50, "number of concurrent clients")
	flag.IntVar(&cfg.requests, "requests", 1000, "total number of requests/iterations")
	flag.StringVar(&cfg.mode, "mode", "lifecycle", "create or lifecycle")
	flag.StringVar(&cfg.model, "model", "loadtest", "job model")
	flag.IntVar(&cfg.priority, "priority", 5, "job priority (0..10)")
	flag.DurationVar(&cfg.timeout, "timeout", 5*time.Second, "per-request timeout")
	flag.BoolVar(&cfg.keepAlive, "keepalive", true, "reuse HTTP connections")
	flag.Parse()
	cfg.baseURL = strings.TrimRight(cfg.baseURL, "/")
	return cfg
}

func (c config) validate() error {
	switch {
	case c.baseURL == "":
		return errors.New("url is required")
	case c.conns <= 0:
		return errors.New("conns must be greater than 0")
	case c.requests <= 0:
		return errors.New("requests must be greater than 0")
	case c.mode != "create" && c.mode != "lifecycle":
		return errors.New("mode must be create or lifecycle")
	case c.priority < 0 || c.priority > 10:
		return errors.New("priority must be between 0 and 10")
	case c.timeout <= 0:
		return errors.New("timeout must be greater than 0")
	}
	return nil
}

func run(cfg config) error {
	if err := cfg.validate(); err != nil {
		return err
	}

	transport := &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		MaxIdleConns:        cfg.conns * 2,
		MaxIdleConnsPerHost: cfg.conns,
		MaxConnsPerHost:     cfg.conns,
		IdleConnTimeout:     30 * time.Second,
		DisableKeepAlives:   !cfg.keepAlive,
	}
	client := &http.Client{Transport: transport, Timeout: cfg.timeout}
	defer transport.CloseIdleConnections()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	results := make([]workerStats, cfg.conns)
	var next int64
	var wg sync.WaitGroup
	start := time.Now()

	for i := 0; i < cfg.conns; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			local := workerStats{codes: make(map[int]int)}
			for {
				n := atomic.AddInt64(&next, 1)
				if n > int64(cfg.requests) {
					break
				}
				select {
				case <-ctx.Done():
					results[idx] = local
					return
				default:
				}
				doIteration(ctx, client, cfg, int(n), &local)
			}
			results[idx] = local
		}(i)
	}

	wg.Wait()
	elapsed := time.Since(start)

	merged := merge(results)
	printSummary(os.Stdout, merged, elapsed, cfg)

	if merged.transportErr > 0 || merged.unexpected > 0 {
		return fmt.Errorf("failures: transport=%d unexpected=%d", merged.transportErr, merged.unexpected)
	}
	return nil
}

func doIteration(ctx context.Context, client *http.Client, cfg config, n int, s *workerStats) {
	body, _ := json.Marshal(map[string]any{
		"model":    cfg.model,
		"payload":  map[string]any{"seq": n},
		"priority": cfg.priority,
	})

	code, latency, id, err := doJSON(ctx, client, http.MethodPost, cfg.baseURL+"/v1/jobs", body)
	if err != nil {
		s.transportErr++
		return
	}
	s.record(code, latency)
	if code != http.StatusCreated || id == "" {
		s.unexpected++
		return
	}

	if cfg.mode != "lifecycle" {
		return
	}

	code, latency, _, err = doJSON(ctx, client, http.MethodGet, cfg.baseURL+"/v1/jobs/"+id, nil)
	if err != nil {
		s.transportErr++
		return
	}
	s.record(code, latency)
	if code != http.StatusOK {
		s.unexpected++
		return
	}

	code, latency, _, err = doJSON(ctx, client, http.MethodPost, cfg.baseURL+"/v1/jobs/"+id+"/cancel", nil)
	if err != nil {
		s.transportErr++
		return
	}
	s.record(code, latency)
	if code != http.StatusOK && code != http.StatusAccepted {
		s.unexpected++
	}
}

func doJSON(ctx context.Context, client *http.Client, method, url string, body []byte) (int, time.Duration, string, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}

	req, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return 0, 0, "", err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	start := time.Now()
	resp, err := client.Do(req)
	latency := time.Since(start)
	if err != nil {
		return 0, latency, "", err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return resp.StatusCode, latency, "", err
	}

	var id string
	if resp.StatusCode == http.StatusCreated {
		var job jobResponse
		if err := json.Unmarshal(data, &job); err != nil {
			return resp.StatusCode, latency, "", err
		}
		id = job.ID
	}

	return resp.StatusCode, latency, id, nil
}

func (s *workerStats) record(code int, latency time.Duration) {
	s.codes[code]++
	s.latencies = append(s.latencies, latency)
}

func merge(results []workerStats) summary {
	s := summary{codes: make(map[int]int)}
	for _, r := range results {
		for code, count := range r.codes {
			s.codes[code] += count
		}
		s.transportErr += r.transportErr
		s.unexpected += r.unexpected
		s.latencies = append(s.latencies, r.latencies...)
	}
	sort.Slice(s.latencies, func(i, j int) bool { return s.latencies[i] < s.latencies[j] })
	return s
}

func printSummary(w io.Writer, s summary, elapsed time.Duration, cfg config) {
	total := s.transportErr
	for _, count := range s.codes {
		total += count
	}

	fmt.Fprintf(w, "url:                 %s\n", cfg.baseURL)
	fmt.Fprintf(w, "mode:                %s\n", cfg.mode)
	fmt.Fprintf(w, "concurrency:         %d\n", cfg.conns)
	fmt.Fprintf(w, "requests:            %d\n", total)
	fmt.Fprintf(w, "elapsed:             %s\n", elapsed.Round(time.Millisecond))
	if elapsed > 0 {
		fmt.Fprintf(w, "rps:                 %.1f\n", float64(total)/elapsed.Seconds())
	}
	fmt.Fprintf(w, "transport errors:    %d\n", s.transportErr)
	fmt.Fprintf(w, "unexpected responses:%d\n", s.unexpected)

	fmt.Fprintln(w, "status codes:")
	codes := make([]int, 0, len(s.codes))
	for code := range s.codes {
		codes = append(codes, code)
	}
	sort.Ints(codes)
	for _, code := range codes {
		fmt.Fprintf(w, "  %d: %d\n", code, s.codes[code])
	}

	if len(s.latencies) > 0 {
		fmt.Fprintf(w, "latency: min=%s avg=%s p50=%s p95=%s p99=%s max=%s\n",
			s.latencies[0].Round(time.Microsecond),
			average(s.latencies).Round(time.Microsecond),
			percentile(s.latencies, 50).Round(time.Microsecond),
			percentile(s.latencies, 95).Round(time.Microsecond),
			percentile(s.latencies, 99).Round(time.Microsecond),
			s.latencies[len(s.latencies)-1].Round(time.Microsecond),
		)
	}
}

func average(values []time.Duration) time.Duration {
	if len(values) == 0 {
		return 0
	}
	var sum time.Duration
	for _, v := range values {
		sum += v
	}
	return sum / time.Duration(len(values))
}

func percentile(sorted []time.Duration, p float64) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	idx := int(math.Ceil(p/100*float64(len(sorted)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}
