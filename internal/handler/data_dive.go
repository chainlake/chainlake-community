package handler

import (
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	apperrors "github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
)

// DataDiveHandler serves persisted Dives. Creation happens only through the
// agent's save_dive tool; listing, reading and deletion are user-facing.
type DataDiveHandler struct {
	service interfaces.DiveService
}

// NewDataDiveHandler creates the handler.
func NewDataDiveHandler(service interfaces.DiveService) *DataDiveHandler {
	return &DataDiveHandler{service: service}
}

// List godoc
// @Summary      列出数据 Dive
// @Description  返回当前工作区保存的交互式数据看板
// @Tags         数据 Dive
// @Produce      json
// @Success      200  {object}  handler.DataResponse  "Dive 列表"
// @Security     Bearer
// @Router       /data-dives [get]
func (h *DataDiveHandler) List(c *gin.Context) {
	items, err := h.service.List(c.Request.Context())
	if err != nil {
		h.fail(c, err, "Failed to list dives")
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": items})
}

// Get godoc
// @Summary      获取数据 Dive
// @Description  返回单个 Dive 的元信息
// @Tags         数据 Dive
// @Produce      json
// @Param        id   path      string  true  "Dive ID"
// @Success      200  {object}  handler.DataResponse  "Dive 详情"
// @Security     Bearer
// @Router       /data-dives/{id} [get]
func (h *DataDiveHandler) Get(c *gin.Context) {
	item, err := h.service.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		h.fail(c, err, "Failed to get dive")
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": item})
}

// Delete godoc
// @Summary      删除数据 Dive
// @Description  删除指定 Dive 的登记（产物字节由 artifact 回收处理）
// @Tags         数据 Dive
// @Param        id   path      string  true  "Dive ID"
// @Success      200  {object}  handler.DataResponse  "删除结果"
// @Security     Bearer
// @Router       /data-dives/{id} [delete]
func (h *DataDiveHandler) Delete(c *gin.Context) {
	if err := h.service.Delete(c.Request.Context(), c.Param("id")); err != nil {
		h.fail(c, err, "Failed to delete dive")
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": true})
}

// Bundle godoc
// @Summary      获取 Dive 页面包
// @Description  返回 Dive 的自包含 HTML（iframe 直接渲染），用于站内查看器
// @Tags         数据 Dive
// @Produce      text/html
// @Param        id   path      string  true  "Dive ID"
// @Success      200  {string}  binary  "自包含 HTML"
// @Security     Bearer
// @Router       /data-dives/{id}/bundle [get]
func (h *DataDiveHandler) Bundle(c *gin.Context) {
	rc, fileName, err := h.service.Bundle(c.Request.Context(), c.Param("id"))
	if err != nil {
		h.fail(c, err, "Failed to load dive bundle")
		return
	}
	defer rc.Close()
	c.Header("Content-Type", "text/html; charset=utf-8")
	c.Header("Content-Disposition", "inline; filename=\""+fileName+"\"")
	c.Header("Cache-Control", "no-store")
	if _, err := io.Copy(c.Writer, rc); err != nil {
		logger.ErrorWithFields(c.Request.Context(), err, nil)
	}
}

func (h *DataDiveHandler) fail(c *gin.Context, err error, message string) {
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.Error(apperrors.NewNotFoundError("dive not found"))
	default:
		var appErr *apperrors.AppError
		if errors.As(err, &appErr) {
			c.Error(err)
			return
		}
		logger.ErrorWithFields(c.Request.Context(), err, nil)
		c.Error(apperrors.NewInternalServerError(message).WithDetails(err.Error()))
	}
}
