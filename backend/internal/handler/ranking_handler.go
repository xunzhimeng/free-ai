package handler

import (
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// RankingHandler handles admin-only site rankings queries.
type RankingHandler struct {
	rankingService *service.RankingService
}

func NewRankingHandler(rankingService *service.RankingService) *RankingHandler {
	return &RankingHandler{rankingService: rankingService}
}

// GetRankings handles GET /api/v1/admin/rankings?period=today|yesterday|week|month&limit=20
func (h *RankingHandler) GetRankings(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	role, _ := middleware.GetUserRoleFromContext(c)
	if role != service.RoleAdmin {
		response.Forbidden(c, "Admin access required")
		return
	}
	if h == nil || h.rankingService == nil {
		response.ErrorFrom(c, service.ErrRankingsDisabled)
		return
	}

	period := c.DefaultQuery("period", service.RankingPeriodDefault)
	limit := service.RankingDefaultLimit
	if rawLimit := c.Query("limit"); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed <= 0 {
			response.BadRequest(c, "limit must be a positive integer")
			return
		}
		limit = parsed
	}

	res, err := h.rankingService.GetRankings(c.Request.Context(), subject.UserID, period, limit)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, res)
}
