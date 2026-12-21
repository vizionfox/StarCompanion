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
		{"nothing yet", m{}, Alive, Menu, "In the main menu"},
		{"loading", m{"game": m{"state": "loading"}}, Alive, Loading, "Loading in"},
		{"no player", m{"game": m{"state": "in_game"}}, Alive, Loading, "Waiting to spawn"},
		{"on foot", inGame(m{"locomotion": "on_foot", "location": loc}, nil), Alive, Foot, "On foot"},
		{"eva", inGame(m{"locomotion": "eva"}, nil), Alive, EVA, "Floating in EVA"},
		{"flying", inGame(pilot, cutlass(nil)), Alive, Flying, "Flying a Drake Cutlass Black"},
		{"nav", inGame(pilot, cutlass(m{"master_mode": m{"mode": "navigation"}})), Alive, Flying, "Flying a Drake Cutlass Black in NAV mode"},
		{"scm", inGame(pilot, cutlass(m{"master_mode": m{"mode": "scm"}})), Alive, Flying, "Flying a Drake Cutlass Black in SCM mode"},
		{"landed", inGame(pilot, cutlass(m{"flight": m{"state": m{"is_landed": true}}})), Alive, Flying, "Landed in a Drake Cutlass Black"},
		{"quantum", inGame(pilot, cutlass(m{"quantum_travel": m{"state": "traveling", "destination": m{"display_name": "Daymar"}}})), Alive, Quantum, "Quantum travelling to Daymar"},
		{"driving", inGame(pilot, m{"name": "Origin X1", "type": "gravlev"}), Alive, Driving, "Driving an Origin X1"},
		{"mining", inGame(mining, m{"name": "MISC Prospector", "type": "spaceship"}), Alive, Flying, "Mining in a MISC Prospector"},
		{"salvage mode in a 325a", inGame(m{"locomotion": "seated", "crew_role": "pilot", "operator_mode": "salvage"}, m{"name": "Origin 325a", "type": "spaceship"}), Alive, Flying, "Flying an Origin 325a"},
		{"salvaging", inGame(m{"locomotion": "seated", "crew_role": "pilot", "operator_mode": "salvage"}, m{"name": "Drake Vulture", "type": "spaceship"}), Alive, Flying, "Salvaging in a Drake Vulture"},
		{"passenger", inGame(m{"locomotion": "seated"}, nil), Alive, Seated, "Taking a seat"},
		{"gunner", inGame(m{"locomotion": "seated", "crew_role": "gunner"}, nil), Alive, Turret, "Manning a turret"},
		{"downed", inGame(m{"locomotion": "on_foot"}, nil), Downed, Down, "Down and needing rescue"},
	} {
		got := Describe(c.frame, c.life)
		if got.Kind != c.kind || got.Headline != c.want {
			t.Errorf("%s: got %s %q, want %s %q", c.name, got.Kind, got.Headline, c.kind, c.want)
		}
	}
	if got := Describe(inGame(m{"location": loc}, nil), Alive).Place; got != "Daymar, Crusader" {
		t.Errorf("place: %q", got)
	}
}

func TestLife(t *testing.T) {
	event := func(s string) m { return m{"events": m{"events": []any{m{"type": s}}}} }
	hp := func(v float64) m {
		return m{"actor": m{"vitals": m{"health": m{"current": v, "max": 100.0}}, "state": m{"locomotion": "on_foot"}}}
	}
	l := Alive.Next(event("actor_downed"))
	if l = l.Next(hp(5)); l != Downed {
		t.Fatal("should stay down at low health")
	}
	if l.Next(hp(60)) != Alive {
		t.Fatal("should be up after a revive")
	}
	if l = l.Next(event("actor_dead")).Next(hp(60)); l != Dead {
		t.Fatal("should stay dead until a respawn")
	}
	if l.Next(event("actor_respawn")) != Alive {
		t.Fatal("should be alive after a respawn")
	}
}

func TestSafeZone(t *testing.T) {
	at := func(id, name string, armistice bool) string {
		return Describe(inGame(m{"location": m{"armistice_zone": armistice, "hierarchy": []any{
			m{"id": "NyxSolarSystem", "display_name": "Nyx System"},
			m{"id": "NyxStar", "display_name": "Nyx"},
			m{"id": id, "display_name": name}}}}, nil), Alive).Place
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
