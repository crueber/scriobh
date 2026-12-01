//go:build race

package main

// raceDetector is true in a build with the race detector, where the key's scrypt (a gigabyte of memory, multiplied by
// the detector's shadow memory) can take more memory than a CI container has.
const raceDetector = true
