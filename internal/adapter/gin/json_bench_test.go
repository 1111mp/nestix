package gin

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	g "github.com/gin-gonic/gin"
)

// Compare the same object-only, bounded, single-document contract.
func decoderJSON(c *g.Context, in any) error {
	if c.ContentType() != g.MIMEJSON {
		return &routeJSONError
	}
	reader := http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	// Inspect the first non-space byte without introducing a second read buffer.
	var first [1]byte
	for {
		if _, err := io.ReadFull(reader, first[:]); err != nil {
			return err
		}
		if !bytes.ContainsRune([]byte(" \t\r\n"), rune(first[0])) {
			break
		}
	}
	if first[0] != '{' {
		return &routeJSONError
	}
	dec := json.NewDecoder(io.MultiReader(bytes.NewReader(first[:]), reader))
	if err := dec.Decode(in); err != nil {
		return err
	}
	var extra json.RawMessage
	if err := dec.Decode(&extra); err != io.EOF {
		if err != nil {
			return err
		}
		return &routeJSONError
	}
	return nil
}

var routeJSONError = json.SyntaxError{}

func BenchmarkJSONBody(b *testing.B) {
	for _, size := range []int{32, 4096, 65536} {
		payload := []byte("{\"name\":\"" + strings.Repeat("x", size) + "\"}")
		for _, kind := range []string{"Buffered", "Decoder"} {
			b.Run(kind+"/"+strconv.Itoa(size), func(b *testing.B) {
				reader := bytes.NewReader(payload)
				req := httptest.NewRequest("POST", "/", nil)
				req.Header.Set("Content-Type", "application/json")
				req.ContentLength = int64(len(payload))
				req.Body = io.NopCloser(reader)
				c := &g.Context{Request: req}
				var in struct{ Name string }
				bind := bindJSON
				if kind == "Decoder" {
					bind = decoderJSON
				}
				b.ReportAllocs()
				for b.Loop() {
					reader.Reset(payload)
					in.Name = ""
					if err := bind(c, &in); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
