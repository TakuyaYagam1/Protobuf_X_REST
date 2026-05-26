package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// забил на controller/restapi и controller/ws, все в handler будет

func SetupRouter(router *gin.Engine, userHandler *UserHandler, wsHandler *WsHandler) {
	router.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status": "ok",
		})
	})

	v1 := router.Group("/api/v1")
	{
		users := v1.Group("/users")
		{
			users.POST("/", userHandler.CreateUser)
			users.GET("/:id", userHandler.GetUserByID)
			users.GET("/email/:email", userHandler.GetUserByEmail)
			users.PUT("/:id", userHandler.UpdateUser)
			users.DELETE("/:id", userHandler.DeleteUser)
		}
	}

	ws := router.Group("/ws")
	{
		ws.GET("/events", wsHandler.Connect)
	}
}
