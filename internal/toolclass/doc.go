// Package toolclass holds the classification of a tool that tools.yml does not
// list. A person who keeps allowing such a tool can classify it as a command
// tool, a file tool, a URL tool or a tool without input of its own. The guard
// then judges its calls as the stand-in tool of the class, by the same rules,
// so a classification never turns an ask into a plain allow.
//
// The class of a call is read from the keys of its input, see [Infer]. A call
// whose input no longer fits the classification asks again. The file is guard
// state with its own format version: a binary that does not know the file
// ignores it and keeps asking, which is the strict side.
//
// The package reads and writes files through a small interface and takes the
// time from its caller. It has no network code.
package toolclass
