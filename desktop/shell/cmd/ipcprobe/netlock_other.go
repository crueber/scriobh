//go:build !darwin

package main

func lockWebViewNetwork(string, bool) bool { return false }
