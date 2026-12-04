package router

import (
	"github.com/gin-gonic/gin"

	"github.com/Tencent/WeKnora/internal/handler"
)

// RegisterDataDiveRoutes registers persisted Dive endpoints. Dives are
// created by the agent's save_dive tool; listing, reading and deletion are
// user-facing. Reads are workspace-visible, writes require Admin.
func RegisterDataDiveRoutes(r *gin.RouterGroup, diveHandler *handler.DataDiveHandler, g *rbacGuards) {
	if diveHandler == nil {
		return
	}
	read := r.Group("/data-dives", g.Viewer())
	{
		read.GET("", diveHandler.List)
		read.GET("/:id", diveHandler.Get)
		read.GET("/:id/bundle", diveHandler.Bundle)
	}
	write := r.Group("/data-dives", g.Admin())
	{
		write.DELETE("/:id", diveHandler.Delete)
	}
}
