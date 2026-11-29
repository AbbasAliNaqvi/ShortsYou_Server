package handler

import (
	"net/mail"
	"strings"

	"github.com/AbbasAliNaqvi/ShortsYou_Server/internal/repository"
	"github.com/AbbasAliNaqvi/ShortsYou_Server/internal/workspace"
	"github.com/AbbasAliNaqvi/ShortsYou_Server/pkg/response"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
)

type TeamHandler struct {
	Store *workspace.Store
	Users *repository.UserRepository
}

func (h *TeamHandler) Dashboards(c *gin.Context) {
	actor := c.GetString("userID")
	user, err := h.Users.FindByID(c.Request.Context(), actor)
	if err != nil || user == nil {
		response.InternalError(c)
		return
	}
	// Only a verified Google email may claim invitations. Existing accounts must
	// sign in once again to establish verification before accepting invitations.
	if user.EmailVerified {
		if err := h.Store.Claim(c.Request.Context(), actor, user.Email); err != nil {
			response.InternalError(c)
			return
		}
	}
	rows, err := h.Store.List(c.Request.Context(), bson.M{"userId": actor})
	if err != nil {
		response.InternalError(c)
		return
	}
	result := []gin.H{{"id": actor, "name": "My Dashboard", "role": "owner"}}
	for _, m := range rows {
		owner, err := h.Users.FindByID(c.Request.Context(), m.Owner)
		if err != nil {
			response.InternalError(c)
			return
		}
		if owner != nil && owner.ID.Hex() != actor {
			result = append(result, gin.H{"id": m.Owner, "name": owner.Name + "’s Dashboard", "role": m.Role})
		}
	}
	response.OK(c, result)
}
func (h *TeamHandler) Members(c *gin.Context) {
	if workspace.OwnerID(c) != c.GetString("userID") {
		response.Forbidden(c)
		return
	}
	rows, err := h.Store.List(c.Request.Context(), bson.M{"owner": c.GetString("userID")})
	if err != nil {
		response.InternalError(c)
		return
	}
	response.OK(c, rows)
}
func (h *TeamHandler) Grant(c *gin.Context) {
	if workspace.OwnerID(c) != c.GetString("userID") {
		response.Forbidden(c)
		return
	}
	var req struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if c.ShouldBindJSON(&req) != nil {
		response.BadRequest(c, "Invalid member")
		return
	}
	req.Email = workspace.NormalizeEmail(req.Email)
	address, err := mail.ParseAddress(req.Email)
	if err != nil || address.Address != req.Email || len(req.Email) > 254 || !strings.Contains(req.Email, "@") {
		response.BadRequest(c, "Enter a valid email address")
		return
	}
	if req.Role != "editor" && req.Role != "viewer" {
		response.BadRequest(c, "Choose Editor or Viewer")
		return
	}
	if req.Email == workspace.NormalizeEmail(c.GetString("email")) {
		response.BadRequest(c, "You already own this dashboard")
		return
	}
	if err := h.Store.Grant(c.Request.Context(), c.GetString("userID"), req.Email, req.Role); err != nil {
		response.InternalError(c)
		return
	}
	response.OK(c, gin.H{"message": "Access granted. The member can select your dashboard after signing in."})
}
func (h *TeamHandler) Revoke(c *gin.Context) {
	if workspace.OwnerID(c) != c.GetString("userID") {
		response.Forbidden(c)
		return
	}
	if err := h.Store.Revoke(c.Request.Context(), c.GetString("userID"), c.Param("memberId")); err != nil {
		response.InternalError(c)
		return
	}
	response.OK(c, gin.H{"removed": true})
}
