package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"runtime"
	"runtime/metrics"
	"syscall"
	"time"

	"github.com/1111mp/nestix"
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func sample(label string) {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	live := []metrics.Sample{{Name: "/gc/heap/live:bytes"}}
	metrics.Read(live)
	var cpu syscall.Rusage
	check(syscall.Getrusage(syscall.RUSAGE_SELF, &cpu))
	check(json.NewEncoder(os.Stdout).Encode(map[string]any{
		"label": label, "time_ns": time.Now().UnixNano(), "total_alloc": mem.TotalAlloc,
		"heap": mem.HeapAlloc, "live": live[0].Value.Uint64(), "gc": mem.NumGC,
		"pause_ns": mem.PauseTotalNs, "goroutines": runtime.NumGoroutine(),
		"cpu_ns": cpu.Utime.Nano() + cpu.Stime.Nano(),
	}))
}

func main() {
	var handler http.Handler
	switch os.Args[1] {
	case "Gin":
		handler = native()
	case "Nestix":
		h, err := nestix.New(AppModule).BenchmarkHandler()
		check(err)
		handler = h
	default:
		panic("expected Gin or Nestix")
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	check(err)
	fmt.Println("http://" + l.Addr().String())
	go func() { check(http.Serve(l, handler)) }()
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		sample(scanner.Text())
	}
	check(scanner.Err())
}
