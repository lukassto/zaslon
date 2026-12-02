// Package blast measures how much a risky call would touch, so the prompt can
// say "214 files, 12 MB" instead of an adjective.
//
// It runs only for an ask or deny of a rule that names a kind, under a hard
// time budget and an entry cap, and it never reads file contents. Every
// failure is an error: the caller drops the line, and the verdict never
// depends on it. The file system and git are injected interfaces, so tests
// run on fakes and the package has no network code.
package blast
