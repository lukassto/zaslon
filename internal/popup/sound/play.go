package sound

import (
	"os/exec"
	"regexp"
	"strconv"
	"syscall"
	"time"

	"github.com/lukassto/zaslon/internal/popup/proc"
)

// Handle is a started player process.
type Handle interface {
	// Poll returns the exit code once the player has ended.
	Poll() (code int, ended bool)
	// Wait waits for the end; ended is false (and the player is killed) after the timeout.
	Wait(timeout time.Duration) (code int, ended bool)
	// ElapsedMS is the time from the start until the end was seen, or until now.
	ElapsedMS() int
}

// Player starts a sound.
type Player interface {
	Start(path string, volume float64) (Handle, error)
}

// Afplay plays a file with macOS afplay, in a session of its own so it
// outlives the hook.
type Afplay struct {
	Program string
	Now     func() time.Time
}

// Start implements [Player].
func (a Afplay) Start(path string, volume float64) (Handle, error) {
	cmd := exec.Command(a.Program, "-v", strconv.FormatFloat(volume, 'g', -1, 64), path) //nolint:gosec,noctx // fixed tool, started detached and waited for in a goroutine, sound path from the state directory or configuration
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return nil, err //nolint:wrapcheck // only the kind of failure is reported
	}
	h := &afplayHandle{cmd: cmd, now: a.Now, start: a.Now(), done: make(chan struct{})}
	// A goroutine waits for the player, so the end time is the real end and
	// not the moment somebody looked.
	go func() {
		err := cmd.Wait()
		h.end, h.code = a.Now(), 0
		if err != nil {
			h.code = cmd.ProcessState.ExitCode()
		}
		close(h.done)
	}()
	return h, nil
}

type afplayHandle struct {
	cmd        *exec.Cmd
	now        func() time.Time
	start, end time.Time
	code       int
	done       chan struct{}
}

func (h *afplayHandle) Poll() (int, bool) {
	select {
	case <-h.done:
		return h.code, true
	default:
		return 0, false
	}
}

func (h *afplayHandle) Wait(timeout time.Duration) (int, bool) {
	select {
	case <-h.done:
		return h.code, true
	case <-time.After(timeout):
		_ = h.cmd.Process.Kill()
		return 0, false
	}
}

func (h *afplayHandle) ElapsedMS() int {
	end := h.end
	select {
	case <-h.done:
	default:
		end = h.now()
	}
	return int(end.Sub(h.start).Milliseconds())
}

// Report is the sound part of last-run.json and of doctor. It holds no request text.
type Report struct {
	Attempted        bool     `json:"attempted"`
	Skipped          string   `json:"skipped"`
	SecondsSinceLast *float64 `json:"seconds_since_last"`
	Name             string   `json:"name"`
	Path             string   `json:"path"`
	Volume           float64  `json:"volume"`
	Player           string   `json:"player"`
	StartError       string   `json:"start_error"`
	ExitCode         *int     `json:"exit_code"`
	Ended            bool     `json:"ended"`
	ElapsedMS        *int     `json:"elapsed_ms"`
	SystemOutputVol  *int     `json:"system_output_volume"`
	SystemMuted      *bool    `json:"system_muted"`
}

// Start starts the planned sound. A failure to start is reported, never returned.
func Start(plan Plan, player Player, program string) (Handle, *Report) {
	r := &Report{Attempted: plan.Plays(), Skipped: plan.Skipped, SecondsSinceLast: plan.SinceLast, Name: plan.Name, Path: plan.Path, Volume: plan.Volume, Player: program}
	if !plan.Plays() {
		return nil, r
	}
	h, err := player.Start(plan.Path, plan.Volume)
	if err != nil {
		r.StartError = "start failed"
		return nil, r
	}
	return h, r
}

// Finish fills in how the player ended: waited for (doctor, wait > 0) or as far as seen now (hook).
func Finish(r *Report, h Handle, wait time.Duration) {
	if h == nil {
		return
	}
	var code int
	var ended bool
	if wait > 0 {
		code, ended = h.Wait(wait)
	} else {
		code, ended = h.Poll()
	}
	r.Ended = ended
	if ended {
		ms := h.ElapsedMS()
		r.ExitCode, r.ElapsedMS = &code, &ms
	}
}

var (
	outputVolume = regexp.MustCompile(`output volume:(\d+|missing value)`)
	outputMuted  = regexp.MustCompile(`output muted:(true|false|missing value)`)
)

// ReadSystemVolume fills in the output volume (0 to 100) and the mute state;
// they stay nil when unreadable. "get volume settings" needs no permission.
func ReadSystemVolume(r *Report, run proc.Runner, osascript string, timeout time.Duration) {
	res, err := run([]string{osascript, "-e", "get volume settings"}, timeout)
	if err != nil || res.Code != 0 {
		return
	}
	if m := outputVolume.FindStringSubmatch(res.Stdout); m != nil {
		if v, cerr := strconv.Atoi(m[1]); cerr == nil {
			r.SystemOutputVol = &v
		}
	}
	if m := outputMuted.FindStringSubmatch(res.Stdout); m != nil && m[1] != "missing value" {
		b := m[1] == "true"
		r.SystemMuted = &b
	}
}

// Muted says whether the system would not let the sound be heard.
func (r *Report) Muted() bool {
	return (r.SystemMuted != nil && *r.SystemMuted) || (r.SystemOutputVol != nil && *r.SystemOutputVol == 0)
}
