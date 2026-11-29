package workspace

import (
	"context"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AbbasAliNaqvi/ShortsYou_Server/internal/auth"
	"github.com/AbbasAliNaqvi/ShortsYou_Server/internal/models"
	"github.com/gin-gonic/gin"
	"golang.org/x/net/websocket"
)

type liveAccess struct{ revoked atomic.Bool }

func (a *liveAccess) Role(_ context.Context, o, u string) (string, error) {
	if o == u {
		return "owner", nil
	}
	if o == owner && u == actor && !a.revoked.Load() {
		return "editor", nil
	}
	return "", nil
}

type usersStub struct{}

func (usersStub) FindByID(_ context.Context, id string) (*models.User, error) {
	return &models.User{Name: "Verified " + id}, nil
}
func TestLivePresenceAuthenticatesAndRevokes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	access := &liveAccess{}
	p := &Presence{store: access, users: usersStub{}, secret: "test-secret", origins: []string{"http://studio.test"}, source: "test-server", peers: map[string]*peer{}, pending: map[string]Event{}}
	r := gin.New()
	r.GET("/presence", p.Serve)
	server := httptest.NewServer(r)
	defer server.Close()
	connect := func(userID, workspaceID string) *websocket.Conn {
		t.Helper()
		ws, err := websocket.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/presence", "", "http://studio.test")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { ws.Close() })
		token, _ := auth.GenerateToken(userID, userID+"@test.local", "test-secret", 1)
		if err := websocket.JSON.Send(ws, map[string]string{"token": token, "workspace": workspaceID}); err != nil {
			t.Fatal(err)
		}
		ws.SetReadDeadline(time.Now().Add(2 * time.Second))
		var ready map[string]any
		if err := websocket.JSON.Receive(ws, &ready); err != nil || ready["type"] != "ready" {
			t.Fatalf("not ready: %v %v", ready, err)
		}
		return ws
	}
	ownerSocket := connect(owner, owner)
	editorSocket := connect(actor, owner)
	// An authenticated editor cannot choose the broadcast identity or destination.
	err := websocket.JSON.Send(editorSocket, Event{Type: "cursor", Workspace: actor, UserID: owner, Name: "Spoofed", Page: "/clips", X: .25, Y: .75, Visible: true})
	if err != nil {
		t.Fatal(err)
	}
	var event Event
	if err := websocket.JSON.Receive(ownerSocket, &event); err != nil {
		t.Fatal(err)
	}
	if event.Workspace != owner || event.UserID != actor || event.Name != "Verified "+actor {
		t.Fatalf("untrusted identity accepted: %+v", event)
	}
	access.revoked.Store(true)
	editorSocket.SetReadDeadline(time.Now().Add(8 * time.Second))
	var message map[string]any
	if err := websocket.JSON.Receive(editorSocket, &message); err != nil {
		t.Fatal(err)
	}
	if message["type"] != "access_lost" {
		t.Fatalf("revoked connection kept alive: %v", message)
	}
}
func TestPresenceRejectsUntrustedOrigin(t *testing.T) {
	p := &Presence{origins: []string{"http://studio.test"}}
	r := gin.New()
	r.GET("/presence", p.Serve)
	s := httptest.NewServer(r)
	defer s.Close()
	ws, err := websocket.Dial("ws"+strings.TrimPrefix(s.URL, "http")+"/presence", "", "http://evil.test")
	if err == nil {
		ws.Close()
		t.Fatal("untrusted websocket origin accepted")
	}
}
