//go:build !prod

package server

// countPortRefusals: a development build counts the port check's refusals and logs each (desktop_transport.go).
const countPortRefusals = true
