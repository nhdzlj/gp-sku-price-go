package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Result struct {
	Scenario    string         `json:"scenario"`
	Concurrency int            `json:"concurrency"`
	Total       int64          `json:"total"`
	Success2xx  int64          `json:"success_2xx"`
	Non2xx      int64          `json:"non_2xx"`
	Errors      int64          `json:"errors"`
	DurationSec float64        `json:"duration_sec"`
	RPS         float64        `json:"rps"`
	AvgMs       float64        `json:"avg_ms"`
	P50Ms       float64        `json:"p50_ms"`
	P95Ms       float64        `json:"p95_ms"`
	P99Ms       float64        `json:"p99_ms"`
	MaxMs       float64        `json:"max_ms"`
	StatusDist  map[int]int64  `json:"status_dist"`
}

func percentile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	idx := int(float64(len(sorted)-1) * p)
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}

func main() {
	baseURL := flag.String("base-url", "http://127.0.0.1:80", "Target base URL")
	token := flag.String("token", "", "Bearer JWT token")
	concurrency := flag.Int("concurrency", 50, "Number of concurrent workers")
	requests := flag.Int("requests", 3000, "Total requests")
	scenario := flag.String("scenario", "health", "Scenario: health | auth_me | catalog | query_cached")
	payloadFile := flag.String("payload", "", "Optional JSON body for query_cached")
	pkg := flag.String("pkg", "com.gaijingames.wtm", "Package name for query_cached")
	sku := flag.String("sku", "platinum_pack_10", "Comma-separated SKU IDs for query_cached")
	countries := flag.String("countries", "US", "Comma-separated countries for query_cached")
	flag.Parse()

	base := strings.TrimRight(*baseURL, "/")
	method := http.MethodGet
	endpoint := base + "/api/health"
	var bodyBytes []byte

	switch *scenario {
	case "health":
		method = http.MethodGet
		endpoint = base + "/api/health"
	case "auth_me":
		method = http.MethodGet
		endpoint = base + "/api/auth/me"
	case "catalog":
		method = http.MethodGet
		endpoint = base + "/api/catalog"
	case "query_cached":
		method = http.MethodPost
		endpoint = base + "/api/query"
		if *payloadFile != "" {
			b, err := os.ReadFile(*payloadFile)
			if err != nil {
				fmt.Fprintf(os.Stderr, "read payload failed: %v\n", err)
				os.Exit(1)
			}
			bodyBytes = b
		} else {
			payload := map[string]any{
				"package_name":  *pkg,
				"sku_ids":       strings.Split(*sku, ","),
				"product_type":  "INAPP",
				"countries":     strings.Split(*countries, ","),
				"force_refresh": false,
			}
			bodyBytes, _ = json.Marshal(payload)
		}
	default:
		fmt.Fprintf(os.Stderr, "unknown scenario: %s\n", *scenario)
		os.Exit(1)
	}

	tr := &http.Transport{
		MaxIdleConns:        *concurrency * 2,
		MaxIdleConnsPerHost: *concurrency * 2,
		IdleConnTimeout:     60 * time.Second,
	}
	client := &http.Client{Transport: tr, Timeout: 30 * time.Second}

	var idx int64
	var ok2xx, non2xx, errCnt int64
	latencies := make([]float64, *requests)
	statusDist := make(map[int]int64)
	var statusMu sync.Mutex

	start := time.Now()
	var wg sync.WaitGroup
	for w := 0; w < *concurrency; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				i := int(atomic.AddInt64(&idx, 1) - 1)
				if i >= *requests {
					return
				}
				var bodyReader io.Reader
				if len(bodyBytes) > 0 {
					bodyReader = bytes.NewReader(bodyBytes)
				}
				req, err := http.NewRequest(method, endpoint, bodyReader)
				if err != nil {
					atomic.AddInt64(&errCnt, 1)
					continue
				}
				if *token != "" {
					req.Header.Set("Authorization", "Bearer "+*token)
				}
				if len(bodyBytes) > 0 {
					req.Header.Set("Content-Type", "application/json")
				}
				t0 := time.Now()
				resp, err := client.Do(req)
				latMs := float64(time.Since(t0).Microseconds()) / 1000.0
				latencies[i] = latMs
				if err != nil {
					atomic.AddInt64(&errCnt, 1)
					continue
				}
				_, _ = io.Copy(io.Discard, resp.Body)
				resp.Body.Close()

				statusMu.Lock()
				statusDist[resp.StatusCode]++
				statusMu.Unlock()

				if resp.StatusCode >= 200 && resp.StatusCode < 300 {
					atomic.AddInt64(&ok2xx, 1)
				} else {
					atomic.AddInt64(&non2xx, 1)
				}
			}
		}()
	}
	wg.Wait()
	dur := time.Since(start).Seconds()

	valid := make([]float64, 0, *requests)
	var sum float64
	for _, l := range latencies {
		if l > 0 {
			valid = append(valid, l)
			sum += l
		}
	}
	sort.Float64s(valid)
	avg := 0.0
	if len(valid) > 0 {
		avg = sum / float64(len(valid))
	}
	maxV := 0.0
	if len(valid) > 0 {
		maxV = valid[len(valid)-1]
	}

	res := Result{
		Scenario:    *scenario,
		Concurrency: *concurrency,
		Total:       int64(*requests),
		Success2xx:  ok2xx,
		Non2xx:      non2xx,
		Errors:      errCnt,
		DurationSec: dur,
		RPS:         float64(*requests) / dur,
		AvgMs:       avg,
		P50Ms:       percentile(valid, 0.50),
		P95Ms:       percentile(valid, 0.95),
		P99Ms:       percentile(valid, 0.99),
		MaxMs:       maxV,
		StatusDist:  statusDist,
	}
	out, _ := json.MarshalIndent(res, "", "  ")
	fmt.Println(string(out))
}
