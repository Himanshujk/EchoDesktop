package app

import (
	"strings"
	"testing"
	"time"

	"github.com/EchoMusicApp/Echo-Music/internal/lansync"
)

func hostPairing(code string) *hostPairState {
	return &hostPairState{
		open:      true,
		peer:      lansync.Peer{ID: "phone-1", Name: "Phone"},
		code:      code,
		expiresAt: time.Now().Add(time.Minute),
	}
}

func TestPairVerifyBurnsCodeAfterRepeatedMisses(t *testing.T) {
	a := newTestApp(t)
	a.hostPair = hostPairing("123456")
	wrong := lansync.PairVerifyRequest{DeviceID: "phone-1", Code: "000000"}

	for i := 1; i < maxPairAttempts; i++ {
		resp := a.handleDesktopPairVerify(wrong)
		if resp.OK || !strings.Contains(resp.Error, "Incorrect") {
			t.Fatalf("miss %d: resp = %+v", i, resp)
		}
	}
	if resp := a.handleDesktopPairVerify(wrong); resp.OK || !strings.Contains(resp.Error, "Too many") {
		t.Fatalf("final miss: resp = %+v", resp)
	}
	if a.hostPair != nil {
		t.Fatal("code should be burned after the last allowed miss")
	}

	// The right code no longer works: the attacker has to wait for a fresh one.
	resp := a.handleDesktopPairVerify(lansync.PairVerifyRequest{DeviceID: "phone-1", Code: "123456"})
	if resp.OK || a.settings.PairToken != "" {
		t.Fatalf("burned code was accepted: resp = %+v", resp)
	}
}

func TestPairVerifySuccessPublishesToken(t *testing.T) {
	a := newTestApp(t)
	a.hostPair = hostPairing("123456")

	resp := a.handleDesktopPairVerify(lansync.PairVerifyRequest{DeviceID: "phone-1", DeviceName: "Phone", Code: " 123456 "})
	if !resp.OK || resp.PairToken == "" {
		t.Fatalf("resp = %+v", resp)
	}
	c := a.lanAuth.Load()
	if c == nil || c.peerID != "phone-1" || c.token != resp.PairToken {
		t.Fatalf("lanAuth = %+v, want phone-1 with the issued token", c)
	}
}

func TestUnpairPeerRevokesToken(t *testing.T) {
	a := newTestApp(t)
	a.settings.PairedPeerID, a.settings.PairToken = "phone-1", "tok"
	a.publishLANAuth()

	a.unpairPeer(lansync.Peer{ID: "phone-1", Name: "Phone"})

	if c := a.lanAuth.Load(); c == nil || c.token != "" || c.peerID != "" {
		t.Fatalf("lanAuth = %+v, want empty after unpair", c)
	}
}
