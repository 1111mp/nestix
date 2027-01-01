package route

// Validator checks constraints on the fully bound and transformed input.
// Only the top-level DTO is called automatically. Return a route.Error for
// client-facing failures; other errors follow the application's error policy.
type Validator interface {
	Validate() error
}
