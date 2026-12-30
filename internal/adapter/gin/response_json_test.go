package gin

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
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

func BenchmarkMarshalResponse(b *testing.B) {
	for _, tc := range []struct {
		name  string
		value any
	}{
		{"Plain", "Hello world!"},
		{"Escaped", strings.Repeat("a", 63) + "&"},
		{"UTF8", "你好，世界"},
		{"Long", strings.Repeat("x", 1024)},
		{"Struct", struct{ Message string }{"Hello world!"}},
	} {
		b.Run(tc.name+"/Standard", func(b *testing.B) {
			for b.Loop() {
				_, _ = json.Marshal(tc.value)
			}
		})
		b.Run(tc.name+"/Candidate", func(b *testing.B) {
			for b.Loop() {
				_, _ = marshalResponse(tc.value)
			}
		})
	}
}
