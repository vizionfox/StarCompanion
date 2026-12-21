package activity

import (
	"testing"

	"github.com/vizionfox/StarCompanion/internal/telemetry"
)

type m = telemetry.Msg

func inGame(state, vehicle m) m {
	f := m{"game": m{"state": "in_game"}, "actor": m{"state": state}}
	if vehicle != nil {
		f["vehicle"] = m{"state": vehicle}
	}
	return f
}

func TestDescribe(t *testing.T) {
	loc := m{"hierarchy": []any{m{"display_name": "Stanton"}, m{"display_name": "Crusader"}, m{"display_name": "Daymar"}}}
	pilot := m{"locomotion": "seated", "crew_role": "pilot", "seat_name": "Pilot_Seat"}
	cutlass := func(extra m) m {
		v := m{"name": "Drake Cutlass Black", "type": "spaceship"}
		for k, x := range extra {
			v[k] = x
		}
		return v
	}
	mining := m{"locomotion": "seated", "crew_role": "pilot", "operator_mode": "mining"}
	for _, c := range []struct {
		name  string
		frame m
		life  Life
		kind  Kind
		want  string
	}{
		{"nothing yet", m{}, Life{}, Menu, "In the main menu"},
		{"loading", m{"game": m{"state": "loading"}}, Life{}, Loading, "Loading in"},
		{"no player", m{"game": m{"state": "in_game"}}, Life{}, Loading, "Waiting to spawn"},
		{"on foot", inGame(m{"locomotion": "on_foot", "location": loc}, nil), Life{}, Foot, "On foot"},
		{"eva", inGame(m{"locomotion": "eva"}, nil), Life{}, EVA, "Floating in EVA"},
		{"flying", inGame(pilot, cutlass(nil)), Life{}, Flying, "Flying a Drake Cutlass Black"},
		{"nav", inGame(pilot, cutlass(m{"master_mode": m{"mode": "navigation"}})), Life{}, Flying, "Flying a Drake Cutlass Black in NAV mode"},
		{"scm", inGame(pilot, cutlass(m{"master_mode": m{"mode": "scm"}})), Life{}, Flying, "Flying a Drake Cutlass Black in SCM mode"},
		{"landed", inGame(pilot, cutlass(m{"flight": m{"state": m{"is_landed": true}}})), Life{}, Flying, "Landed in a Drake Cutlass Black"},
		{"quantum", inGame(pilot, cutlass(m{"quantum_travel": m{"state": "traveling", "destination": m{"display_name": "Daymar"}}})), Life{}, Quantum, "Quantum travelling to Daymar"},
		{"driving", inGame(pilot, m{"name": "Origin X1", "type": "gravlev"}), Life{}, Driving, "Driving an Origin X1"},
		{"mining", inGame(mining, m{"name": "MISC Prospector", "type": "spaceship"}), Life{}, Flying, "Mining in a MISC Prospector"},
		{"salvage mode in a 325a", inGame(m{"locomotion": "seated", "crew_role": "pilot", "operator_mode": "salvage"}, m{"name": "Origin 325a", "type": "spaceship"}), Life{}, Flying, "Flying an Origin 325a"},
		{"salvaging", inGame(m{"locomotion": "seated", "crew_role": "pilot", "operator_mode": "salvage"}, m{"name": "Drake Vulture", "type": "spaceship"}), Life{}, Flying, "Salvaging in a Drake Vulture"},
		{"passenger", inGame(m{"locomotion": "seated"}, nil), Life{}, Seated, "Taking a seat"},
		{"gunner", inGame(m{"locomotion": "seated", "crew_role": "gunner"}, nil), Life{}, Turret, "Manning a turret"},
		{"downed", inGame(m{"locomotion": "on_foot"}, nil), Life{down: true}, Down, "Down and needing rescue"},
	} {
		got := Describe(c.frame, c.life)
		if got.Kind != c.kind || got.Headline != c.want {
			t.Errorf("%s: got %s %q, want %s %q", c.name, got.Kind, got.Headline, c.kind, c.want)
		}
	}
	if got := Describe(inGame(m{"location": loc}, nil), Life{}).Place; got != "Daymar, Crusader" {
		t.Errorf("place: %q", got)
	}
}

func TestLife(t *testing.T) {
	hp := func(v float64) m {
		return m{"game": m{"state": "in_game"}, "actor": m{"vitals": m{"health": m{"current": v, "max": 100.0}}, "state": m{"locomotion": "on_foot"}}}
	}
	event := func(s string, v float64) m {
		f := hp(v)
		f["events"] = m{"events": []any{m{"type": s}}}
		return f
	}
	var l Life
	falls := 0
	step := func(f m, want string) {
		t.Helper()
		var fell bool
		if l, fell = l.Next(f); fell {
			falls++
		}
		if got := Describe(f, l).Headline; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	const foot, down, dead = "On foot", "Down and needing rescue", "Dead, waiting to respawn"
	step(hp(100), foot)
	step(event("actor_downed", 100), foot) // health may lag behind
	step(hp(0), down)
	step(hp(0), down)
	step(hp(15), foot) // revived with little health
	step(hp(0), down)
	step(event("actor_dead", 0), dead)
	step(hp(0), dead)
	step(event("actor_respawn", 0), down) // no health yet, not a new fall
	step(hp(100), foot)
	step(event("actor_dead", 100), dead) // killed outright
	step(hp(100), dead)
	step(hp(0), dead)
	step(hp(100), foot) // back without a respawn event
	if falls != 2 {
		t.Errorf("counted %d falls, want 2", falls)
	}
}

func TestSafeZone(t *testing.T) {
	at := func(id, name string, armistice bool) string {
		return Describe(inGame(m{"location": m{"armistice_zone": armistice, "hierarchy": []any{
			m{"id": "NyxSolarSystem", "display_name": "Nyx System"},
			m{"id": "NyxStar", "display_name": "Nyx"},
			m{"id": id, "display_name": name}}}}, nil), Life{}).Place
	}
	for _, c := range [][2]string{
		{at("Nyx1", "Nyx I", true), "Safe zone on Nyx I"},
		{at("Nyx1", "Nyx I", false), "Nyx I, Nyx"},
		{at("Nyx_Station", "Service Station", true), "Service Station, Nyx"},
	} {
		if c[0] != c[1] {
			t.Errorf("got %q, want %q", c[0], c[1])
		}
	}
}
