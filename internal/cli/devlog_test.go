package cli

import (
	"fmt"
	"testing"
)

func TestStatusColors(t *testing.T) {
	for code, style := range map[int]int{200: 32, 301: 36, 404: 33, 500: 31} {
		if got := statusText(code, true); got != fmt.Sprintf("\x1b[%dm%d\x1b[0m", style, code) {
			t.Errorf("status %d: %q", code, got)
		}
		if got := statusText(code, false); got != fmt.Sprint(code) {
			t.Errorf("plain status %d: %q", code, got)
		}
	}
}
