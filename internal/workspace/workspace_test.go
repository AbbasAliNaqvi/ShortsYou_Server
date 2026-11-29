package workspace

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

const actor = "111111111111111111111111"
const owner = "222222222222222222222222"

type accessStub struct {
	role string
	err  error
}

func (s accessStub) Role(_ context.Context, o, a string) (string, error) {
	if o == a {
		return "owner", nil
	}
	return s.role, s.err
}
func TestWorkspaceAuthorization(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tt := range []struct {
		name, method, path, selected, role string
		err                                error
		status                             int
	}{
		{"personal unchanged", "POST", "/api/v1/videos/ingest", "", "", nil, 200},
		{"editor content", "POST", "/api/v1/videos/ingest", owner, "editor", nil, 200},
		{"viewer reads", "GET", "/api/v1/clips", owner, "viewer", nil, 200},
		{"viewer cannot edit", "PATCH", "/api/v1/clips/:id", owner, "viewer", nil, 403},
		{"revoked cannot read", "GET", "/api/v1/clips", owner, "", nil, 403},
		{"cannot forge owner", "GET", "/api/v1/clips", owner, "", nil, 403},
		{"malformed workspace", "GET", "/api/v1/clips", "not-an-id", "editor", nil, 400},
		{"database failure fails closed", "GET", "/api/v1/clips", owner, "", errors.New("offline"), 503},
		{"editor cannot connect telegram", "POST", "/api/v1/integrations/telegram/connect", owner, "editor", nil, 403},
		{"editor cannot read personal integration", "GET", "/api/v1/integrations/telegram", owner, "editor", nil, 403},
		{"editor cannot change channel", "PUT", "/api/v1/channels/:channelId/studio", owner, "editor", nil, 403},
		{"editor cannot sync owner OAuth", "POST", "/api/v1/videos/sync", owner, "editor", nil, 403},
		{"editor cannot view admin", "GET", "/api/v1/admin/key-health", owner, "editor", nil, 403},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := gin.New()
			r.Use(func(c *gin.Context) { c.Set("userID", actor) }, Middleware(accessStub{tt.role, tt.err}))
			r.Handle(tt.method, tt.path, func(c *gin.Context) {
				if c.GetString("userID") != actor {
					t.Error("actor identity was overwritten")
				}
				want := tt.selected
				if want == "" {
					want = actor
				}
				if OwnerID(c) != want {
					t.Errorf("wrong content owner: %s", OwnerID(c))
				}
				c.Status(200)
			})
			req := httptest.NewRequest(tt.method, tt.path, nil)
			req.Header.Set("X-Workspace-ID", tt.selected)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != tt.status {
				t.Fatalf("status %d, want %d: %s", w.Code, tt.status, w.Body.String())
			}
		})
	}
}
func TestPresenceIsolationAndBackpressure(t *testing.T) {
	p := &Presence{source: "server-a", peers: map[string]*peer{}, pending: map[string]Event{}}
	self := &peer{workspace: owner, out: make(chan Event, 1)}
	teammate := &peer{workspace: owner, out: make(chan Event, 1)}
	stranger := &peer{workspace: actor, out: make(chan Event, 1)}
	p.peers["self"] = self
	p.peers["teammate"] = teammate
	p.peers["stranger"] = stranger
	for i := 0; i < 10000; i++ {
		p.emit(Event{Type: "cursor", Workspace: owner, Session: "self", X: float64(i)})
	}
	if len(self.out) != 0 || len(stranger.out) != 0 {
		t.Fatal("presence leaked across identities or workspaces")
	}
	if len(p.pending) != 1 {
		t.Fatal("stale positions were not coalesced")
	}
	if e := <-teammate.out; e.X != 9999 {
		t.Fatalf("slow peer received stale position: %v", e.X)
	}
	if p.pending[owner+":self"].Source != "server-a" {
		t.Fatal("relay lacks origin protection")
	}
}
