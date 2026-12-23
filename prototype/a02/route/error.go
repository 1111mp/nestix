package route

// Error carries only information safe to return to the client.
type Error struct {
	Status int
	Code   string
}

func (e *Error) Error() string { return e.Code }
