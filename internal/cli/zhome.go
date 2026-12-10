package cli

import (
	"errors"

	"github.com/lukassto/zaslon/internal/messages"
	"github.com/lukassto/zaslon/internal/zhome"
)

// homeRefused is the error of a ZASLON_HOME that did not pass validation. It
// carries the wording, so that every command and the hook answer the same way
// and none falls back to the default locations.
type homeRefused struct {
	msg messages.Messages
	err error
}

// homeReasonKeys maps the code of a refusal to its catalogue text. The keys
// are written out, so the catalogue test sees that each one is used.
var homeReasonKeys = map[string]string{
	zhome.CodeRelative: "cli.home.reason.relative",
	zhome.CodeDotDot:   "cli.home.reason.dotdot",
	zhome.CodeMissing:  "cli.home.reason.missing",
	zhome.CodeNotDir:   "cli.home.reason.not_dir",
	zhome.CodeLink:     "cli.home.reason.link",
	zhome.CodeOwner:    "cli.home.reason.owner",
	zhome.CodeWritable: "cli.home.reason.writable",
	zhome.CodeUnknown:  "cli.home.reason.unknown",
	zhome.CodeStat:     "cli.home.reason.stat",
}

func (e *homeRefused) Error() string {
	code, value := zhome.CodeStat, ""
	var ze *zhome.Error
	if errors.As(e.err, &ze) {
		code, value = ze.Code, ze.Value
	}
	key, ok := homeReasonKeys[code]
	if !ok {
		key = homeReasonKeys[zhome.CodeStat]
	}
	return e.msg.Text("cli.home.refused", "reason", e.msg.Text(key, "path", value))
}

func (e *homeRefused) Unwrap() error { return e.err }
