package websocket

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/coder/websocket"
	"github.com/wahrwelt-kit/go-logkit"
)

const (
	sendBufferSize = 256
	writeTimeout   = 5 * time.Second
	pingInterval   = 30 * time.Second
	pingTimeout    = 5 * time.Second
)

type Client struct {
	conn   *websocket.Conn
	hub    *Hub
	send   chan []byte
	logger logkit.Logger
}

func NewClient(conn *websocket.Conn, hub *Hub, logger logkit.Logger) *Client {
	return &Client{
		conn:   conn,
		hub:    hub,
		send:   make(chan []byte, sendBufferSize),
		logger: logger,
	}
}

func (c *Client) readLoop(ctx context.Context) error {
	for {
		messageType, payload, err := c.conn.Read(ctx)
		if err != nil {
			status := websocket.CloseStatus(err)
			switch status {
			case websocket.StatusNormalClosure, websocket.StatusGoingAway:
				return nil
			default:
				return fmt.Errorf("client - read loop: %w", err)
			}
		}

		c.logger.Info("client - read message - success", logkit.Fields{
			"type": messageType,
			"size": len(payload),
		})
	}
}

func (c *Client) writeLoop(ctx context.Context) error {
	ticker := time.NewTicker(pingInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case msg, ok := <-c.send:
			if !ok {
				return nil
			}

			writeCtx, cancel := context.WithTimeout(ctx, writeTimeout)
			err := c.conn.Write(writeCtx, websocket.MessageText, msg)
			cancel()

			if err != nil {
				return fmt.Errorf("client - write loop - write: %w", err)
			}

		case <-ticker.C:
			pingCtx, pingCancel := context.WithTimeout(ctx, pingTimeout)
			err := c.conn.Ping(pingCtx)
			pingCancel()

			if err != nil {
				return fmt.Errorf("client - write loop - ping: %w", err)
			}
		}
	}
}

func isExpectedContextError(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

func (c *Client) Run(ctx context.Context) error {
	if err := c.hub.Register(ctx, c); err != nil {
		return err
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	defer func() {
		_ = c.hub.Unregister(context.Background(), c)
		_ = c.conn.Close(websocket.StatusNormalClosure, "client disconnected")
	}()

	errCh := make(chan error, 2)

	go func() {
		errCh <- c.readLoop(runCtx)
	}()

	go func() {
		errCh <- c.writeLoop(runCtx)
	}()

	err := <-errCh
	cancel()

	secondErr := <-errCh

	if isExpectedContextError(err) {
		err = nil
	}
	if isExpectedContextError(secondErr) {
		secondErr = nil
	}

	if err != nil {
		return err
	}

	return secondErr
}
