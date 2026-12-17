// Package uiapi holds the types of the dashboard API and the JSON schema they
// must satisfy.
//
// The contract is data: ui/contract/api.v1.schema.json and routes.json. The Go
// structs here mirror it so that handlers and backends stay typed, and
// [Validate] checks a document against the schema so that a test fails when
// the two drift apart. The package has no I/O and knows no other package of
// Zaslon.
package uiapi
