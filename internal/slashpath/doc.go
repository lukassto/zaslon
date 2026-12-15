// Package slashpath reads file paths of every platform in one slash form.
//
// A Windows drive path "C:\Users\me\.ssh" becomes "/c/Users/me/.ssh", the shape
// Git Bash uses, and a UNC path "\\host\share\x" becomes "/unc/host/share/x".
// Only a drive letter or a UNC prefix triggers the change, because on Linux and
// macOS a backslash is an ordinary file name character and "a:b" is a plain
// name. The functions are pure and behave the same on every host, so rules and
// tests can use Windows inputs on Linux. [Glob] matches a directory tree against
// a pattern in the same form.
package slashpath
