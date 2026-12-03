package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/Tencent/WeKnora/internal/application/service"
	apperrors "github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
)

// DataConnectionHandler manages external analytical database connections.
// Reads are workspace-visible; writes require Admin. Secrets are accepted on
// write paths and never returned.
type DataConnectionHandler struct {
	service interfaces.DataConnectionService
}

// NewDataConnectionHandler creates the handler.
func NewDataConnectionHandler(service interfaces.DataConnectionService) *DataConnectionHandler {
	return &DataConnectionHandler{service: service}
}

type createDataConnectionRequest struct {
	Name   string            `json:"name"`
	DBType string            `json:"db_type"`
	Config map[string]string `json:"config"`
}

type updateDataConnectionRequest struct {
	Name   string            `json:"name"`
	Config map[string]string `json:"config"`
}

// List godoc
// @Summary      列出数据连接
// @Description  返回当前工作区的所有外部数据库连接（不含凭证）
// @Tags         数据连接
// @Produce      json
// @Success      200  {object}  handler.DataResponse  "连接列表"
// @Security     Bearer
// @Router       /data-connections [get]
func (h *DataConnectionHandler) List(c *gin.Context) {
	items, err := h.service.List(c.Request.Context())
	if err != nil {
		h.fail(c, err, "Failed to list data connections")
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": items})
}

// Get godoc
// @Summary      获取数据连接详情
// @Description  返回单个连接（不含凭证）
// @Tags         数据连接
// @Produce      json
// @Param        id   path      string  true  "连接 ID"
// @Success      200  {object}  handler.DataResponse  "连接详情"
// @Security     Bearer
// @Router       /data-connections/{id} [get]
func (h *DataConnectionHandler) Get(c *gin.Context) {
	item, err := h.service.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		h.fail(c, err, "Failed to get data connection")
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": item})
}

// Create godoc
// @Summary      新建数据连接
// @Description  保存连接并对真实数据库做连通性测试，测试失败不保存
// @Tags         数据连接
// @Accept       json
// @Produce      json
// @Param        request  body      object  true  "连接信息"
// @Success      200  {object}  handler.DataResponse  "新建的连接"
// @Security     Bearer
// @Router       /data-connections [post]
func (h *DataConnectionHandler) Create(c *gin.Context) {
	var req createDataConnectionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(apperrors.NewValidationError("Invalid request data").WithDetails(err.Error()))
		return
	}
	item, err := h.service.Create(c.Request.Context(), req.Name, req.DBType, req.Config)
	if err != nil {
		h.fail(c, err, "Failed to create data connection")
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": item})
}

// Update godoc
// @Summary      更新数据连接
// @Description  更新名称或配置；配置为空值表示保留已有凭证
// @Tags         数据连接
// @Accept       json
// @Produce      json
// @Param        id       path      string  true  "连接 ID"
// @Param        request  body      object  true  "更新内容"
// @Success      200  {object}  handler.DataResponse  "更新后的连接"
// @Security     Bearer
// @Router       /data-connections/{id} [put]
func (h *DataConnectionHandler) Update(c *gin.Context) {
	var req updateDataConnectionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(apperrors.NewValidationError("Invalid request data").WithDetails(err.Error()))
		return
	}
	item, err := h.service.Update(c.Request.Context(), c.Param("id"), req.Name, req.Config)
	if err != nil {
		h.fail(c, err, "Failed to update data connection")
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": item})
}

// Delete godoc
// @Summary      删除数据连接
// @Description  删除指定连接
// @Tags         数据连接
// @Param        id   path      string  true  "连接 ID"
// @Success      200  {object}  handler.DataResponse  "删除结果"
// @Security     Bearer
// @Router       /data-connections/{id} [delete]
func (h *DataConnectionHandler) Delete(c *gin.Context) {
	if err := h.service.Delete(c.Request.Context(), c.Param("id")); err != nil {
		h.fail(c, err, "Failed to delete data connection")
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": true})
}

type testDataConnectionRequest struct {
	DBType string            `json:"db_type"`
	Config map[string]string `json:"config"`
}

// Test godoc
// @Summary      测试数据连接
// @Description  对给定参数做连通性测试，不保存任何内容
// @Tags         数据连接
// @Accept       json
// @Produce      json
// @Param        request  body      object  true  "测试参数"
// @Success      200  {object}  handler.DataResponse  "测试结果"
// @Security     Bearer
// @Router       /data-connections/test [post]
func (h *DataConnectionHandler) Test(c *gin.Context) {
	var req testDataConnectionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(apperrors.NewValidationError("Invalid request data").WithDetails(err.Error()))
		return
	}
	if err := h.service.Test(c.Request.Context(), req.DBType, req.Config); err != nil {
		h.fail(c, err, "Connection test failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{"ok": true}})
}

// ConnectorTypes godoc
// @Summary      支持的数据库类型
// @Description  返回连接器支持的引擎与表单 schema
// @Tags         数据连接
// @Produce      json
// @Success      200  {object}  handler.DataResponse  "类型列表"
// @Security     Bearer
// @Router       /data-connections/connector-types [get]
func (h *DataConnectionHandler) ConnectorTypes(c *gin.Context) {
	items, err := h.service.ConnectorTypes(c.Request.Context())
	if err != nil {
		h.fail(c, err, "Failed to load connector types")
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": items})
}

// Tree godoc
// @Summary      库表树
// @Description  返回指定连接的数据库/表浏览树
// @Tags         数据连接
// @Produce      json
// @Param        id        path      string  true  "连接 ID"
// @Param        database  query     string  false "数据库"
// @Success      200  {object}  handler.DataResponse  "库表树"
// @Security     Bearer
// @Router       /data-connections/{id}/tree [get]
func (h *DataConnectionHandler) Tree(c *gin.Context) {
	out, err := h.service.Tree(c.Request.Context(), c.Param("id"), c.Query("database"))
	if err != nil {
		h.fail(c, err, "Failed to load schema tree")
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": out})
}

// Tables godoc
// @Summary      列出库表
// @Description  返回指定库（及模式）下的表/视图
// @Tags         数据连接
// @Produce      json
// @Param        id        path      string  true  "连接 ID"
// @Param        database  query     string  false "数据库"
// @Param        schema    query     string  false "模式"
// @Success      200  {object}  handler.DataResponse  "表列表"
// @Security     Bearer
// @Router       /data-connections/{id}/tables [get]
func (h *DataConnectionHandler) Tables(c *gin.Context) {
	out, err := h.service.Tables(c.Request.Context(), c.Param("id"), c.Query("database"), c.Query("schema"))
	if err != nil {
		h.fail(c, err, "Failed to list tables")
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": out})
}

// TablePreview godoc
// @Summary      表采样预览
// @Description  返回一张表的前 N 行采样
// @Tags         数据连接
// @Produce      json
// @Param        id        path      string  true  "连接 ID"
// @Param        database  query     string  false "数据库"
// @Param        schema    query     string  false "模式"
// @Param        table     query     string  true  "表名"
// @Param        limit     query     int     false "行数（默认 10，上限 200）"
// @Success      200  {object}  handler.DataResponse  "采样结果"
// @Security     Bearer
// @Router       /data-connections/{id}/preview [get]
func (h *DataConnectionHandler) TablePreview(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "10"))
	out, err := h.service.TablePreview(c.Request.Context(), c.Param("id"), c.Query("database"), c.Query("schema"), c.Query("table"), limit)
	if err != nil {
		h.fail(c, err, "Failed to preview table")
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": out})
}

type executeDataConnectionRequest struct {
	SQL     string `json:"sql"`
	MaxRows int    `json:"max_rows"`
}

// Execute godoc
// @Summary      执行只读 SQL
// @Description  在指定连接上执行只读 SELECT/WITH 查询，返回截断行
// @Tags         数据连接
// @Accept       json
// @Produce      json
// @Param        id       path      string  true  "连接 ID"
// @Param        request  body      object  true  "SQL 与行数"
// @Success      200  {object}  handler.DataResponse  "查询结果"
// @Security     Bearer
// @Router       /data-connections/{id}/execute [post]
func (h *DataConnectionHandler) Execute(c *gin.Context) {
	var req executeDataConnectionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(apperrors.NewValidationError("Invalid request data").WithDetails(err.Error()))
		return
	}
	out, err := h.service.Execute(c.Request.Context(), c.Param("id"), req.SQL, req.MaxRows)
	if err != nil {
		h.fail(c, err, "Query execution failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": out})
}

func (h *DataConnectionHandler) fail(c *gin.Context, err error, message string) {
	switch {
	case errors.Is(err, service.ErrDataConnectionNotFound):
		c.Error(apperrors.NewNotFoundError("data connection not found"))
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
