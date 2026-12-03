package router

import (
	"github.com/gin-gonic/gin"

	"github.com/Tencent/WeKnora/internal/handler"
)

// RegisterDataRoutes registers external analytical database connections.
// Reads are workspace-visible; writes and execution require Admin because
// they touch stored credentials and live databases.
func RegisterDataRoutes(r *gin.RouterGroup, dataConnectionHandler *handler.DataConnectionHandler, g *rbacGuards) {
	if dataConnectionHandler == nil {
		return
	}
	read := r.Group("/data-connections", g.Viewer())
	{
		read.GET("", dataConnectionHandler.List)
		read.GET("/connector-types", dataConnectionHandler.ConnectorTypes)
		read.GET("/:id", dataConnectionHandler.Get)
		read.GET("/:id/tree", dataConnectionHandler.Tree)
		read.GET("/:id/tables", dataConnectionHandler.Tables)
		read.GET("/:id/preview", dataConnectionHandler.TablePreview)
	}
	write := r.Group("/data-connections", g.Admin())
	{
		write.POST("", dataConnectionHandler.Create)
		write.PUT("/:id", dataConnectionHandler.Update)
		write.DELETE("/:id", dataConnectionHandler.Delete)
		write.POST("/test", dataConnectionHandler.Test)
		write.POST("/:id/execute", dataConnectionHandler.Execute)
	}
}
