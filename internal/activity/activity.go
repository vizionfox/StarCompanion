// Package activity turns a raw telemetry frame into plain words.
package activity

import (
	"regexp"
	"slices"
	"strings"

	"github.com/vizionfox/StarCompanion/internal/telemetry"
)

// Kind groups activities for the session strip and the time totals.
type Kind string

const (
	Menu    Kind = "menu"
	Loading Kind = "loading"
	Foot    Kind = "foot"
	EVA     Kind = "eva"
	Seated  Kind = "seated"
	Flying  Kind = "flying"
	Driving Kind = "driving"
	Quantum Kind = "quantum"
	Turret  Kind = "turret"
	Down    Kind = "down"
)

// Now is what the player is doing, in StarCompanion's own words.
type Now struct {
	Kind     Kind     `json:"kind"`
	Headline string   `json:"headline"`
	Seat     string   `json:"seat"`
	Ship     string   `json:"ship"`
	Place    string   `json:"place"`
	Route    []string `json:"route"`
	Badge    string   `json:"badge"` // picture for the card, see assets/discord
}

// Life follows the player through being downed, revived, dying and respawning.
//
// While the player is down, the live game reports 0 health and still calls them
// on foot. It sends no event for a revive, so health decides both.
type Life struct {
	down, dead bool
	up         bool // has had health since the last spawn
	empty      bool // has had none since dying
}

// Next returns the life state after frame, and whether the player just went down.
func (l Life) Next(frame telemetry.Msg) (next Life, fell bool) {
	if frame.Msg("game").Str("state") == "front_end" {
		return Life{}, false
	}
	for _, e := range frame.Msg("events").List("events") {
		switch e.Str("type") {
		case "actor_dead":
			l = Life{dead: true}
		case "actor_spawn", "actor_respawn":
			l = Life{}
		}
	}
	health := frame.Msg("actor", "vitals", "health")
	cur, _ := health.Num("current")
	if full, _ := health.Num("max"); full <= 0 {
		return l, false
	}
	switch {
	case cur > 0 && l.dead:
		// Health can lag behind the death event, so only health that comes back
		// after running out means a new life.
		if l.empty {
			l = Life{up: true}
		}
	case cur > 0:
		l.down, l.up = false, true
	case l.dead:
		l.empty = true
	case !l.down:
		l.down, fell = true, l.up
	}
	return l, fell
}

var badges = map[Kind]string{Foot: "foot", EVA: "eva", Flying: "flying", Driving: "driving",
	Quantum: "quantum", Turret: "turret", Down: "medical"}

// Describe puts one frame into words.
func Describe(f telemetry.Msg, life Life) Now {
	n := describe(f, life)
	if n.Badge == "" {
		n.Badge = badges[n.Kind]
	}
	return n
}

func describe(f telemetry.Msg, life Life) Now {
	switch f.Msg("game").Str("state") {
	case "front_end", "unspecified", "":
		return Now{Kind: Menu, Headline: "In the main menu"}
	case "loading":
		return Now{Kind: Loading, Headline: "Loading in"}
	}
	st := f.Msg("actor", "state")
	if st == nil {
		return Now{Kind: Loading, Headline: "Waiting to spawn"}
	}
	n := Now{}
	for _, l := range st.Msg("location").List("hierarchy") {
		if s := l.Str("display_name"); s != "" {
			n.Route = append(n.Route, s)
		}
	}
	n.Place = place(n.Route)
	if loc := st.Msg("location"); loc.Bool("armistice_zone") && onBody(loc.List("hierarchy")) {
		n.Place = "Safe zone on " + n.Route[len(n.Route)-1]
	}

	v := f.Msg("vehicle", "state")
	if v != nil {
		if n.Ship = v.Str("name"); n.Ship == "" {
			n.Ship = strings.ReplaceAll(v.Str("class_name"), "_", " ")
		}
	}
	switch {
	case life.dead:
		n.Kind, n.Headline = Down, "Dead, waiting to respawn"
		return n
	case life.down:
		n.Kind, n.Headline = Down, "Down and needing rescue"
		return n
	}
	switch st.Str("locomotion") {
	case "eva":
		n.Kind, n.Headline = EVA, "Floating in EVA"
	case "seated":
		n.Seat = seat(st)
		seated(&n, st, v, f.Msg("turret") != nil)
	default:
		n.Kind, n.Headline = Foot, "On foot"
	}
	return n
}

// jobs are the operator modes that only some ships can use. The live game has
// reported "salvage" in an Origin 325a, so a mode counts only in a ship that is
// built for it. A ship missing here just reads as flying: add its name.
var jobs = map[string]struct {
	verb  string
	badge string
	ships []string
}{
	"mining":  {"Mining in", "mining", []string{"prospector", "mole", "golem", "roc", "arrastra", "orion"}},
	"salvage": {"Salvaging in", "salvaging", []string{"vulture", "reclaimer", "fortune", "salvation"}},
	"refuel":  {"Refuelling with", "", []string{"starfarer", "vulcan"}},
}

func builtFor(v telemetry.Msg, ships []string) bool {
	words := strings.FieldsFunc(strings.ToLower(v.Str("name")+" "+v.Str("class_name")), func(r rune) bool {
		return r == ' ' || r == '_' || r == '-'
	})
	for _, w := range words {
		if slices.Contains(ships, w) {
			return true
		}
	}
	return false
}

func seated(n *Now, st, v telemetry.Msg, turret bool) {
	ship := "a ship"
	if n.Ship != "" {
		ship = article(n.Ship)
	}
	role := st.Str("crew_role")
	if turret || role == "gunner" {
		n.Kind, n.Headline = Turret, "Manning a turret"
		if n.Ship != "" {
			n.Headline += " on " + ship
		}
		return
	}
	if v == nil {
		// Passenger seats and benches: the game doesn't say which ship it is.
		n.Kind, n.Headline = Seated, "Taking a seat"
		return
	}
	ground := v.Str("type") == "ground" || v.Str("type") == "gravlev"
	n.Kind = Flying
	if ground {
		n.Kind = Driving
	}
	if q := v.Msg("quantum_travel"); q.Str("state") == "traveling" {
		n.Kind, n.Headline = Quantum, "In quantum travel"
		if d := q.Msg("destination").Str("display_name"); d != "" {
			n.Headline = "Quantum travelling to " + d
		}
		return
	}
	mode := st.Str("operator_mode")
	if job, ok := jobs[mode]; ok && builtFor(v, job.ships) {
		n.Headline, n.Badge = job.verb+" "+ship, job.badge
		return
	}
	if mode == "scanning" {
		n.Headline = "Scanning from " + ship
		return
	}
	switch {
	case role == "crew":
		n.Kind, n.Headline, n.Badge = Seated, "Crewing "+ship, "crew"
	case v.Msg("flight", "state").Bool("is_landed") && !ground:
		n.Headline = "Landed in " + ship
	case ground:
		n.Headline = "Driving " + ship
	case v.Str("type") == "boat":
		n.Headline = "Piloting " + ship
	default:
		n.Headline = "Flying " + ship + inMode(v)
	}
}

// inMode names the ship's master mode, for ships that have one.
func inMode(v telemetry.Msg) string {
	switch v.Msg("master_mode").Str("mode") {
	case "navigation":
		return " in NAV mode"
	case "scm":
		return " in SCM mode"
	case "stealth":
		return " in stealth mode"
	}
	return ""
}

func seat(st telemetry.Msg) string {
	if s := strings.TrimSpace(strings.ReplaceAll(st.Str("seat_name"), "_", " ")); s != "" {
		return s
	}
	switch st.Str("crew_role") {
	case "pilot":
		return "Pilot seat"
	case "gunner":
		return "Turret"
	case "crew":
		return "Crew station"
	}
	return ""
}

// onBody tells whether the location stops at a planet or moon, which the game
// does at sites it doesn't name. Their ids are the system's name with a number,
// such as Nyx1 in NyxSolarSystem. Stations don't follow that pattern.
func onBody(hierarchy []telemetry.Msg) bool {
	if len(hierarchy) < 2 {
		return false
	}
	system, ok := strings.CutSuffix(hierarchy[0].Str("id"), "SolarSystem")
	last := hierarchy[len(hierarchy)-1]
	rest, found := strings.CutPrefix(last.Str("id"), system)
	return ok && found && last.Str("display_name") != "" && bodyID.MatchString(rest)
}

var bodyID = regexp.MustCompile(`^\d+[a-z]?$`)

// place names the innermost location, with the one around it for context.
func place(route []string) string {
	switch n := len(route); n {
	case 0:
		return ""
	case 1:
		return route[0]
	default:
		return route[n-1] + ", " + route[n-2]
	}
}

func article(name string) string {
	if strings.ContainsRune("AEIOUaeiou", rune(name[0])) && !strings.HasPrefix(strings.ToLower(name), "uni") {
		return "an " + name
	}
	return "a " + name
}
