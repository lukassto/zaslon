// Package longopts answers which long options a command line spelling may
// stand for. Many tools accept an unambiguous abbreviation of a long option
// (git push --forc, rm --recurs), so a rule that only reads the full spelling
// is bypassed by a shorter one. The package expands such a spelling to every
// option of the tool it is a prefix of; the callers then judge the command as
// if it carried all of them.
//
// Which tools abbreviate, and the long options of those that do, are data in
// the data directory (tools.yml and one table file per tool), each with the
// evidence it was taken from.
package longopts
