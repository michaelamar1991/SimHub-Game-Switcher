package main

import (
	"testing"
	"time"
)

func TestStartGate(t *testing.T) {
	a, e := gameSet(1<<ac), gameSet(1<<evo)
	origin := time.Unix(100, 0)
	type step struct {
		secs               int
		games              gameSet
		hub                uint32
		ask, want, started bool
	}
	cases := []struct {
		name  string
		steps []step
	}{
		{"opens at startup", []step{{0, 0, 0, false, true, true}, {1, 0, 0, false, false, false}, {2, a, 0, false, false, false}, {6, a, 8, false, false, false}}},
		{"never duplicates running instance", []step{{0, 0, 1, false, false, false}, {1, a, 1, false, false, false}, {2, a, 1, true, false, false}}},
		{"closing simhub is respected until new game", []step{{0, 0, 1, false, false, false}, {1, 0, 0, false, false, false}, {60, 0, 0, false, false, false}, {61, e, 0, false, true, true}}},
		{"no failed start loop, manual retry allowed", []step{{0, 0, 0, false, true, false}, {1, 0, 0, false, false, false}, {2, 0, 0, true, true, true}, {3, 0, 0, true, false, false}, {17, 0, 0, true, true, true}}},
		{"new game when simhub no longer running", []step{{0, a, 1, false, false, false}, {1, a, 0, false, false, false}, {2, e, 0, false, true, true}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var gate startGate
			for i, x := range c.steps {
				now := origin.Add(time.Duration(x.secs) * time.Second)
				if got := gate.shouldStart(now, x.games, x.hub, x.ask); got != x.want {
					t.Fatalf("step %d: got %v want %v", i, got, x.want)
				}
				if x.started {
					gate.launched = now
				}
			}
		})
	}
}
func TestWarmupDoesNotConsumePendingGame(t *testing.T) {
	var games selector
	start := time.Unix(100, 0)
	gate := startGate{launched: start}
	e := gameSet(1 << evo)
	if got := games.next(e, 0); got != none {
		t.Fatalf("game without SimHub: %v", got)
	}
	now := start.Add(time.Second)
	if got := games.next(e, 44); got != evo || !gate.warming(now) {
		t.Fatal("must hold pending switch during warmup")
	}
	now = start.Add(warmup)
	if got := games.next(e, 44); got != evo || gate.warming(now) {
		t.Fatal("must dispatch pending switch after warmup")
	}
}
