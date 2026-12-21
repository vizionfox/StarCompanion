// Package discord sets a Rich Presence through the Discord app on this computer.
//
// It accepts only a Status, which the player writes. Nothing in this package
// takes game telemetry: section 5 of CIG's Developer Terms keeps telemetry on
// the player's device unless CIG's documentation expressly permits a transfer,
// and it doesn't mention Discord. See docs/discord.md.
package discord

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"time"
)

// Status is text the player chose or typed.
type Status struct {
	Doing  string
	Detail string
	Since  time.Time
}

// Client is a connection to the Discord app.
type Client struct {
	conn io.ReadWriteCloser
	n    int
}

// ErrNotRunning means that no Discord app answered.
var ErrNotRunning = errors.New("Discord isn't running on this PC")

const timeout = 5 * time.Second

// Connect finds the Discord app and introduces appID to it.
func Connect(appID string) (*Client, error) {
	for i := 0; i < 10; i++ {
		conn, err := open(i)
		if err != nil {
			continue
		}
		c := &Client{conn: conn}
		if _, err := c.call(0, map[string]any{"v": 1, "client_id": appID}); err != nil {
			c.Close()
			return nil, err
		}
		return c, nil
	}
	return nil, ErrNotRunning
}

// Set shows s, or clears the presence when s is nil.
func (c *Client) Set(s *Status) error {
	args := map[string]any{"pid": os.Getpid()}
	if s != nil {
		a := map[string]any{"timestamps": map[string]any{"start": s.Since.Unix()}}
		if t := clip(s.Doing); t != "" {
			a["details"] = t
		}
		if t := clip(s.Detail); t != "" {
			a["state"] = t
		}
		args["activity"] = a
	}
	c.n++
	_, err := c.call(1, map[string]any{"cmd": "SET_ACTIVITY", "args": args, "nonce": strconv.Itoa(c.n)})
	return err
}

// Close ends the connection, which also clears the presence.
func (c *Client) Close() { _ = c.conn.Close() }

// clip fits text to Discord's 2 to 128 characters.
func clip(s string) string {
	r := []rune(s)
	if len(r) > 128 {
		r = append(r[:127], '…')
	}
	if len(r) == 1 {
		r = append(r, ' ')
	}
	return string(r)
}

type reply struct {
	Evt     string `json:"evt"`
	Message string `json:"message"`
	Data    struct {
		Message string `json:"message"`
	} `json:"data"`
}

// call writes one message and waits for its answer. Reads and writes take
// turns, because a Windows pipe opened this way can't do both at once.
func (c *Client) call(op uint32, v any) (reply, error) {
	type result struct {
		r   reply
		err error
	}
	done := make(chan result, 1)
	go func() {
		r, err := c.exchange(op, v)
		done <- result{r, err}
	}()
	select {
	case r := <-done:
		return r.r, r.err
	case <-time.After(timeout):
		go c.conn.Close() // may block until the pending read ends
		return reply{}, errors.New("Discord didn't answer")
	}
}

func (c *Client) exchange(op uint32, v any) (reply, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return reply{}, err
	}
	if err := c.write(op, b); err != nil {
		return reply{}, err
	}
	for {
		head := make([]byte, 8)
		if _, err := io.ReadFull(c.conn, head); err != nil {
			return reply{}, err
		}
		op, size := binary.LittleEndian.Uint32(head), binary.LittleEndian.Uint32(head[4:])
		if size > 1<<20 {
			return reply{}, errors.New("Discord sent a message that is too large")
		}
		body := make([]byte, size)
		if _, err := io.ReadFull(c.conn, body); err != nil {
			return reply{}, err
		}
		if op == 3 { // ping
			if err := c.write(4, body); err != nil {
				return reply{}, err
			}
			continue
		}
		var r reply
		if err := json.Unmarshal(body, &r); err != nil {
			return reply{}, err
		}
		if op == 2 {
			return r, fmt.Errorf("Discord refused the application ID: %s", r.Message)
		}
		if r.Evt == "ERROR" {
			return r, fmt.Errorf("Discord refused the status: %s", r.Data.Message)
		}
		return r, nil
	}
}

func (c *Client) write(op uint32, b []byte) error {
	out := binary.LittleEndian.AppendUint32(nil, op)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(b)))
	_, err := c.conn.Write(append(out, b...))
	return err
}
