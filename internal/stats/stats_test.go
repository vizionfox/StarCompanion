package stats

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/vizionfox/StarCompanion/internal/activity"
	"github.com/vizionfox/StarCompanion/internal/telemetry"
)

func TestTracker(t *testing.T) {
	type m = telemetry.Msg
	path := filepath.Join(t.TempDir(), "stats.json")
	tr := Load(path)
	at := time.Unix(1000, 0)
	fly := activity.Now{Kind: activity.Flying, Ship: "Aurora", Place: "Daymar"}
	add := func(seq, speed float64, qt string, gap time.Duration) {
		at = at.Add(gap)
		tr.Add(m{"header": m{"sequence": seq}, "vehicle": m{"state": m{"quantum_travel": m{"state": qt},
			"flight": m{"instruments": m{"speed": speed}}}}}, fly, seq == 2, at)
	}
	add(1, 100, "idle", 0)
	add(2, 200, "idle", time.Second)
	add(2, 900, "idle", time.Second) // repeated frame
	add(3, 1e8, "traveling", time.Second)
	add(4, 1e8, "traveling", time.Second)
	add(5, 50, "idle", time.Hour) // a break isn't play time
	s := tr.Session
	if s.TopSpeed != 200 || s.QuantumJumps != 1 || s.Downs != 1 || s.Ships["Aurora"] != 4 {
		t.Errorf("%+v", s)
	}
	if err := tr.Save(); err != nil {
		t.Fatal(err)
	}
	if again := Load(path); again.AllTime.Places["Daymar"] != 4 || again.Session.QuantumJumps != 0 || again.AllTime.Sessions != 1 {
		t.Errorf("%+v", again)
	}
	if err := tr.Clear(); err != nil || Load(path).AllTime.Sessions != 0 {
		t.Error("stats not deleted", err)
	}
}
