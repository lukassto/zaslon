//go:build windows

package main

// ttyBinding is empty on Windows: there is no controlling terminal to bind a
// grace window to, so every command asks again.
func ttyBinding() string { return "" }
