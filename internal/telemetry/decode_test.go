package telemetry

import (
	"encoding/hex"
	"testing"
)

func TestDecode(t *testing.T) {
	// header{sequence 7}, game{state IN_GAME, unknown field 99 = 1},
	// vehicle.state.shields{level 0.5, packed faces [1, 0.25]}
	shields := "0d0000003f" + "12080000803f0000803e" // 15 bytes
	state := "520f" + shields                        // 17 bytes
	vehicle := "1a13" + "1211" + state
	b, err := hex.DecodeString("0a020807" + "4a050803980601" + vehicle)
	if err != nil {
		t.Fatal(err)
	}
	m, err := Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := m.Msg("header").Num("sequence"); n != 7 {
		t.Error("sequence", n)
	}
	if m.Msg("game").Str("state") != "in_game" {
		t.Error("state", m.Msg("game"))
	}
	v := m.Msg("vehicle", "state")
	if f := v.Msg("shields")["faces"].([]any); len(f) != 2 || f[1] != 0.25 {
		t.Error("faces", f)
	}
	if _, ok := v.Num("health"); ok {
		t.Error("an unset optional field must stay absent")
	}
	if m.Msg("actor") != nil {
		t.Error("actor must be absent")
	}
	for i := range b { // no cut-off point may crash the decoder
		_, _ = Decode(b[:i])
	}
}

func FuzzDecode(f *testing.F) {
	f.Add([]byte{0x0a, 2, 8, 7})
	f.Fuzz(func(t *testing.T, b []byte) { _, _ = Decode(b) })
}

func TestContractCache(t *testing.T) {
	var c ContractCache
	frame := func(rev float64, d Msg) Msg {
		k := Msg{"revision": rev}
		if d != nil {
			k["details"] = d
		}
		return Msg{"actor": Msg{"state": Msg{"tracked_contract": k}}}
	}
	c.Apply(frame(1, Msg{"title": "A"}))
	f := frame(1, nil)
	c.Apply(f)
	if f.Msg("actor", "state", "tracked_contract", "details").Str("title") != "A" {
		t.Error("details not kept")
	}
	f = frame(2, nil)
	c.Apply(f)
	if f.Msg("actor", "state", "tracked_contract", "details") != nil {
		t.Error("old details shown for a new revision")
	}
}

func TestCheckPassphrase(t *testing.T) {
	if p, err := CheckPassphrase(" abc 1\n"); err != nil || p != "abc 1" {
		t.Error(p, err)
	}
	if _, err := CheckPassphrase("caf\u00e9"); err == nil {
		t.Error("accepted a character the game refuses")
	}
}
