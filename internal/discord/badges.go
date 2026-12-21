package discord

// Badge is a small picture that the player can put on their card.
type Badge struct {
	Key   string `json:"key"`
	Label string `json:"label"` // hover text
	Text  string `json:"text"`  // suggested first line
}

// Badges are the pictures in assets/discord, in the order the window shows them.
var Badges = []Badge{
	{"flying", "Flying", "Flying"},
	{"quantum", "Quantum travel", "In quantum travel"},
	{"eva", "EVA", "On an EVA"},
	{"foot", "On foot", "Exploring on foot"},
	{"driving", "Driving", "Driving"},
	{"turret", "Turret", "Manning a turret"},
	{"mining", "Mining", "Mining"},
	{"salvaging", "Salvaging", "Salvaging"},
	{"hauling", "Hauling", "Hauling cargo"},
	{"bounty", "Bounty hunting", "Bounty hunting"},
	{"combat", "Combat", "In a fight"},
	{"trading", "Trading", "Trading"},
	{"exploring", "Exploring", "Exploring"},
	{"crew", "Crew", "Looking for crew"},
	{"medical", "Medical", "Rescuing people"},
	{"racing", "Racing", "Racing"},
}

// FindBadge returns the badge with this key, or nil.
func FindBadge(key string) *Badge {
	for i := range Badges {
		if Badges[i].Key == key {
			return &Badges[i]
		}
	}
	return nil
}

// Discord loads pictures from the web, so these files must stay at this
// address: released versions of the program point to them.
const artURL = "https://raw.githubusercontent.com/vizionfox/StarCompanion/main/assets/discord/"
