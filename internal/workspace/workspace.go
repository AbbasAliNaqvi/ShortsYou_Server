// Package workspace separates the authenticated actor from the content owner.
package workspace

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type Member struct {
	ID        string    `bson:"_id" json:"id"`
	Owner     string    `bson:"owner" json:"owner"`
	Email     string    `bson:"email" json:"email"`
	UserID    string    `bson:"userId,omitempty" json:"userId,omitempty"`
	Role      string    `bson:"role" json:"role"`
	CreatedAt time.Time `bson:"createdAt" json:"createdAt"`
}
type Store struct{ Col *mongo.Collection }

func NormalizeEmail(s string) string { return strings.ToLower(strings.TrimSpace(s)) }
func (s *Store) Claim(ctx context.Context, userID, email string) error {
	_, err := s.Col.UpdateMany(ctx, bson.M{"email": NormalizeEmail(email), "userId": bson.M{"$exists": false}}, bson.M{"$set": bson.M{"userId": userID}})
	return err
}
func (s *Store) Role(ctx context.Context, owner, actor string) (string, error) {
	if owner == actor {
		return "owner", nil
	}
	var m Member
	err := s.Col.FindOne(ctx, bson.M{"owner": owner, "userId": actor}).Decode(&m)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return "", nil
	}
	return m.Role, err
}
func (s *Store) List(ctx context.Context, filter bson.M) ([]Member, error) {
	cur, err := s.Col.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "createdAt", Value: 1}}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	rows := []Member{}
	err = cur.All(ctx, &rows)
	return rows, err
}
func (s *Store) Grant(ctx context.Context, owner, email, role string) error {
	email = NormalizeEmail(email)
	_, err := s.Col.UpdateByID(ctx, owner+":"+email, bson.M{"$set": bson.M{"role": role}, "$setOnInsert": bson.M{"owner": owner, "email": email, "createdAt": time.Now()}}, options.Update().SetUpsert(true))
	return err
}
func (s *Store) Revoke(ctx context.Context, owner, id string) error {
	_, err := s.Col.DeleteOne(ctx, bson.M{"_id": id, "owner": owner})
	return err
}

// OwnerValue falls back to identity for internal callers and existing tests.
func OwnerValue(c *gin.Context) (any, bool) {
	if v, ok := c.Get("workspaceID"); ok {
		return v, true
	}
	return c.Get("userID")
}
func OwnerID(c *gin.Context) string { v, _ := OwnerValue(c); s, _ := v.(string); return s }
func Deny(c *gin.Context, status int, message string) {
	c.AbortWithStatusJSON(status, gin.H{"success": false, "error": message})
}

type Access interface {
	Role(context.Context, string, string) (string, error)
}

func (s *Store) Middleware() gin.HandlerFunc { return Middleware(s) }
func Middleware(s Access) gin.HandlerFunc {
	return func(c *gin.Context) {
		actor := c.GetString("userID")
		owner := c.GetHeader("X-Workspace-ID")
		if owner == "" {
			owner = actor
		}
		if _, err := primitive.ObjectIDFromHex(owner); err != nil {
			Deny(c, 400, "Invalid dashboard")
			return
		}
		role, err := s.Role(c.Request.Context(), owner, actor)
		if err != nil {
			Deny(c, 503, "Unable to verify dashboard access")
			return
		}
		if role == "" {
			c.AbortWithStatusJSON(403, gin.H{"success": false, "error": "You no longer have access to this dashboard", "code": "workspace_access_denied"})
			return
		}
		c.Set("workspaceID", owner)
		c.Set("workspaceRole", role)
		path := c.FullPath()
		// These endpoints expose personal account state or control account connections.
		ownerOnly := strings.HasPrefix(path, "/api/v1/integrations/") || strings.HasPrefix(path, "/api/v1/admin/") || strings.HasSuffix(path, "/studio") || path == "/api/v1/videos/sync"
		if ownerOnly && role != "owner" {
			Deny(c, 403, "Only the dashboard owner can manage account connections")
			return
		}
		if role == "viewer" && c.Request.Method != "GET" && c.Request.Method != "HEAD" {
			Deny(c, 403, "This dashboard is read-only for your account")
			return
		}
		c.Next()
	}
}

func (s *Store) EnsureIndexes(ctx context.Context) error {
	_, err := s.Col.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "owner", Value: 1}, {Key: "userId", Value: 1}}},
		{Keys: bson.D{{Key: "email", Value: 1}, {Key: "userId", Value: 1}}},
		{Keys: bson.D{{Key: "userId", Value: 1}}},
	})
	return err
}
