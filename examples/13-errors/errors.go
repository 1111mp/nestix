package main

import (
	"errors"

	"github.com/1111mp/nestix/route"
)

var missing = errors.New("guest missing")

func mapError(err error) *route.Error {
	if errors.Is(err, missing) {
		return &route.Error{Status: 404, Code: "GUEST_NOT_FOUND"}
	}
	return nil
}
