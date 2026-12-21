package telemetry

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Status is the state of the connection to the game.
type Status string

const (
	NeedPassphrase Status = "need_passphrase"
	Waiting        Status = "waiting"  // nothing answers: game closed or telemetry off
	Rejected       Status = "rejected" // wrong or replaced passphrase
	Connected      Status = "connected"
	Failed         Status = "failed"
)

// PassphraseMax is the longest passphrase that the game accepts.
const PassphraseMax = 128

// CheckPassphrase trims a pasted passphrase and checks it against the game's rules.
func CheckPassphrase(s string) (string, error) {
	s = strings.TrimSpace(s)
	if len(s) > PassphraseMax {
		return "", fmt.Errorf("a passphrase has at most %d characters", PassphraseMax)
	}
	for _, r := range s {
		if r < 0x20 || r > 0x7e {
			return "", errors.New("the passphrase has a character the game doesn't use; copy it from the game options again")
		}
	}
	return s, nil
}

var errRejected = errors.New("the game rejected the passphrase")

const maxFrame = 4 << 20

// Run streams frames until ctx ends, reconnecting after failures. It only
// reads: this program never calls the game's action service. When the game
// rejects the passphrase it returns, since a retry can only fail again.
func Run(ctx context.Context, port int, passphrase string, onStatus func(Status, string), onFrame func(Msg)) {
	if passphrase == "" {
		onStatus(NeedPassphrase, "")
		return
	}
	delay := 2 * time.Second
	for ctx.Err() == nil {
		got := false
		err := stream(ctx, port, passphrase, func(m Msg) {
			if !got {
				got = true
				onStatus(Connected, "")
			}
			onFrame(m)
		})
		if ctx.Err() != nil {
			return
		}
		if got {
			delay = 2 * time.Second
		}
		var op *net.OpError
		switch {
		case errors.Is(err, errRejected):
			onStatus(Rejected, "")
			return
		case err == nil, errors.As(err, &op):
			onStatus(Waiting, "")
		default:
			onStatus(Failed, err.Error())
		}
		select {
		case <-ctx.Done():
		case <-time.After(delay):
		}
		delay = min(delay*3/2, 10*time.Second)
	}
}

// stream makes one TelemetryStream call: gRPC over unencrypted HTTP/2, on
// this computer only.
func stream(ctx context.Context, port int, passphrase string, onFrame func(Msg)) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	proto := new(http.Protocols)
	proto.SetUnencryptedHTTP2(true)
	tr := &http.Transport{
		Protocols:   proto,
		Proxy:       nil,
		DialContext: (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
	}
	defer tr.CloseIdleConnections()

	// An empty request message: no compression flag, length 0.
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		fmt.Sprintf("http://127.0.0.1:%d/%sGameTelemetryService/TelemetryStream", port, strings.Replace(pkg, "/", "", 1)),
		strings.NewReader("\x00\x00\x00\x00\x00"))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/grpc")
	req.Header.Set("TE", "trailers")
	req.Header.Set("User-Agent", "StarCompanion")
	req.Header.Set("Authorization", "Bearer "+passphrase)

	// A stream that goes silent is dropped, so the app can't hang on it.
	idle := time.AfterFunc(15*time.Second, cancel)
	defer idle.Stop()

	res, err := tr.RoundTrip(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("the telemetry port answered with HTTP %d; another program may be using it", res.StatusCode)
	}
	if res.Header.Get("Grpc-Status") != "" {
		return grpcError(res.Header)
	}
	head := make([]byte, 5)
	for {
		if _, err := io.ReadFull(res.Body, head); err != nil {
			if res.Trailer.Get("Grpc-Status") != "" {
				return grpcError(res.Trailer)
			}
			if errors.Is(err, io.EOF) {
				return nil
			}
			return &net.OpError{Op: "read", Err: err} // the game closed or crashed
		}
		if head[0] != 0 {
			return errors.New("the game sent a compressed frame, which this version can't read")
		}
		size := binary.BigEndian.Uint32(head[1:])
		if size > maxFrame {
			return errors.New("the game sent a frame that is too large")
		}
		body := make([]byte, size)
		if _, err := io.ReadFull(res.Body, body); err != nil {
			return &net.OpError{Op: "read", Err: err}
		}
		idle.Reset(15 * time.Second)
		m, err := Decode(body)
		if err != nil {
			return fmt.Errorf("can't read the game's telemetry; StarCompanion may need an update for this patch (%w)", err)
		}
		onFrame(m)
	}
}

func grpcError(h http.Header) error {
	code, _ := strconv.Atoi(h.Get("Grpc-Status"))
	text, _ := url.PathUnescape(h.Get("Grpc-Message"))
	switch code {
	case 0:
		return nil
	case 16:
		return errRejected
	case 14:
		return errors.New("the game has no telemetry passphrase yet; turn Game Telemetry off and on in the game options")
	}
	return fmt.Errorf("the game ended the stream (code %d: %s)", code, text)
}
