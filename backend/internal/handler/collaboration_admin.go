package handler

import (
	"strconv"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *SubsiteHandler) AdminList(c *gin.Context) {
	v, err := h.s.AdminList(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, v)
}
func (h *SubsiteHandler) AdminCreate(c *gin.Context) {
	u, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	var q service.Subsite
	if c.ShouldBindJSON(&q) != nil {
		response.BadRequest(c, "Invalid request")
		return
	}
	v, err := h.s.AdminCreate(c.Request.Context(), u.UserID, q)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Created(c, v)
}
func (h *SubsiteHandler) AdminUpdateBrand(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid site ID")
		return
	}
	var q service.Subsite
	if c.ShouldBindJSON(&q) != nil {
		response.BadRequest(c, "Invalid request")
		return
	}
	if err = h.s.AdminUpdateBrand(c.Request.Context(), id, q); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"updated": true})
}
func (h *SubsiteHandler) AdminStatus(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid site ID")
		return
	}
	var q struct {
		Status string `json:"status"`
	}
	if c.ShouldBindJSON(&q) != nil {
		response.BadRequest(c, "Invalid request")
		return
	}
	if err = h.s.AdminSetStatus(c.Request.Context(), id, q.Status); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"updated": true})
}
func (h *SubsiteHandler) AdminDomains(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid site ID")
		return
	}
	v, err := h.s.Repository().Domains(c.Request.Context(), id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	for i := range v {
		v[i].VerificationToken = ""
	}
	response.Success(c, v)
}
func (h *SubsiteHandler) AdminAddDomain(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid site ID")
		return
	}
	var q struct {
		Domain string `json:"domain"`
	}
	if c.ShouldBindJSON(&q) != nil {
		response.BadRequest(c, "Invalid request")
		return
	}
	v, err := h.s.AdminAddDomain(c.Request.Context(), id, q.Domain)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Created(c, v)
}
func (h *SubsiteHandler) AdminDeleteDomain(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid site ID")
		return
	}
	domainID, err := strconv.ParseInt(c.Param("domain_id"), 10, 64)
	if err != nil || domainID <= 0 {
		response.BadRequest(c, "Invalid domain ID")
		return
	}
	if err = h.s.AdminDeleteDomain(c.Request.Context(), id, domainID); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"deleted": true})
}
func (h *SubsiteHandler) AdminGroups(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid site ID")
		return
	}
	if c.Request.Method == "GET" {
		v, e := h.s.Repository().Groups(c.Request.Context(), id)
		if e != nil {
			response.ErrorFrom(c, e)
			return
		}
		response.Success(c, v)
		return
	}
	var q struct {
		GroupID            int64    `json:"group_id"`
		Enabled            bool     `json:"enabled"`
		DisplayName        string   `json:"display_name"`
		PurchaseMultiplier *float64 `json:"purchase_multiplier"`
		SellMultiplier     *float64 `json:"sell_multiplier"`
	}
	if c.ShouldBindJSON(&q) != nil {
		response.BadRequest(c, "Invalid request")
		return
	}
	sell := 1.0
	if q.SellMultiplier != nil {
		sell = *q.SellMultiplier
	}
	purchase := sell
	if q.PurchaseMultiplier != nil {
		purchase = *q.PurchaseMultiplier
	}
	if err = h.s.AdminSetGroup(c.Request.Context(), id, service.SubsiteGroup{
		GroupID:            q.GroupID,
		Enabled:            q.Enabled,
		DisplayName:        q.DisplayName,
		PurchaseMultiplier: purchase,
		SellMultiplier:     sell,
	}); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"updated": true})
}
func (h *SubsiteHandler) AdminDeleteGroup(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid site ID")
		return
	}
	groupID, err := strconv.ParseInt(c.Param("group_id"), 10, 64)
	if err != nil || groupID <= 0 {
		response.BadRequest(c, "Invalid group ID")
		return
	}
	if err = h.s.AdminDeleteGroup(c.Request.Context(), id, groupID); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"deleted": true})
}
func (h *SubsiteHandler) AdminCustomers(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid site ID")
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("page_size", "50"))
	if page < 1 {
		page = 1
	}
	v, err := h.s.Repository().Customers(c.Request.Context(), id, size, (page-1)*size)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, v)
}
func (h *SubsiteHandler) Settings(c *gin.Context) {
	v, err := h.s.CollaborationSettings(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, v)
}
func (h *SubsiteHandler) SaveSettings(c *gin.Context) {
	var q service.CollaborationSettings
	if c.ShouldBindJSON(&q) != nil {
		response.BadRequest(c, "Invalid request")
		return
	}
	if err := h.s.SaveCollaborationSettings(c.Request.Context(), q); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, q)
}
func (h *SubsiteHandler) Ledger(c *gin.Context) {
	id, _, ok := h.site(c)
	if !ok {
		return
	}
	repo, ok := h.s.Repository().(service.SubsiteLedgerReader)
	if !ok {
		response.ErrorFrom(c, service.ErrServiceUnavailable)
		return
	}
	v, err := repo.Ledger(c.Request.Context(), id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, v)
}
func (h *SubsiteHandler) AdminSettle(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid site ID")
		return
	}
	u, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	var q struct {
		OperationID string    `json:"operation_id"`
		Start       time.Time `json:"start"`
		End         time.Time `json:"end"`
	}
	if c.ShouldBindJSON(&q) != nil || len(q.OperationID) < 8 || len(q.OperationID) > 128 || q.Start.IsZero() || !q.End.After(q.Start) || q.End.Sub(q.Start) > 366*24*time.Hour {
		response.BadRequest(c, "Invalid settlement period or operation ID")
		return
	}
	repo, ok := h.s.Repository().(service.SubsiteLedgerReader)
	if !ok {
		response.ErrorFrom(c, service.ErrServiceUnavailable)
		return
	}
	v, err := repo.Settle(c.Request.Context(), id, u.UserID, q.OperationID, q.Start, q.End)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, v)
}
