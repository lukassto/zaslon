package app

import (
	"strconv"
	"strings"
	"time"
)

// groupDigits writes n with a comma between thousands, such as 1,903.
func groupDigits(n int) string {
	s := strconv.Itoa(n)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	lead := len(s) % 3
	if lead > 0 {
		b.WriteString(s[:lead])
	}
	for i := lead; i < len(s); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

// number writes n with digit grouping, as a lower bound when a cap stopped the count.
func (b *Blast) number(n int, atLeast bool) string {
	if atLeast {
		return b.msg.Text("blast.at_least", "count", groupDigits(n))
	}
	return groupDigits(n)
}

func (b *Blast) noun(n int) string {
	if n == 1 {
		return b.msg.Text("blast.noun.file")
	}
	return b.msg.Text("blast.noun.files")
}

func (b *Blast) commitNoun(n int) string {
	if n == 1 {
		return b.msg.Text("blast.noun.commit")
	}
	return b.msg.Text("blast.noun.commits")
}

// targetMore names the first target and how many others the command has.
func (b *Blast) targetMore(target string, others int) string {
	if others <= 0 {
		return target
	}
	return b.msg.Text("blast.more", "target", target, "count", groupDigits(others))
}

// size writes bytes with the largest unit that keeps the number at 1 or more.
// The unit names come from the catalog, space separated, smallest first.
func (b *Blast) size(n int64) string {
	units := strings.Fields(b.msg.Text("blast.units"))
	const step = 1024
	v := float64(n)
	i := 0
	for v >= step && i < len(units)-1 {
		v /= step
		i++
	}
	num := strconv.FormatFloat(v, 'f', 0, 64)
	if i > 0 && v < 10 {
		num = strconv.FormatFloat(v, 'f', 1, 64)
	}
	return num + " " + units[i]
}

// age writes how long ago a file changed, rounded down to one unit.
func (b *Blast) age(d time.Duration) string {
	switch {
	case d < time.Minute:
		return b.msg.Text("blast.age.now")
	case d < time.Hour:
		return b.ago(int(d/time.Minute), "minute")
	case d < 24*time.Hour:
		return b.ago(int(d/time.Hour), "hour")
	}
	return b.ago(int(d/(24*time.Hour)), "day")
}

func (b *Blast) ago(n int, unit string) string {
	key := "blast.age." + unit + ".other"
	if n == 1 {
		key = "blast.age." + unit + ".one"
	}
	return b.msg.Text(key, "count", strconv.Itoa(n))
}
