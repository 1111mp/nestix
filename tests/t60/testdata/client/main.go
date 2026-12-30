// Fixed-rate loopback probe. Workers keep their original deadlines even
// when a previous response is late. No scheduled requests are dropped.
package main

import (
	"encoding/json"
	"flag"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
)

func main() {
	rate := flag.Int("rate", 20000, "requests per second")
	seconds := flag.Int("seconds", 4, "measurement window")
	workers := flag.Int("workers", 100, "maximum in flight")
	flag.Parse()
	if *rate < 1 || *seconds < 1 || *workers < 1 || flag.NArg() != 1 {
		panic("invalid fixed-rate settings")
	}
	url := flag.Arg(0)
	method, body, want := "GET", "", "\"Hello world!\""
	if strings.HasSuffix(url, "/echo") {
		method = "POST"
		body = `{"message":"Hello world!"}`
		want = body
	} else if strings.HasSuffix(url, "/users/42") {
		want = `"42"`
	}
	n := *rate * *seconds
	lag, latency, wire := make([]int64, n), make([]int64, n), make([]int64, n)
	failures, late := make([]int, *workers), make([]int, *workers)
	client := http.Client{
		Timeout:       2 * time.Second,
		Transport:     &http.Transport{MaxIdleConnsPerHost: *workers},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	send := func() bool {
		req, err := http.NewRequest(method, url, strings.NewReader(body))
		if err != nil {
			panic(err)
		}
		req.Header.Set("Content-Type", "application/json")
		res, err := client.Do(req)
		if err != nil {
			return false
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		return err == nil && res.StatusCode == 200 && string(data) == want && res.Header.Get("Content-Type") == "application/json; charset=utf-8"
	}
	var group sync.WaitGroup
	window := time.Duration(*seconds) * time.Second
	start := time.Now().Add(10 * time.Millisecond)
	end := start.Add(window)
	for w := range *workers {
		group.Go(func() {
			for i := w; i < n; i += *workers {
				due := start.Add(time.Duration(i) * time.Second / time.Duration(*rate))
				time.Sleep(time.Until(due))
				sent := time.Now()
				ok := send()
				done := time.Now()
				lag[i] = sent.Sub(due).Microseconds()
				latency[i] = done.Sub(due).Microseconds()
				wire[i] = done.Sub(sent).Microseconds()
				if !ok {
					failures[w]++
				} else if done.After(end) {
					late[w]++
				}
			}
		})
	}
	group.Wait()
	elapsed := max(window, time.Since(start))
	bad, over := 0, 0
	for i := range *workers {
		bad += failures[i]
		over += late[i]
	}
	slices.Sort(latency)
	slices.Sort(lag)
	slices.Sort(wire)
	p99 := (n*99 - 1) / 100
	if err := json.NewEncoder(os.Stdout).Encode(map[string]any{
		"count": n, "duration_us": elapsed.Microseconds(), "target": *rate,
		"qps": float64(n-bad) / elapsed.Seconds(), "errors": []int{bad}, "late_success": over,
		"in_window_ratio": float64(n-bad-over) / float64(n),
		"p50_us":          latency[(n*50-1)/100], "p95_us": latency[(n*95-1)/100], "p99_us": latency[p99], "max_us": latency[n-1],
		"lag_p99_us": lag[p99], "wire_p99_us": wire[p99],
	}); err != nil {
		panic(err)
	}
}
