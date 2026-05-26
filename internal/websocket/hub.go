package websocket

import "context"

const (
	broadcastBufferSize = 256
)

type Hub struct {
	clients    map[*Client]struct{}
	register   chan *Client
	unregister chan *Client
	broadcast  chan []byte
}

func NewHub() *Hub {
	return &Hub{
		clients:    make(map[*Client]struct{}),
		register:   make(chan *Client),
		unregister: make(chan *Client),
		broadcast:  make(chan []byte, broadcastBufferSize),
	}
}

func (h *Hub) removeClient(client *Client) {
	if _, ok := h.clients[client]; !ok {
		return
	}

	delete(h.clients, client)
	close(client.send)
}

func (h *Hub) Run(ctx context.Context) error {
	for {
		select {
		case client := <-h.register:
			h.clients[client] = struct{}{}
		case client := <-h.unregister:
			h.removeClient(client)
		case msg := <-h.broadcast:
			for client := range h.clients {
				select {
				case client.send <- msg:
				default:
					h.removeClient(client)
				}
			}
		case <-ctx.Done():
			for client := range h.clients {
				h.removeClient(client)
			}
			return nil
		}
	}
}

func (h *Hub) Register(ctx context.Context, client *Client) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case h.register <- client:
		return nil
	}
}

func (h *Hub) Unregister(ctx context.Context, client *Client) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case h.unregister <- client:
		return nil
	}
}

func (h *Hub) Broadcast(ctx context.Context, message []byte) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case h.broadcast <- message:
		return nil
	}
}
