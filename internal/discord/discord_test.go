package discord

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func TestActivity(t *testing.T) {
	full := Status{Doing: "Mining", Detail: "Daymar run", Hover: "o7", Badge: "mining", Crew: 2, CrewMax: 4, Show: "doing", Since: time.Unix(100, 0)}
	b, _ := json.Marshal(full.activity("p"))
	want := `{"assets":{"large_image":"` + artURL + `logo.png","large_text":"o7","small_image":"` + artURL + `mining.png","small_text":"Mining"},` +
		`"details":"Mining","party":{"id":"p","size":[2,4]},"state":"Daymar run","status_display_type":2,"timestamps":{"start":100},"type":0}`
	if string(b) != want {
		t.Errorf("got  %s\nwant %s", b, want)
	}
	empty := Status{Badge: "nope", Crew: 5, CrewMax: 4, Show: "doing"}.activity("p")
	for _, k := range []string{"details", "state", "party"} {
		if _, ok := empty[k]; ok {
			t.Errorf("%s must be left out", k)
		}
	}
	if empty["status_display_type"] != 0 || empty["assets"].(map[string]any)["small_image"] != nil {
		t.Error(empty)
	}
	if got := (Status{Crew: 1, CrewMax: 3}).activity("p")["state"]; got != "In a crew" {
		t.Error("the crew count needs a second line, got", got)
	}
	if r := []rune(clip(strings.Repeat("\u00e9", 200))); len(r) != 128 {
		t.Error("clip", len(r))
	}
}

func TestBadgeFiles(t *testing.T) {
	for _, b := range append([]Badge{{Key: "logo"}}, Badges...) {
		if _, err := os.Stat("../../assets/discord/" + b.Key + ".png"); err != nil {
			t.Error(err)
		}
	}
}
