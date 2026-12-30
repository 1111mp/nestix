package nestix

import (
	"bytes"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
)

func TestOverrideBeforeConstruction(t *testing.T) {
	calls := 0
	var got io.Reader
	old := assembly
	defer func() { assembly = old }()
	assembly = []NodeV1{
		{Label: "storage.NewRepo", New: func() (*bytes.Buffer, error) {
			calls++
			return bytes.NewBufferString("real"), nil
		}},
		{Label: "orders.NewService", New: func(r io.Reader) int { got = r; return 1 }, Inputs: []int{0}},
	}
	fake := strings.NewReader("fake")
	if _, err := New(Module{}).TestHandler(OverrideProvider[*bytes.Buffer](fake)); err != nil {
		t.Fatal(err)
	}
	if calls != 0 || got != fake {
		t.Fatalf("override: constructor calls=%d, got %T", calls, got)
	}
	// Listen runs all real constructors before attempting to bind.
	var addr *net.AddrError
	if err := New(Module{}).Listen("invalid"); !errors.As(err, &addr) {
		t.Fatal(err)
	}
	if calls != 1 || got.(*bytes.Buffer).String() != "real" {
		t.Fatalf("original: constructor calls=%d, got %T", calls, got)
	}
}

func TestInvalidOverride(t *testing.T) {
	repo := NodeV1{Label: "repo", New: func() *bytes.Buffer { return nil }}
	scoped := repo
	scoped.Request = true
	direct := NodeV1{Label: "direct", New: func(*bytes.Buffer) int { return 1 }, Inputs: []int{0}}
	fake := OverrideProvider[*bytes.Buffer](strings.NewReader("fake"))
	for _, tc := range []struct {
		nodes     []NodeV1
		overrides []ProviderOverride
		want      string
	}{
		{[]NodeV1{repo}, []ProviderOverride{OverrideProvider[io.Reader](nil)}, "no provider"},
		{[]NodeV1{repo}, []ProviderOverride{OverrideProvider[*bytes.Buffer]((*bytes.Buffer)(nil))}, "nil override"},
		{[]NodeV1{repo, repo}, []ProviderOverride{fake}, "ambiguous"},
		{[]NodeV1{scoped}, []ProviderOverride{fake}, "request-scoped"},
		{[]NodeV1{repo, direct}, []ProviderOverride{fake}, "direct requires"},
		{[]NodeV1{repo}, []ProviderOverride{OverrideProvider[*bytes.Buffer](&bytes.Buffer{}), fake}, "duplicate"},
	} {
		if _, err := replaceProviders(tc.nodes, tc.overrides); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("want %q, got %v", tc.want, err)
		}
	}
}
