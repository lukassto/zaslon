//go:build !windows

// Uses the rig of app_test.go, which needs a POSIX host.

package popup

import (
	"testing"

	"github.com/lukassto/zaslon/internal/popup/present"
	"github.com/lukassto/zaslon/internal/popup/window"
)

type panicWriter struct{}

func (panicWriter) Write([]byte) (int, error) { panic("boom") }

// notAnsweredRunner gives no click, so the record has something to say on stderr.
type notAnsweredRunner struct{}

func (notAnsweredRunner) Ask(present.Request, int) window.Result { return window.Result{} }

// TestAPanicAfterTheDecisionStillMeansNoAnswer: the log record and the output
// are outside the recover around the decision, so each needs its own proof.
// The rig fails the test when the exit code is not 0.
func TestAPanicAfterTheDecisionStillMeansNoAnswer(t *testing.T) {
	t.Run("in the output", func(t *testing.T) {
		r := newRig(t)
		r.env.Stdout = panicWriter{}
		if out := r.hook("Bash", `{"command":"ls"}`); out != "" {
			t.Errorf("printed %q", out)
		}
	})
	t.Run("in the record, which says on stderr that nothing was answered", func(t *testing.T) {
		r := newRig(t)
		r.env.Runner = notAnsweredRunner{}
		r.env.Stderr = panicWriter{}
		if out := r.hook("Bash", `{"command":"ls"}`); out != "" {
			t.Errorf("printed %q", out)
		}
	})
}
