package websocket

import (
	"encoding/json"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		// Allow connections from any origin in development
		// In production, you should check the origin properly
		return true
	},
}

type Hub struct {
	// Registered clients
	clients map[*Client]bool

	// Inbound messages from the clients
	broadcast chan []byte

	// Register requests from the clients
	register chan *Client

	// Unregister requests from clients
	unregister chan *Client

	// Stream rooms - map of stream ID to clients
	streamRooms map[uint]map[*Client]bool
}

type Client struct {
	hub *Hub

	// The websocket connection
	conn *websocket.Conn

	// Buffered channel of outbound messages
	send chan []byte

	// User ID
	userID uint

	// Current stream ID (if watching a stream)
	streamID uint
}

type Message struct {
	Type     string      `json:"type"`
	StreamID uint        `json:"stream_id,omitempty"`
	UserID   uint        `json:"user_id,omitempty"`
	Username string      `json:"username,omitempty"`
	Data     interface{} `json:"data,omitempty"`
}

type ChatMessage struct {
	UserID   uint   `json:"user_id"`
	Username string `json:"username"`
	Message  string `json:"message"`
	StreamID uint   `json:"stream_id"`
}

type TipNotification struct {
	UserID      uint    `json:"user_id"`
	Username    string  `json:"username"`
	Amount      float64 `json:"amount"`
	Message     string  `json:"message"`
	StreamID    uint    `json:"stream_id"`
	StreamerID  uint    `json:"streamer_id"`
}

type ViewerUpdate struct {
	StreamID uint `json:"stream_id"`
	Count    int  `json:"count"`
}

func NewHub() *Hub {
	return &Hub{
		broadcast:   make(chan []byte),
		register:    make(chan *Client),
		unregister:  make(chan *Client),
		clients:     make(map[*Client]bool),
		streamRooms: make(map[uint]map[*Client]bool),
	}
}

func (h *Hub) Run() {
	for {
		select {
		case client := <-h.register:
			h.clients[client] = true
			log.Printf("Client connected: %d", client.userID)

		case client := <-h.unregister:
			if _, ok := h.clients[client]; ok {
				delete(h.clients, client)
				close(client.send)
				
				// Remove from stream room if in one
				if client.streamID != 0 {
					h.leaveStreamRoom(client, client.streamID)
				}
				
				log.Printf("Client disconnected: %d", client.userID)
			}

		case message := <-h.broadcast:
			for client := range h.clients {
				select {
				case client.send <- message:
				default:
					close(client.send)
					delete(h.clients, client)
				}
			}
		}
	}
}

func (h *Hub) ServeWS(c *gin.Context) {
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		log.Println(err)
		return
	}

	// Get user ID from query params or JWT token
	userID := uint(1) // Default for now, should be extracted from auth
	if userIDParam := c.Query("user_id"); userIDParam != "" {
		// Parse user ID from query param
		// In production, validate this with JWT token
	}

	client := &Client{
		hub:    h,
		conn:   conn,
		send:   make(chan []byte, 256),
		userID: userID,
	}

	client.hub.register <- client

	// Allow collection of memory referenced by the caller by doing all work in
	// new goroutines.
	go client.writePump()
	go client.readPump()
}

func (c *Client) readPump() {
	defer func() {
		c.hub.unregister <- c
		c.conn.Close()
	}()

	for {
		_, messageBytes, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("error: %v", err)
			}
			break
		}

		var msg Message
		if err := json.Unmarshal(messageBytes, &msg); err != nil {
			log.Printf("error unmarshaling message: %v", err)
			continue
		}

		c.handleMessage(&msg)
	}
}

func (c *Client) writePump() {
	defer c.conn.Close()

	for {
		select {
		case message, ok := <-c.send:
			if !ok {
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			c.conn.WriteMessage(websocket.TextMessage, message)
		}
	}
}

func (c *Client) handleMessage(msg *Message) {
	switch msg.Type {
	case "join_stream":
		if streamID, ok := msg.Data.(float64); ok {
			c.joinStreamRoom(uint(streamID))
		}

	case "leave_stream":
		if streamID, ok := msg.Data.(float64); ok {
			c.hub.leaveStreamRoom(c, uint(streamID))
		}

	case "chat_message":
		if chatData, ok := msg.Data.(map[string]interface{}); ok {
			c.handleChatMessage(chatData)
		}
	}
}

func (c *Client) joinStreamRoom(streamID uint) {
	// Leave current room if in one
	if c.streamID != 0 {
		c.hub.leaveStreamRoom(c, c.streamID)
	}

	// Join new room
	c.streamID = streamID
	if c.hub.streamRooms[streamID] == nil {
		c.hub.streamRooms[streamID] = make(map[*Client]bool)
	}
	c.hub.streamRooms[streamID][c] = true

	// Send viewer count update
	viewerCount := len(c.hub.streamRooms[streamID])
	c.hub.BroadcastToStream(streamID, Message{
		Type: "viewer_update",
		Data: ViewerUpdate{
			StreamID: streamID,
			Count:    viewerCount,
		},
	})
}

func (h *Hub) leaveStreamRoom(client *Client, streamID uint) {
	if room, exists := h.streamRooms[streamID]; exists {
		if _, inRoom := room[client]; inRoom {
			delete(room, client)
			
			// Clean up empty room
			if len(room) == 0 {
				delete(h.streamRooms, streamID)
			} else {
				// Send updated viewer count
				h.BroadcastToStream(streamID, Message{
					Type: "viewer_update",
					Data: ViewerUpdate{
						StreamID: streamID,
						Count:    len(room),
					},
				})
			}
		}
	}
	client.streamID = 0
}

func (c *Client) handleChatMessage(chatData map[string]interface{}) {
	message, ok1 := chatData["message"].(string)
	streamID, ok2 := chatData["stream_id"].(float64)
	username, ok3 := chatData["username"].(string)

	if !ok1 || !ok2 || !ok3 {
		return
	}

	chatMsg := ChatMessage{
		UserID:   c.userID,
		Username: username,
		Message:  message,
		StreamID: uint(streamID),
	}

	// Broadcast to stream room
	c.hub.BroadcastToStream(uint(streamID), Message{
		Type: "chat_message",
		Data: chatMsg,
	})
}

func (h *Hub) BroadcastToStream(streamID uint, message Message) {
	if room, exists := h.streamRooms[streamID]; exists {
		messageBytes, err := json.Marshal(message)
		if err != nil {
			log.Printf("error marshaling message: %v", err)
			return
		}

		for client := range room {
			select {
			case client.send <- messageBytes:
			default:
				close(client.send)
				delete(room, client)
			}
		}
	}
}

func (h *Hub) BroadcastTipNotification(tip TipNotification) {
	message := Message{
		Type: "tip_notification",
		Data: tip,
	}
	h.BroadcastToStream(tip.StreamID, message)
}

func (h *Hub) BroadcastStreamStatus(streamID uint, isLive bool) {
	message := Message{
		Type: "stream_status",
		Data: map[string]interface{}{
			"stream_id": streamID,
			"is_live":   isLive,
		},
	}
	h.BroadcastToStream(streamID, message)
}
