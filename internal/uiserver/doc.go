// Package uiserver is the local web server of the dashboard.
//
// It is the only package of Zaslon that listens on a socket. It binds
// 127.0.0.1, checks the peer, the Host and the Origin of every request, trades
// a one-use launch ticket for a session cookie and a session key, requires
// that key as a header on every API request and serves the embedded front end
// under a strict content security policy. What the pages show and change comes from the injected
// [uiapi.Reads] and [uiapi.Writes], so the package holds no policy logic.
//
// The hook binary never links this package: archtest keeps it out of
// cmd/zaslon and off the hook path.
package uiserver
