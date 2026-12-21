// Package app ties the telemetry reader, the stats and the window together.
package app

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/vizionfox/StarCompanion/internal/activity"
	"github.com/vizionfox/StarCompanion/internal/discord"
	"github.com/vizionfox/StarCompanion/internal/stats"
	"github.com/vizionfox/StarCompanion/internal/telemetry"
	"github.com/vizionfox/StarCompanion/internal/winsys"
)

//go:embed web
var web embed.FS

const gameExe = "StarCitizen.exe"

// App is the running program.
type App struct {
	Version string

	mu       sync.Mutex
	cfg      config
	tracker  *stats.Tracker
	status   telemetry.Status
	problem  string
	frame    telemetry.Msg
	frameAt  time.Time
	advanced time.Time // when the sequence number last moved
	now      activity.Now
	life     activity.Life
	contract telemetry.ContractCache
	recent   []gameEvent // the latest ones, for All live data
	gen      int         // rises with each reconnect, so late frames are dropped

	discordNote string
	gameSince   time.Time

	stopStream context.CancelFunc
	ctx        context.Context
	quit       context.CancelFunc
	viewers    int
	leftAt     time.Time
	key        string
	host       string
	assets     embed.FS
}

type gameEvent struct {
	Time string `json:"time"`
	Type string `json:"type"`
}

// Run starts the program and returns when the player closes its window.
func Run(version, dir string, assets embed.FS) error {
	lock := filepath.Join(dir, "running.json")
	if reopen(lock) {
		return nil
	}
	ctx, quit := context.WithCancel(context.Background())
	defer quit()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return err
	}
	a := &App{Version: version, assets: assets, cfg: loadConfig(dir), tracker: stats.Load(filepath.Join(dir, "stats.json")),
		ctx: ctx, quit: quit, key: hex.EncodeToString(raw), host: ln.Addr().String(), leftAt: time.Now().Add(time.Minute)}

	url := "http://" + a.host + "/?key=" + a.key
	b, _ := json.Marshal(url)
	if err := stats.WriteFile(lock, b); err != nil {
		return err
	}
	defer os.Remove(lock)

	a.connect()
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); a.housekeeping() }()
	go func() { defer wg.Done(); a.presence() }()

	srv := &http.Server{Handler: a.handler(), ReadHeaderTimeout: 5 * time.Second,
		BaseContext: func(net.Listener) context.Context { return ctx }}
	go func() { <-ctx.Done(); srv.Close() }()
	if err := winsys.OpenWindow(url); err != nil {
		return fmt.Errorf("couldn't open a window: %w", err)
	}
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		quit()
		return err
	}
	wg.Wait()
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.tracker.Save()
}

// reopen shows the window of a copy that is already running.
func reopen(lock string) bool {
	b, err := os.ReadFile(lock)
	var url string
	if err != nil || json.Unmarshal(b, &url) != nil || !strings.HasPrefix(url, "http://127.0.0.1:") {
		return false
	}
	c := http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{Proxy: nil}}
	res, err := c.Get(url)
	if err != nil {
		return false
	}
	res.Body.Close()
	return res.Header.Get("X-StarCompanion") != "" && winsys.OpenWindow(url) == nil
}

// connect starts reading telemetry with the current settings. Callers other
// than Run hold a.mu.
func (a *App) connect() {
	if a.stopStream != nil {
		a.stopStream()
	}
	a.gen++
	gen := a.gen
	var ctx context.Context
	ctx, a.stopStream = context.WithCancel(a.ctx)
	a.status, a.problem, a.frame = telemetry.Waiting, "", nil
	port, pass := a.cfg.Port, a.cfg.passphrase
	go telemetry.Run(ctx, port, pass, func(s telemetry.Status, problem string) {
		a.mu.Lock()
		defer a.mu.Unlock()
		if gen == a.gen {
			a.status, a.problem = s, problem
			if s != telemetry.Connected {
				a.frame = nil
			}
		}
	}, func(f telemetry.Msg) {
		a.mu.Lock()
		defer a.mu.Unlock()
		if gen == a.gen {
			a.onFrame(f, time.Now())
		}
	})
}

func (a *App) onFrame(f telemetry.Msg, at time.Time) {
	seq, _ := f.Msg("header").Num("sequence")
	old, _ := a.frame.Msg("header").Num("sequence")
	if a.frame == nil || seq != old {
		a.advanced = at
	}
	a.contract.Apply(f)
	var fell bool
	a.life, fell = a.life.Next(f)
	for _, e := range f.Msg("events").List("events") {
		if a.frame != nil && seq == old {
			break // the same frame again
		}
		a.recent = append(a.recent, gameEvent{at.Format("15:04:05"), e.Str("type")})
		a.recent = a.recent[max(0, len(a.recent)-12):]
	}
	a.now = activity.Describe(f, a.life)
	a.tracker.Add(f, a.now, fell, at)
	a.frame, a.frameAt = f, at
}

// housekeeping saves the stats, watches for the game and ends the program a
// little after its window closes.
func (a *App) housekeeping() {
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	saved := time.Now()
	for {
		running := winsys.Running(gameExe)
		a.mu.Lock()
		if !running {
			a.gameSince = time.Time{}
		} else if a.gameSince.IsZero() {
			a.gameSince = time.Now()
		}
		if time.Since(saved) > time.Minute {
			saved = time.Now()
			_ = a.tracker.Save()
		}
		gone := a.viewers == 0 && time.Since(a.leftAt) > 10*time.Second
		a.mu.Unlock()
		if gone {
			a.quit()
		}
		select {
		case <-a.ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// presence keeps Discord showing the player's own status while the game runs.
// It reads the settings and the game's process, never the telemetry.
func (a *App) presence() {
	var c *discord.Client
	var shown, id string
	var sentAt time.Time
	defer func() {
		if c != nil {
			_ = c.Set(nil)
			c.Close()
		}
	}()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	var retry time.Time
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-tick.C:
		}
		a.mu.Lock()
		on, appID, since := a.cfg.DiscordOn, a.cfg.DiscordID, a.gameSince
		s := discord.Status{Doing: a.cfg.Doing, Detail: a.cfg.Detail, Hover: a.cfg.Hover, Badge: a.cfg.Badge,
			Crew: a.cfg.Crew, CrewMax: a.cfg.CrewMax, Show: a.cfg.Show, Since: since}
		a.mu.Unlock()
		if appID == "" {
			appID = discord.DefaultAppID
		}

		note := ""
		switch {
		case !on:
			note = "off"
		case since.IsZero():
			note = "Your card shows once Star Citizen is running."
		}
		if note != "" || id != appID {
			if c != nil {
				_ = c.Set(nil)
				c.Close()
				c, shown, retry = nil, "", time.Time{}
			}
			id = appID
			if note != "" {
				a.setNote(note)
				continue
			}
		}
		want := fmt.Sprintf("%q", []any{s.Doing, s.Detail, s.Hover, s.Badge, s.Crew, s.CrewMax, s.Show, s.Since.Unix()})
		// Discord drops updates that come faster than about one in 15 seconds.
		if c != nil && (want == shown || time.Since(sentAt) < 15*time.Second) && time.Since(sentAt) < time.Minute {
			continue
		}
		if time.Now().Before(retry) {
			continue
		}
		var err error
		if c == nil {
			c, err = discord.Connect(appID)
		}
		if err == nil {
			if err = c.Set(&s); err != nil {
				c.Close()
			}
		}
		if err != nil {
			c, shown, retry = nil, "", time.Now().Add(15*time.Second)
			a.setNote(err.Error())
			continue
		}
		shown, sentAt = want, time.Now()
		a.setNote("live")
	}
}

func (a *App) setNote(s string) {
	a.mu.Lock()
	a.discordNote = s
	a.mu.Unlock()
}

// snapshot is everything the window shows, as JSON.
func (a *App) snapshot() ([]byte, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	link := string(a.status)
	if a.status == telemetry.Connected && time.Since(a.advanced) > 3*time.Second {
		link = "frozen"
	}
	var since int64 // when the game was first seen running, for the play time
	if !a.gameSince.IsZero() {
		since = a.gameSince.Unix()
	}
	return json.Marshal(map[string]any{
		"version": a.Version, "link": link, "problem": a.problem,
		"now": a.now, "frame": a.frame, "events": a.recent, "stats": a.tracker,
		"discord": map[string]any{"on": a.cfg.DiscordOn, "id": a.cfg.DiscordID, "doing": a.cfg.Doing,
			"detail": a.cfg.Detail, "hover": a.cfg.Hover, "badge": a.cfg.Badge, "crew": a.cfg.Crew,
			"crew_max": a.cfg.CrewMax, "show": a.cfg.Show, "badges": discord.Badges, "note": a.discordNote, "since": since},
		"settings": map[string]any{"port": a.cfg.Port, "has_passphrase": a.cfg.passphrase != "",
			"passphrase_saved": len(a.cfg.Secret) > 0},
	})
}

var discordID = regexp.MustCompile(`^\d{17,20}$`)

func (a *App) handler() http.Handler {
	mux := http.NewServeMux()
	page := func(w http.ResponseWriter, name, kind string) {
		b, err := web.ReadFile("web/" + name)
		if err != nil {
			http.NotFound(w, nil)
			return
		}
		w.Header().Set("Content-Type", kind)
		w.Write(b)
	}
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) { page(w, "index.html", "text/html; charset=utf-8") })
	mux.HandleFunc("GET /app.js", func(w http.ResponseWriter, r *http.Request) { page(w, "app.js", "text/javascript; charset=utf-8") })
	mux.HandleFunc("GET /app.css", func(w http.ResponseWriter, r *http.Request) { page(w, "app.css", "text/css; charset=utf-8") })
	mux.HandleFunc("GET /icon.ico", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/x-icon")
		b, _ := a.assets.ReadFile("assets/icon.ico")
		w.Write(b)
	})
	mux.HandleFunc("GET /art/{name}", func(w http.ResponseWriter, r *http.Request) {
		b, err := a.assets.ReadFile("assets/discord/" + r.PathValue("name"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "private, max-age=3600")
		w.Write(b)
	})
	mux.HandleFunc("GET /events", a.events)
	mux.HandleFunc("POST /passphrase", post(func(in struct {
		Passphrase string
		Port       int
	}) error {
		p, err := telemetry.CheckPassphrase(in.Passphrase)
		if err != nil {
			return err
		}
		if in.Port < 1024 || in.Port > 65535 {
			return errors.New("the port is a number from 1024 to 65535")
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		a.cfg.Port = in.Port
		if p != "" { // empty keeps the current one
			a.cfg.setPassphrase(p)
		}
		a.connect()
		return a.cfg.save()
	}))
	mux.HandleFunc("POST /forget", post(func(struct{}) error {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.cfg.setPassphrase("")
		a.connect()
		return a.cfg.save()
	}))
	mux.HandleFunc("POST /discord", post(func(in struct {
		On                              bool
		ID, Doing, Detail, Hover, Badge string
		Crew, CrewMax                   int
		Show                            string
	}) error {
		in.ID = strings.TrimSpace(in.ID)
		if in.ID == discord.DefaultAppID {
			in.ID = ""
		}
		if in.ID != "" && !discordID.MatchString(in.ID) {
			return errors.New("a Discord application ID is a number with 17 to 20 digits")
		}
		for _, s := range []string{in.Doing, in.Detail, in.Hover} {
			if len([]rune(s)) > 128 {
				return errors.New("each text on your card has at most 128 characters")
			}
		}
		if in.Badge != "" && discord.FindBadge(in.Badge) == nil {
			return errors.New("that badge doesn't exist")
		}
		if in.Crew < 0 || in.CrewMax > 100 || (in.Crew > 0 && in.CrewMax < in.Crew) {
			return errors.New("the crew size must be at least the number of people aboard, and at most 100")
		}
		if in.Show != "doing" && in.Show != "detail" && in.Show != "name" {
			return errors.New("choose what your short status shows")
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		a.cfg.DiscordOn, a.cfg.DiscordID = in.On, in.ID
		a.cfg.Doing, a.cfg.Detail = strings.TrimSpace(in.Doing), strings.TrimSpace(in.Detail)
		a.cfg.Hover, a.cfg.Badge, a.cfg.Show = strings.TrimSpace(in.Hover), in.Badge, in.Show
		a.cfg.Crew, a.cfg.CrewMax = in.Crew, in.CrewMax
		return a.cfg.save()
	}))
	mux.HandleFunc("POST /clear-stats", post(func(struct{}) error {
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.tracker.Clear()
	}))

	// Other programs and web pages must not read the telemetry, so every
	// request needs the key that only this window was given.
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self'; form-action 'none'; frame-ancestors 'none'; base-uri 'none'")
		if r.Host != a.host {
			http.Error(w, "wrong host", http.StatusForbidden)
			return
		}
		name := "sc_" + a.host[strings.LastIndex(a.host, ":")+1:]
		ck, err := r.Cookie(name)
		if r.URL.Path == "/" && r.URL.Query().Get("key") == a.key {
			http.SetCookie(w, &http.Cookie{Name: name, Value: a.key, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
		} else if err != nil || ck.Value != a.key {
			http.Error(w, "Open StarCompanion from its icon.", http.StatusForbidden)
			return
		}
		if r.Method == http.MethodPost && r.Header.Get("Origin") != "http://"+a.host {
			http.Error(w, "wrong origin", http.StatusForbidden)
			return
		}
		h.Set("X-StarCompanion", a.Version)
		mux.ServeHTTP(w, r)
	})
}

func post[T any](do func(T) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in T
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&in); err != nil {
			http.Error(w, "unreadable request", http.StatusBadRequest)
			return
		}
		if err := do(in); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// events streams snapshots to the window. While one is open the program runs.
func (a *App) events(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	rc := http.NewResponseController(w)
	a.mu.Lock()
	a.viewers++
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.viewers--
		a.leftAt = time.Now()
		a.mu.Unlock()
	}()
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		b, err := a.snapshot()
		if err != nil {
			return
		}
		if _, err := fmt.Fprintf(w, "data: %s\n\n", b); err != nil || rc.Flush() != nil {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
		}
	}
}
