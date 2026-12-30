package main

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"

	"github.com/1111mp/nestix"
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}
func main() {
	h, err := nestix.New(AppModule).BenchmarkHandler()
	check(err)
	hosts := map[string]string{}
	for name, handler := range map[string]http.Handler{"Gin": native(), "Nestix": h} {
		l, err := net.Listen("tcp4", "127.0.0.1:0")
		check(err)
		defer l.Close()
		hosts[name] = "http://" + l.Addr().String()
		go http.Serve(l, handler)
	}
	const body = `{"message":"Hello world!"}`
	for _, tc := range []struct{ path, want string }{{"/", `"Hello world!"`}, {"/users/42", `"42"`}, {"/echo", body}} {
		for round := 1; round <= 3; round++ {
			for i := 0; i < 2; i++ {
				name := []string{"Gin", "Nestix"}[(round-1+i)%2]
				url := hosts[name] + tc.path
				var resp *http.Response
				args := []string{"-t4", "-c100"}
				if tc.path == "/echo" {
					resp, err = http.Post(url, "application/json", strings.NewReader(body))
					args = append(args, "-s", "echo.lua")
				} else {
					resp, err = http.Get(url)
				}
				check(err)
				data, err := io.ReadAll(resp.Body)
				resp.Body.Close()
				check(err)
				if resp.StatusCode != 200 || string(data) != tc.want || resp.Header.Get("Content-Type") != "application/json; charset=utf-8" {
					panic(fmt.Sprintf("%s %s %d %s", name, url, resp.StatusCode, data))
				}
				for _, duration := range []string{"3s", "8s"} {
					fmt.Printf("round=%d path=%s name=%s duration=%s\n", round, tc.path, name, duration)
					cmd := exec.Command("wrk", append(args, "-d"+duration, url)...)
					cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
					check(cmd.Run())
				}
			}
		}
	}
}
