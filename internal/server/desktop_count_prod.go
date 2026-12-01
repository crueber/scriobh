//go:build prod

package server

// countPortRefusals: a production build does not count or log the port check's refusals.
const countPortRefusals = false
