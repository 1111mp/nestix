package compiler

import (
	"fmt"
	"slices"
)

type scopePlan struct {
	order   []*Constructor
	request map[*Constructor]bool
	inputs  map[*Constructor][]*Constructor
}

// Generated slots represent instance identity. Give each consumer a private
// transient subtree, reusing a slot for repeated parameters of that consumer.
// Never mutate the graph: incremental rendering can reuse its constructors.
func planScopes(order []*Constructor, bindings map[*Constructor][]*Constructor) (scopePlan, error) {
	p := scopePlan{request: map[*Constructor]bool{}, inputs: map[*Constructor][]*Constructor{}}
	for _, c := range order {
		p.request[c] = c.request
		for _, dep := range c.Inputs {
			p.request[c] = p.request[c] || p.request[dep]
		}
	}
	var emit func(*Constructor) error
	emit = func(c *Constructor) error {
		inputs := c.Inputs
		var copies map[*Constructor]*Constructor
		for i, dep := range c.Inputs {
			if !dep.transient {
				continue
			}
			if copies == nil {
				copies = map[*Constructor]*Constructor{}
				inputs = slices.Clone(inputs)
			}
			if copies[dep] == nil {
				clone := *dep
				copies[dep] = &clone
				p.request[&clone] = p.request[c]
				if err := emit(&clone); err != nil {
					return err
				}
			}
			inputs[i] = copies[dep]
		}
		p.inputs[c] = inputs
		p.order = append(p.order, c)
		if len(p.order) > len(order)+65536 {
			return fmt.Errorf("%s: transient dependency expansion too large", c.Pos)
		}
		return nil
	}
	for _, c := range order {
		if c.transient {
			continue
		}
		for _, b := range bindings[c] {
			if b.transient {
				return p, fmt.Errorf("%s: transient HTTP component requires a consuming constructor; use RequestScoped for a route component", b.Pos)
			}
		}
		if err := emit(c); err != nil {
			return p, err
		}
	}
	return p, nil
}
