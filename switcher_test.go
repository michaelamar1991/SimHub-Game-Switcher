package main

import (
	"reflect"
	"testing"
)

func TestNamesAndCLI(t *testing.T) {
	for n, want := range map[string]gameID{
		"ACS.EXE": ac, "acs_x86.exe": ac, "AssettoCorsaEVO.exe": evo, "Assetto Corsa EVO.exe": evo,
		"ac2.exe": evo, "AMS2.EXE": ams2, "AMS2AVX.exe": ams2, "Content Manager.exe": none,
		"AssettoCorsa.exe": none, "steam.exe": none, "CrashReportClient.exe": none,
	} {
		if got := identify(n); got != want {
			t.Errorf("%s = %v, want %v", n, got, want)
		}
	}
	for g, want := range map[gameID]string{ac: "AssettoCorsa", evo: "AssettoCorsaEVO", ams2: "Automobilista2"} {
		if !reflect.DeepEqual(switchArgs(g), []string{"-switchgame", want}) {
			t.Errorf("bad command for %v", g)
		}
	}
}
func TestSelection(t *testing.T) {
	A, E, M := gameSet(1<<ac), gameSet(1<<evo), gameSet(1<<ams2)
	for _, tc := range []struct {
		name  string
		steps []struct {
			running gameSet
			hub     uint32
			want    gameID
			accept  bool
		}
	}{
		{"launch-exit-relaunch", []struct {
			running gameSet
			hub     uint32
			want    gameID
			accept  bool
		}{
			{0, 3, none, false}, {A, 3, ac, true}, {A, 3, none, false}, {0, 3, none, false}, {A, 3, ac, true}, {E, 3, evo, true}, {M, 3, ams2, true},
		}},
		{"wait-for-hub-and-resend-on-restart", []struct {
			running gameSet
			hub     uint32
			want    gameID
			accept  bool
		}{
			{E, 0, none, false}, {E, 9, evo, true}, {E, 9, none, false}, {E, 10, evo, true}, {E, 0, none, false}, {0, 5, none, false},
		}},
		{"retry-failed-dispatch", []struct {
			running gameSet
			hub     uint32
			want    gameID
			accept  bool
		}{
			{A, 8, ac, false}, {A, 8, ac, true}, {A, 8, none, false},
		}},
		{"overlap-new-game-wins", []struct {
			running gameSet
			hub     uint32
			want    gameID
			accept  bool
		}{
			{A, 3, ac, true}, {A | M, 3, ams2, true}, {M, 3, none, false},
		}},
		{"simultaneous-launch", []struct {
			running gameSet
			hub     uint32
			want    gameID
			accept  bool
		}{
			{A | E, 3, none, false}, {A | E, 3, none, false}, {E, 3, evo, true},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var s selector
			for i, st := range tc.steps {
				got := s.next(st.running, st.hub)
				if got != st.want {
					t.Fatalf("step %d got %v want %v", i, got, st.want)
				}
				if st.accept {
					s.sent = got
				}
			}
		})
	}
}
