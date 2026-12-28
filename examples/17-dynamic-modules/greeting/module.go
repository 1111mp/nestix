package greeting

import "github.com/1111mp/nestix"

type Options struct{ Prefix string }
type Client struct{ prefix string }

func newClient(o Options) *Client          { return &Client{prefix: o.Prefix} }
func (c *Client) Hello(name string) string { return c.prefix + ", " + name + "!" }

func ForRoot(o Options) nestix.Module {
	return nestix.Module{
		Global:    true,
		Providers: []any{nestix.Value(o), newClient},
		Exports:   []any{nestix.Export[*Client]()},
	}
}

func ForRootAsync[T any](factory func(T) (Options, error)) nestix.Module {
	return nestix.Module{
		Global:    true,
		Providers: []any{factory, newClient},
		Exports:   []any{nestix.Export[*Client]()},
	}
}
