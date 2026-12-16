// Package window shows a request in the native window: it starts the JXA
// window script with /usr/bin/osascript, reads its one answer line and turns
// it into a result. The request goes in as one JSON argument, never spliced
// into script source. The script prints one line and uses no network.
package window
