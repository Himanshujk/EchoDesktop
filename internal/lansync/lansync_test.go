package lansync

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type fakeHandler struct {
	state    PeerState
	episodes []EpisodeDTO
}

func (f *fakeHandler) GetState() PeerState { return f.state }
func (f *fakeHandler) ApplyControl(cmd ControlCommand) PeerState {
	switch cmd.Action {
	case "play":
		f.state.Playing = true
	case "pause":
		f.state.Playing = false
	case "seek":
		f.state.PositionMs = cmd.PositionMs
	case "volume":
		f.state.Volume = cmd.Volume
	}
	return f.state
}

func (f *fakeHandler) ApplyHandoff(payload HandoffPayload) PeerState {
	f.state.Queue = payload.Items
	f.state.Index = payload.Index
	f.state.PositionMs = payload.PositionMs
	f.state.Source = payload.Source
	f.state.Playing = payload.PlayImmediately
	f.episodes = MergeEpisodeLists(f.episodes, payload.Episodes)
	return f.state
}

func (f *fakeHandler) MergeEpisodes(episodes []EpisodeDTO) []EpisodeDTO {
	f.episodes = MergeEpisodeLists(f.episodes, episodes)
	return f.episodes
}
func (f *fakeHandler) OnPeersChanged([]Peer)        {}
func (f *fakeHandler) OnPairStart(PairStartPayload) {}
func (f *fakeHandler) OnPairVerify(PairVerifyRequest) PairVerifyResponse {
	return PairVerifyResponse{OK: true}
}
func (f *fakeHandler) OnUnpair(string)                         {}
func (f *fakeHandler) BuildSyncBundle() SyncBundle             { return SyncBundle{} }
func (f *fakeHandler) ApplySyncBundle(b SyncBundle) SyncBundle { return b }

func TestMDNSPacketRoundtrip(t *testing.T) {
	pkt := buildServiceResponse(
		ServiceType,
		"EchoMusic-abc123._echomusic._tcp.local.",
		"echomusic-abc123.local.",
		42420,
		net.IPv4(192, 168, 1, 55),
		map[string]string{
			"id":       "abc123",
			"name":     "Pixel 7a",
			"platform": "android",
			"version":  "1",
		},
	)

	msg, err := parseDNSMessage(pkt)
	if err != nil {
		t.Fatalf("parseDNSMessage failed: %v", err)
	}
	if !msg.isResponse {
		t.Fatal("expected response packet")
	}

	svc := newMDNSService("desktop-1", "MacBook", "desktop", 50000, nil)
	svc.handlePacket(nil, &net.UDPAddr{IP: net.IPv4(192, 168, 1, 55), Port: 5353}, pkt)

	peers := svc.Peers()
	if len(peers) != 1 {
		t.Fatalf("expected 1 peer, got %d", len(peers))
	}
	if peers[0].ID != "abc123" || peers[0].Name != "Pixel 7a" || peers[0].Platform != "android" || peers[0].Port != 42420 {
		t.Fatalf("unexpected peer: %+v", peers[0])
	}
}

func TestHTTPControlHandoffAndEpisodeSync(t *testing.T) {
	h := &fakeHandler{
		state: PeerState{
			DeviceID:   "desk-1",
			DeviceName: "Mac",
			Platform:   "desktop",
			Volume:     0.5,
		},
		episodes: []EpisodeDTO{{VideoID: "ep1", PositionMs: 30000, UpdatedAt: 100}},
	}
	mgr := NewManager("desk-1", "Mac", "desktop", h)
	mgr.SetAuth(func() (string, string) { return "desk-1", "secret-token" })
	if err := mgr.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer mgr.Stop()

	peer := Peer{ID: "desk-1", Name: "Mac", Host: "127.0.0.1", Port: mgr.Port(), LastSeen: time.Now()}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	st, err := mgr.SendControl(ctx, peer, ControlCommand{Action: "volume", Volume: 0.85})
	if err != nil || st.Volume != 0.85 {
		t.Fatalf("volume control failed: st=%+v err=%v", st, err)
	}

	st, err = mgr.SendHandoff(ctx, peer, HandoffPayload{
		Items:           []TrackDTO{{VideoID: "song1", Title: "Hello", Artist: "Adele"}},
		Index:           0,
		PositionMs:      42500,
		PlayImmediately: true,
		Episodes:        []EpisodeDTO{{VideoID: "ep1", PositionMs: 90000, UpdatedAt: 200}},
	})
	if err != nil || !st.Playing || st.PositionMs != 42500 || len(st.Queue) != 1 {
		t.Fatalf("handoff failed: st=%+v err=%v", st, err)
	}

	merged, err := mgr.SyncEpisodes(ctx, peer, []EpisodeDTO{{VideoID: "ep2", PositionMs: 12000, UpdatedAt: 150}})
	if err != nil || len(merged) != 2 {
		t.Fatalf("episode sync failed: merged=%+v err=%v", merged, err)
	}
}

// rawClient never reuses a connection: every test manager prefers the same port,
// so a pooled connection to a previous test's server would be reset.
var rawClient = &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}

func startAuthManager(t *testing.T, peerID, token string) (*Manager, string) {
	t.Helper()
	mgr := NewManager("desk-1", "Mac", "desktop", &fakeHandler{})
	mgr.SetAuth(func() (string, string) { return peerID, token })
	if err := mgr.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(mgr.Stop)
	return mgr, fmt.Sprintf("http://127.0.0.1:%d", mgr.Port())
}

func TestProtectedRoutesRequirePairToken(t *testing.T) {
	routes := []struct{ method, path string }{
		{http.MethodGet, "/v1/state"},
		{http.MethodPost, "/v1/control"},
		{http.MethodPost, "/v1/handoff"},
		{http.MethodPost, "/v1/episodes/sync"},
		{http.MethodPost, "/v1/sync"},
		{http.MethodPost, "/v1/pair/unpair"},
	}
	cases := []struct {
		name   string
		want   string // token the server holds
		header string
		status int
	}{
		{"no header", "tok", "", http.StatusUnauthorized},
		{"wrong token", "tok", "Bearer nope", http.StatusUnauthorized},
		{"wrong scheme", "tok", "Basic tok", http.StatusUnauthorized},
		{"bare token", "tok", "tok", http.StatusUnauthorized},
		{"nothing paired rejects empty bearer", "", "Bearer ", http.StatusUnauthorized},
		{"nothing paired rejects any bearer", "", "Bearer tok", http.StatusUnauthorized},
		{"correct token", "tok", "Bearer tok", http.StatusOK},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, base := startAuthManager(t, "phone-1", c.want)
			for _, r := range routes {
				req, err := http.NewRequest(r.method, base+r.path, strings.NewReader("{}"))
				if err != nil {
					t.Fatal(err)
				}
				if c.header != "" {
					req.Header.Set("Authorization", c.header)
				}
				resp, err := rawClient.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				resp.Body.Close()
				if resp.StatusCode != c.status {
					t.Errorf("%s %s: status %d, want %d", r.method, r.path, resp.StatusCode, c.status)
				}
			}
		})
	}
}

func TestPairingRoutesStayOpen(t *testing.T) {
	_, base := startAuthManager(t, "", "")
	for _, path := range []string{"/v1/pair/start", "/v1/pair/verify"} {
		resp, err := rawClient.Post(base+path, "application/json", strings.NewReader("{}"))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("%s: status %d, want 200 without a token", path, resp.StatusCode)
		}
	}
}

func TestTokenIsSentOnlyToPairedPeer(t *testing.T) {
	got := make(chan string, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got <- r.Header.Get("Authorization")
		writeJSON(w, PeerState{})
	}))
	defer srv.Close()
	addr := srv.Listener.Addr().(*net.TCPAddr)

	mgr := NewManager("desk-1", "Mac", "desktop", &fakeHandler{})
	mgr.SetAuth(func() (string, string) { return "phone-1", "tok" })
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	cases := []struct{ name, peerID, want string }{
		{"paired peer gets the token", "phone-1", "Bearer tok"},
		{"stranger gets nothing", "rogue-9", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			peer := Peer{ID: c.peerID, Host: "127.0.0.1", Port: addr.Port}
			if _, err := mgr.FetchState(ctx, peer); err != nil {
				t.Fatal(err)
			}
			if h := <-got; h != c.want {
				t.Errorf("Authorization = %q, want %q", h, c.want)
			}
		})
	}
}

func TestSendUnpairUsesExplicitToken(t *testing.T) {
	got := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got <- r.Header.Get("Authorization")
		writeJSON(w, map[string]any{"ok": true})
	}))
	defer srv.Close()
	addr := srv.Listener.Addr().(*net.TCPAddr)

	mgr := NewManager("desk-1", "Mac", "desktop", &fakeHandler{})
	mgr.SetAuth(func() (string, string) { return "", "" }) // pairing already cleared locally
	peer := Peer{ID: "phone-1", Host: "127.0.0.1", Port: addr.Port}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := mgr.SendUnpair(ctx, peer, "desk-1", "old-token"); err != nil {
		t.Fatal(err)
	}
	if h := <-got; h != "Bearer old-token" {
		t.Errorf("Authorization = %q, want the explicit token", h)
	}
}

// slowSyncHandler answers /v1/sync late, like a phone that has to apply a big bundle and
// read its own database before it can reply.
type slowSyncHandler struct {
	*fakeHandler
	delay time.Duration
}

func (h *slowSyncHandler) ApplySyncBundle(b SyncBundle) SyncBundle {
	time.Sleep(h.delay)
	return b
}

func TestSendSyncWaitsForASlowPeer(t *testing.T) {
	h := &slowSyncHandler{fakeHandler: &fakeHandler{}, delay: 1500 * time.Millisecond}
	mgr := NewManager("desk-1", "Mac", "desktop", h)
	mgr.SetAuth(func() (string, string) { return "desk-1", "secret-token" })
	if err := mgr.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer mgr.Stop()

	peer := Peer{ID: "desk-1", Name: "Mac", Host: "127.0.0.1", Port: mgr.Port(), LastSeen: time.Now()}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if _, err := mgr.SendSync(ctx, peer, SyncBundle{}); err != nil {
		t.Fatalf("a peer that takes 1.5s to answer must still be waited for: %v", err)
	}
}
