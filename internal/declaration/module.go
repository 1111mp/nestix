// Package declaration shares module literals between nestix and appconfig without a cycle.
package declaration

// Module describes the registrations consumed by the generator.
type Module struct {
	// Global makes only Exports visible throughout this application.
	Global      bool
	Imports     []Module
	Providers   []any
	Controllers []any
	Exports     []any
}
