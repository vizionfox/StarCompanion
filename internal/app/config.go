package app

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/vizionfox/StarCompanion/internal/discord"
	"github.com/vizionfox/StarCompanion/internal/stats"
	"github.com/vizionfox/StarCompanion/internal/winsys"
)

const defaultPort = 2942

// config is saved in %AppData%\StarCompanion, never next to the program.
type config struct {
	Port      int    `json:"port"`
	Secret    []byte `json:"passphrase_protected,omitempty"` // encrypted for this Windows user
	DiscordOn bool   `json:"discord_on"`
	DiscordID string `json:"discord_application_id"` // empty for StarCompanion's own
	Doing     string `json:"discord_doing"`
	Detail    string `json:"discord_detail"`
	Hover     string `json:"discord_hover"`
	Badge     string `json:"discord_badge"`
	Crew      int    `json:"discord_crew"`
	CrewMax   int    `json:"discord_crew_max"`
	Show      string `json:"discord_show"`

	passphrase string
	path       string
}

func loadConfig(dir string) config {
	c := config{Show: "doing", path: filepath.Join(dir, "config.json")}
	if b, err := os.ReadFile(c.path); err == nil {
		if json.Unmarshal(b, &c) != nil {
			_ = os.Rename(c.path, c.path+".unreadable")
		}
	}
	if c.Port < 1024 || c.Port > 65535 {
		c.Port = defaultPort
	}
	if c.DiscordID == discord.DefaultAppID {
		c.DiscordID = ""
	}
	if len(c.Secret) > 0 {
		if p, err := winsys.Unprotect(c.Secret); err == nil {
			c.passphrase = string(p)
		}
	}
	return c
}

func (c *config) save() error {
	b, err := json.MarshalIndent(c, "", " ")
	if err != nil {
		return err
	}
	return stats.WriteFile(c.path, b)
}

// setPassphrase keeps p for this run and, if Windows can encrypt it, for the
// next ones. It is never written in clear text.
func (c *config) setPassphrase(p string) {
	c.passphrase, c.Secret = p, nil
	if p != "" {
		c.Secret, _ = winsys.Protect([]byte(p))
	}
}
