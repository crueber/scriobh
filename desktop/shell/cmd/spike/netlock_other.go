//go:build !darwin

package main

func lockWebViewNetwork(string) bool { return false }
