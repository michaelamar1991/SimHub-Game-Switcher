package main

import "time"

const warmup = 5 * time.Second
const launchWindow = 15 * time.Second

type startGate struct {
	scanned  bool
	ran      gameSet
	launched time.Time
}

// Only start on the first successful scan, a supported game launch, or manual
// request. Closing SimHub while idle is not a reason to restart it in a loop.
func (s *startGate) shouldStart(now time.Time, running gameSet, hub uint32, manual bool) bool {
	newGame := running&^s.ran != 0 || (s.ran.single() == none && running.single() != none)
	first := !s.scanned
	s.scanned, s.ran = true, running
	return hub == 0 && (first || newGame || manual) && !s.starting(now)
}
func (s *startGate) starting(now time.Time) bool {
	return !s.launched.IsZero() && now.Sub(s.launched) < launchWindow
}
func (s *startGate) warming(now time.Time) bool {
	return !s.launched.IsZero() && now.Sub(s.launched) < warmup
}
