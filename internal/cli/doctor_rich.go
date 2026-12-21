package cli

import (
	"context"
	"strconv"
	"unicode/utf8"

	"github.com/lukassto/zaslon/internal/doctor"
	"github.com/lukassto/zaslon/internal/steps"
	"github.com/lukassto/zaslon/internal/version"
)

// doctorStatus maps a check outcome to the status of a step line.
func doctorStatus(s doctor.Status) steps.Status {
	switch s {
	case doctor.Warn:
		return steps.Warn
	case doctor.Fail:
		return steps.Fail
	case doctor.OK:
		return steps.OK
	}
	return steps.Fail // an unknown status never looks like a pass
}

// runRich is the colour-terminal look of `zaslon doctor`: the Z mark, then one
// line per check as soon as the check is done, so a slow check, such as the
// self test of the hook, shows what is still to come instead of a blank screen.
// Only a warning or a failure shows its detail and its hint, a check that passed is its title. The lines are not redrawn: the
// checks are quick and nothing animates. The report is the same as for the
// plain text, only the rendering differs.
func (c doctorCmd) runRich(ctx context.Context, checks []doctor.Check, messageIDs bool) doctor.Report {
	sv, err := c.stepView()
	if err != nil {
		return doctor.RunWith(ctx, checks, messageIDs)
	}
	title := c.Msg.Text("cli.setup.header_doctor", "version", version.Version)
	for _, l := range sv.Header(title, c.Msg.Text("cli.doctor.header_detail", "count", strconv.Itoa(len(checks)))) {
		c.line(c.Out, l)
	}
	width := 0
	for _, ck := range checks {
		width = max(width, utf8.RuneCountInString(doctor.Clean(ck.Title)))
	}
	var rep doctor.Report
	for _, ck := range checks {
		e := doctor.RunWith(ctx, []doctor.Check{ck}, messageIDs).Entries[0]
		rep.Entries = append(rep.Entries, e)
		detail := ""
		if e.Status != doctor.OK {
			detail = c.shortHome(doctor.Clean(e.Detail))
		}
		c.line(c.Out, sv.Row(doctorStatus(e.Status), doctor.Clean(e.Title), detail, width))
		if e.Status != doctor.OK && e.Fix != "" {
			c.line(c.Out, sv.Tail(c.shortHome(doctor.Clean(e.Fix)), ""))
		}
	}
	c.line(c.Out, "")
	c.line(c.Out, sv.Tail(doctor.SummaryCompact(rep), ""))
	c.line(c.Out, "")
	return rep
}
