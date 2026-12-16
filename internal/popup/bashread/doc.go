// Package bashread reads a Bash command the way the popup needs to: where its
// "# reason:" comment is, which steps it has, what the most dangerous step is
// and which narrow "shape" a time permission may cover. It never executes or
// trusts the command.
package bashread
