// Package stats adds up the player's own telemetry. Everything stays in one
// file on this computer.
package stats

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/vizionfox/StarCompanion/internal/activity"
	"github.com/vizionfox/StarCompanion/internal/telemetry"
)

// Totals are the running sums, for one session or for all of them.
type Totals struct {
	Sessions     int                       `json:"sessions"`
	Seconds      map[activity.Kind]float64 `json:"seconds"`
	Ships        map[string]float64        `json:"ships"`
	Places       map[string]float64        `json:"places"`
	Deaths       int                       `json:"deaths"`
	Downs        int                       `json:"downs"`
	QuantumJumps int                       `json:"quantum_jumps"`
	TopSpeed     float64                   `json:"top_speed"`
	PeakG        float64                   `json:"peak_g"`
}

// Segment is a stretch of the session spent on one kind of activity.
type Segment struct {
	Kind    activity.Kind `json:"kind"`
	Seconds float64       `json:"seconds"`
}

// Tracker adds frames to the session and all-time totals.
type Tracker struct {
	Session Totals    `json:"session"`
	AllTime Totals    `json:"all_time"`
	Strip   []Segment `json:"strip"`
	Earned  *float64  `json:"earned"` // change in balance this session

	path       string
	last       time.Time
	sequence   float64
	travelling bool
	startUEC   float64
}

func newTotals() Totals {
	return Totals{Seconds: map[activity.Kind]float64{}, Ships: map[string]float64{}, Places: map[string]float64{}}
}

// Load opens the saved totals. An unreadable file is set aside, not overwritten.
func Load(path string) *Tracker {
	t := &Tracker{Session: newTotals(), AllTime: newTotals(), Strip: []Segment{}, path: path}
	b, err := os.ReadFile(path)
	if err != nil {
		return t
	}
	saved := newTotals()
	if json.Unmarshal(b, &saved) != nil || saved.Seconds == nil || saved.Ships == nil || saved.Places == nil {
		_ = os.Rename(path, path+".unreadable")
		return t
	}
	t.AllTime = saved
	return t
}

// maxGap caps the time credited between two frames, so a pause, a sleeping PC
// or a reconnect doesn't count as play.
const maxGap = 2 * time.Second

// Add counts one frame. fell tells whether the player just went down in it.
func (t *Tracker) Add(f telemetry.Msg, now activity.Now, fell bool, at time.Time) {
	seq, _ := f.Msg("header").Num("sequence")
	if !t.last.IsZero() && seq == t.sequence {
		return // the same frame again
	}
	t.sequence = seq
	var dt float64
	if t.last.IsZero() {
		t.AllTime.Sessions++
		t.Session.Sessions = 1
	} else if gap := at.Sub(t.last); gap > 0 && gap <= maxGap {
		dt = gap.Seconds()
	}
	t.last = at

	if n := len(t.Strip); n > 0 && t.Strip[n-1].Kind == now.Kind {
		t.Strip[n-1].Seconds += dt
	} else {
		t.Strip = append(t.Strip, Segment{now.Kind, dt})
	}

	jumping := f.Msg("vehicle", "state", "quantum_travel").Str("state") == "traveling"
	flight := f.Msg("vehicle", "state", "flight", "instruments")
	speed, _ := flight.Num("speed")
	peak, _ := flight.Msg("g_meter").Num("current")
	for _, s := range []*Totals{&t.Session, &t.AllTime} {
		s.Seconds[now.Kind] += dt
		if now.Ship != "" {
			s.Ships[now.Ship] += dt
		}
		if now.Place != "" {
			s.Places[now.Place] += dt
		}
		for _, e := range f.Msg("events").List("events") {
			if e.Str("type") == "actor_dead" {
				s.Deaths++
			}
		}
		if fell {
			s.Downs++
		}
		if jumping && !t.travelling {
			s.QuantumJumps++
		}
		if !jumping { // quantum speeds would drown out real flying
			s.TopSpeed = max(s.TopSpeed, speed)
		}
		s.PeakG = max(s.PeakG, peak)
	}
	t.travelling = jumping

	if uec, ok := f.Msg("actor", "state").Num("uec_balance"); ok && uec != 0 {
		if t.startUEC == 0 {
			t.startUEC = uec
		}
		d := uec - t.startUEC
		t.Earned = &d
	}
}

// Save writes the all-time totals.
func (t *Tracker) Save() error {
	b, err := json.MarshalIndent(t.AllTime, "", " ")
	if err != nil {
		return err
	}
	return WriteFile(t.path, b)
}

// Clear deletes the saved totals and starts the session again.
func (t *Tracker) Clear() error {
	err := os.Remove(t.path)
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	*t = Tracker{Session: newTotals(), AllTime: newTotals(), Strip: []Segment{}, path: t.path}
	return err
}

// WriteFile replaces path in one step, readable by this user only.
func WriteFile(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
