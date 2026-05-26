package handler

import (
	"remember/internal/websocket"

	coderWS "github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	"github.com/wahrwelt-kit/go-logkit"
)

const (
	readLimit = 1024 * 1024 // 1MB
)

type WsHandler struct {
	hub    *websocket.Hub
	logger logkit.Logger
}

func NewWsHandler(hub *websocket.Hub, logger logkit.Logger) *WsHandler {
	return &WsHandler{
		hub:    hub,
		logger: logger,
	}
}

func (h *WsHandler) Connect(c *gin.Context) {
	conn, err := coderWS.Accept(c.Writer, c.Request, &coderWS.AcceptOptions{
		OriginPatterns: []string{"*"},
	})
	if err != nil {
		h.logger.WithError(err).Error("failed to accept websocket connection")
		return
	}

	conn.SetReadLimit(readLimit)

	client := websocket.NewClient(conn, h.hub, h.logger)

	if err := client.Run(c.Request.Context()); err != nil {
		h.logger.WithError(err).Error("failed to run websocket client")
	}
}
