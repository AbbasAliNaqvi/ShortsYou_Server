package workspace

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/AbbasAliNaqvi/ShortsYou_Server/internal/auth"
	"github.com/AbbasAliNaqvi/ShortsYou_Server/internal/models"
	"github.com/AbbasAliNaqvi/ShortsYou_Server/internal/repository"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"golang.org/x/net/websocket"
	"golang.org/x/time/rate"
)

const presenceChannel = "shortsyou:presence:v1"

type Event struct {
	Source    string  `json:"source,omitempty"`
	Type      string  `json:"type"`
	Workspace string  `json:"workspace"`
	Session   string  `json:"session"`
	UserID    string  `json:"userId"`
	Name      string  `json:"name"`
	Page      string  `json:"page"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	Visible   bool    `json:"visible"`
}
type peer struct {
	conn      *websocket.Conn
	workspace string
	out       chan Event
}

// Presence uses a separate Redis pool and bounded queues. Cursor traffic never
// waits behind video jobs and slow clients never block other participants.
type UserLookup interface {
	FindByID(context.Context, string) (*models.User, error)
}
type Presence struct {
	store   Access
	users   UserLookup
	redis   *redis.Client
	secret  string
	origins []string
	mu      sync.Mutex
	peers   map[string]*peer
	pending map[string]Event
	source  string

	cancel context.CancelFunc
}

func NewPresence(store *Store, users *repository.UserRepository, client *redis.Client, secret string, origins []string) *Presence {
	opts := *client.Options()
	opts.PoolSize = 3
	opts.MinIdleConns = 0
	opts.ReadTimeout = 2 * time.Second
	opts.WriteTimeout = 2 * time.Second
	ctx, cancel := context.WithCancel(context.Background())
	p := &Presence{store: store, users: users, redis: redis.NewClient(&opts), secret: secret, origins: origins, peers: map[string]*peer{}, pending: map[string]Event{}, source: randomSession(), cancel: cancel}
	go p.relay(ctx)
	go p.publisher(ctx)
	return p
}
func (p *Presence) Close() {
	p.cancel()
	p.mu.Lock()
	connections := make([]*websocket.Conn, 0, len(p.peers))
	for _, peer := range p.peers {
		connections = append(connections, peer.conn)
	}
	p.mu.Unlock()
	for _, conn := range connections {
		if conn != nil {
			_ = conn.Close()
		}
	}
	_ = p.redis.Close()
}
func randomSession() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
func (p *Presence) deliver(e Event) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for session, peer := range p.peers {
		if peer.workspace == e.Workspace && session != e.Session {
			select {
			case peer.out <- e:
			default: // discard oldest instead of delaying current movement
				select {
				case <-peer.out:
				default:
				}
				select {
				case peer.out <- e:
				default:
				}
			}
		}
	}
}
func (p *Presence) relay(ctx context.Context) {
	sub := p.redis.Subscribe(ctx, presenceChannel)
	defer sub.Close()
	for ctx.Err() == nil {
		msg, err := sub.ReceiveMessage(ctx)
		if err != nil {
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
			continue
		}
		var e Event
		if json.Unmarshal([]byte(msg.Payload), &e) == nil && e.Source != p.source {
			p.deliver(e)
		}
	}
}
func (p *Presence) publisher(ctx context.Context) {
	tick := time.NewTicker(66 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			p.mu.Lock()
			batch := p.pending
			p.pending = map[string]Event{}
			p.mu.Unlock()
			if len(batch) == 0 {
				continue
			}
			timeout, cancel := context.WithTimeout(ctx, 2*time.Second)
			pipe := p.redis.Pipeline()
			for _, e := range batch {
				payload, _ := json.Marshal(e)
				pipe.Publish(timeout, presenceChannel, payload)
			}
			_, _ = pipe.Exec(timeout)
			cancel()
		}
	}
}
func (p *Presence) emit(e Event) {
	e.Source = p.source
	p.deliver(e) // same-server peers do not incur a Redis round trip
	key := e.Workspace + ":" + e.Session
	if e.Type == "changed" {
		key = e.Workspace + ":changed"
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.pending) < 1024 {
		p.pending[key] = e
	} // coalesce stale positions during slow Redis calls
}
func (p *Presence) Changed() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		if c.Request.Method != "GET" && c.Writer.Status() < 300 && !c.IsAborted() {
			p.emit(Event{Type: "changed", Workspace: OwnerID(c), UserID: c.GetString("userID")})
		}
	}
}
func (p *Presence) Serve(c *gin.Context) {
	server := websocket.Server{
		Handshake: func(cfg *websocket.Config, r *http.Request) error {
			origin := r.Header.Get("Origin")
			for _, allowed := range p.origins {
				if allowed == origin && origin != "" {
					return nil
				}
			}
			return errors.New("origin denied")
		},
		Handler: p.connect,
	}
	server.ServeHTTP(c.Writer, c.Request)
}
func (p *Presence) connect(ws *websocket.Conn) {
	defer ws.Close()
	ws.MaxPayloadBytes = 2048
	_ = ws.SetDeadline(time.Now().Add(5 * time.Second))
	var hello struct {
		Token     string `json:"token"`
		Workspace string `json:"workspace"`
	}
	if websocket.JSON.Receive(ws, &hello) != nil {
		return
	}
	claims, err := auth.ValidateToken(hello.Token, p.secret)
	if err != nil {
		return
	}
	if hello.Workspace == "" {
		hello.Workspace = claims.UserID
	}
	ctx, cancel := context.WithCancel(ws.Request().Context())
	defer cancel()
	authCtx, authCancel := context.WithTimeout(ctx, 5*time.Second)
	defer authCancel()
	role, err := p.store.Role(authCtx, hello.Workspace, claims.UserID)
	if err != nil || role == "" {
		return
	}
	user, err := p.users.FindByID(authCtx, claims.UserID)
	if err != nil || user == nil {
		return
	}
	b := make([]byte, 16)
	if _, err = rand.Read(b); err != nil {
		return
	}
	session := hex.EncodeToString(b)
	peer := &peer{conn: ws, workspace: hello.Workspace, out: make(chan Event, 32)}
	p.mu.Lock()
	count := 0
	for _, other := range p.peers {
		if other.workspace == hello.Workspace {
			count++
		}
	}
	if count >= 32 || len(p.peers) >= 1000 {
		p.mu.Unlock()
		return
	}
	p.peers[session] = peer
	p.mu.Unlock()
	defer func() {
		p.mu.Lock()
		delete(p.peers, session)
		p.mu.Unlock()
		p.emit(Event{Type: "leave", Workspace: hello.Workspace, Session: session})
	}()
	_ = ws.SetDeadline(time.Time{})
	_ = ws.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if websocket.JSON.Send(ws, gin.H{"type": "ready", "session": session}) != nil {
		return
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer ws.Close()
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case e := <-peer.out:
				_ = ws.SetWriteDeadline(time.Now().Add(3 * time.Second))
				if websocket.JSON.Send(ws, e) != nil {
					return
				}
			case <-ticker.C:
				check, cancel := context.WithTimeout(ctx, 3*time.Second)
				currentRole, err := p.store.Role(check, hello.Workspace, claims.UserID)
				cancel()
				if err != nil {
					return
				}
				if currentRole == "" || currentRole != role || (claims.ExpiresAt != nil && time.Now().After(claims.ExpiresAt.Time)) {
					_ = ws.SetWriteDeadline(time.Now().Add(time.Second))
					_ = websocket.JSON.Send(ws, gin.H{"type": "access_lost"})
					return
				}
				_ = ws.SetWriteDeadline(time.Now().Add(3 * time.Second))
				if websocket.JSON.Send(ws, gin.H{"type": "heartbeat"}) != nil {
					return
				}
			}
		}
	}()
	defer func() { cancel(); <-done }()
	limiter := rate.NewLimiter(20, 25)
	for {
		_ = ws.SetReadDeadline(time.Now().Add(35 * time.Second))
		var e Event
		if websocket.JSON.Receive(ws, &e) != nil {
			return
		}
		if !limiter.Allow() {
			continue
		}
		if e.Type != "cursor" || len(e.Page) > 200 || !strings.HasPrefix(e.Page, "/") || math.IsNaN(e.X) || math.IsNaN(e.Y) || math.IsInf(e.X, 0) || math.IsInf(e.Y, 0) || e.X < 0 || e.X > 1 || e.Y < 0 || e.Y > 1 {
			continue
		}
		e.Workspace = hello.Workspace
		e.Session = session
		e.UserID = claims.UserID
		e.Name = user.Name
		p.emit(e)
	}
}
