// Package steps shows a list of steps on a terminal: every step is listed at
// once, the running one spins, a finished one turns into a check mark, and a
// failed one into a cross. Without a colour terminal it writes one plain line
// per finished step.
//
// The package knows no command. The caller passes the steps with their
// wording, and the writer, the clock and the terminal facts are injected, so
// the package has no globals and needs no terminal library. The shapes, the
// symbols, the timings and the escape sequences are data in defaults.yml.
package steps
