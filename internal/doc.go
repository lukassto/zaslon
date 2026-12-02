// Package internal holds the packages of Zaslon. The layers and who may import
// whom are data in internal/archtest/data/layers.yml, and docs/explanation/architecture.md
// describes them. The main packages:
//
//	hook     host adapter: parse hook input, write the decision JSON
//	shell    bash parsing to an AST and static resolution (mvdan.cc/sh)
//	policy   rule model, layering, strictest wins, explain output
//	secrets  credential path catalogue and the redactor
//	taint    per-session trust state and capability gating
//	audit    hash-chained JSONL log
//	cli      the commands, one small struct each
package internal
