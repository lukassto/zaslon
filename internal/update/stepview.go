package update

import (
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/lukassto/zaslon/internal/steps"
)

// Screen says what the output is. The composition root fills it from the
// terminal, so this package needs no terminal library.
type Screen struct {
	// Rich is true on a colour terminal: symbols, colour, a progress bar and
	// lines that are redrawn in place. Everywhere else the output is plain
	// lines without escape sequences.
	Rich bool
	// Width is the width of the terminal, 0 when unknown.
	Width int
	// Home is the home directory, shown as ~.
	Home string
	// Sleep waits at the end of an update so that the last step can finish its
	// transition. Nil means no waiting.
	Sleep func(time.Duration)
}

// stepTexts are the catalogue keys of one step.
type stepTexts struct {
	label, labelDone, ok, warn, fail, active, activeUnknown, running string
}

// stepText returns the catalogue keys of a kind of step.
func stepText(k StepKind) stepTexts {
	switch k {
	case StepSignature:
		return stepTexts{
			label: "update.step_signature", ok: "update.step_signature_ok", fail: "update.step_signature_fail", running: "update.step_running_verify",
		}
	case StepDownload:
		return stepTexts{
			label: "update.step_download", labelDone: "update.step_download_done", ok: "update.step_download_ok",
			fail: "update.step_download_fail", active: "update.step_download_active", activeUnknown: "update.step_download_active_unknown",
		}
	case StepChecksum:
		return stepTexts{
			label: "update.step_checksum", ok: "update.step_checksum_ok", fail: "update.step_checksum_fail", running: "update.step_running_check",
		}
	case StepAttestation:
		return stepTexts{
			label: "update.step_attestation", ok: "update.step_attestation_ok", warn: "update.step_attestation_warn",
			fail: "update.step_attestation_fail", running: "update.step_running_verify",
		}
	case StepInstall:
		return stepTexts{
			label: "update.step_install", labelDone: "update.step_install_done", ok: "update.step_install_ok",
			fail: "update.step_install_fail", running: "update.step_running_install",
		}
	}
	return stepTexts{}
}

const bytesPerMB = 1e6

// stepView words the steps of an update with the catalogue and shows them with
// the step list of internal/steps. It is the Reporter of the Updater.
type stepView struct {
	*steps.View
	text Messages
}

func newStepView(w io.Writer, text Messages, look steps.Config, clock Clock, scr Screen) *stepView {
	list := make([]steps.Step, 0, len(stepOrder()))
	for _, k := range stepOrder() {
		t := stepText(k)
		s := steps.Step{ID: string(k), Label: text.Text(t.label)}
		if t.labelDone != "" {
			s.DoneLabel = text.Text(t.labelDone)
		}
		if t.running != "" {
			s.Running = text.Text(t.running)
		}
		list = append(list, s)
	}
	v := steps.New(w, look, clock, steps.Screen{Rich: scr.Rich, Sleep: scr.Sleep}, steps.Options{Skipped: text.Text("update.step_skipped")}, list)
	return &stepView{View: v, text: text}
}

// Progress implements Reporter: it shows the bar of the archive download.
func (s *stepView) Progress(done, total int64) {
	if total <= 0 {
		s.SetDetail(s.Dim(s.text.Text(stepText(StepDownload).activeUnknown, "done", formatMB(s.text, done))))
		return
	}
	frac := min(float64(done)/float64(total), 1)
	amount := s.text.Text("update.step_download_amount",
		"done", fmt.Sprintf("%.1f", float64(done)/bytesPerMB), "total", formatMB(s.text, total))
	percent := fmt.Sprintf("%3d", int(frac*100+0.5))
	s.SetDetail(s.Bar(frac) + s.text.Text(stepText(StepDownload).active, "percent", percent) + s.Dim(amount))
}

// Step implements Reporter.
func (s *stepView) Step(st Step) {
	t := stepText(st.Kind)
	status, detail := steps.OK, ""
	switch st.Status {
	case StepWarn:
		status, detail = steps.Warn, s.text.Text(t.warn, "reason", s.text.Text(st.Reason))
	case StepFail:
		status, detail = steps.Fail, s.text.Text(t.fail)
	case StepOK:
		detail = s.text.Text(t.ok, "size", formatMB(s.text, st.Size), "seconds", strconv.FormatFloat(st.Elapsed.Seconds(), 'f', 1, 64), "target", st.Target)
	}
	s.Finish(string(st.Kind), status, detail)
}

// fail ends the running step as failed, with the reason of its kind.
func (s *stepView) fail() {
	if k := StepKind(s.Active()); k != "" {
		s.Fail(s.text.Text(stepText(k).fail))
	}
}

func formatMB(t Messages, n int64) string {
	return t.Text("update.size_mb", "value", fmt.Sprintf("%.1f", float64(n)/bytesPerMB))
}
