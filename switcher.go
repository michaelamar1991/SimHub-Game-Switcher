package main

import "strings"

type gameID uint8

const (
	none gameID = iota
	ac
	evo
	ams2
)

type game struct{ label, code string }

var games = [...]game{
	{}, {"Assetto Corsa", "AssettoCorsa"}, {"Assetto Corsa EVO", "AssettoCorsaEVO"}, {"Automobilista 2", "Automobilista2"},
}

func identify(name string) gameID {
	switch strings.ToLower(name) {
	case "acs.exe", "acs_x86.exe":
		return ac
	case "assettocorsaevo.exe", "assetto corsa evo.exe", "assettocorsa_evo.exe", "ac2.exe":
		return evo
	case "ams2.exe", "ams2avx.exe":
		return ams2
	}
	return none
}

type gameSet uint8

func (s gameSet) has(g gameID) bool { return g != none && s&(1<<g) != 0 }
func (s gameSet) single() gameID {
	for g := ac; g <= ams2; g++ {
		if s == 1<<g {
			return g
		}
	}
	return none
}

type selector struct {
	previous      gameSet
	desired, sent gameID
	hubPID        uint32
}

// Each distinct launch changes the selection once. Do not guess between
// multiple games seen starting at the same time. Exiting does not send a command.
func (s *selector) next(running gameSet, hubPID uint32) gameID {
	newGames := running &^ s.previous
	if g := newGames.single(); g != none {
		s.desired, s.sent = g, none
	} else if newGames != 0 {
		s.desired, s.sent = none, none
	}
	if !running.has(s.desired) {
		g := running.single()
		if s.desired != g {
			s.sent = none
		}
		s.desired = g
	}
	s.previous = running
	if hubPID != s.hubPID {
		s.hubPID, s.sent = hubPID, none
	}
	if hubPID != 0 && s.desired != s.sent {
		return s.desired
	}
	return none
}

func switchArgs(g gameID) []string { return []string{"-switchgame", games[g].code} }
