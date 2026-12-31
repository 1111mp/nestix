package gin

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/1111mp/nestix/route"
	"github.com/gin-gonic/gin"
)

type customJSONResponseString string

func (customJSONResponseString) MarshalJSON() ([]byte, error) { return []byte("42"), nil }

func TestMarshalResponse(t *testing.T) {
	cases := []any{"", "Hello world!", strings.Repeat("a", 64), strings.Repeat("b", 65), "中文\u2028\u2029", customJSONResponseString("hello"), json.RawMessage("!"), nil, 42}
	for i := 0; i < 256; i++ {
		cases = append(cases, "before"+string([]byte{byte(i)})+"after")
	}
	for _, v := range cases {
		want, e := json.Marshal(v)
		got, err := marshalResponse(v)
		if (err == nil) != (e == nil) || !bytes.Equal(got, want) {
			t.Fatalf("%#v: got %q, %v; want %q, %v", v, got, err, want, e)
		}
	}
}

func TestJSONResponseHeaders(t *testing.T) {
	for _, contentType := range []string{"", "application/vnd.api+json"} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		h := c.Writer.Header()
		h.Set("Content-Length", "99")
		if contentType != "" {
			h.Set("Content-Type", contentType)
		} else {
			contentType = "application/json; charset=utf-8"
		}
		writeSuccess(c, route.Response{}, "ok")
		h.Add("Content-Type", "another")
		if h.Get("Content-Type") != contentType || h.Get("Content-Length") != "4" {
			t.Fatalf("unexpected response headers: %v", h)
		}
	}
}
