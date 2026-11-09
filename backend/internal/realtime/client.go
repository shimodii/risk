package realtime

import (
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"golang.org/x/time/rate"

	"territory-conquest/internal/repository"
)

const (
	writeWait  = 10 * time.Second
	pongWait   = 60 * time.Second
	pingPeriod = 25 * time.Second
)

// Client is one WebSocket connection.
type Client struct {
	hub     *Hub
	room    *Room
	conn    *websocket.Conn
	player  repository.Player // guarded by room.mu once attached
	send    chan []byte
	limiter *rate.Limiter

	closeOnce sync.Once
	done      chan struct{}
}

// enqueue queues a message without blocking; slow consumers are dropped.
func (c *Client) enqueue(msg []byte) {
	select {
	case <-c.done:
	case c.send <- msg:
	default:
		c.hub.log.Warn("dropping slow client", "player", c.player.ID)
		c.closeConn(websocket.ClosePolicyViolation, "too slow")
	}
}

func (c *Client) sendMsg(msgType, requestID string, payload any) {
	c.enqueue(encode(msgType, requestID, payload))
}

// closeWith sends a final message and then closes the connection.
func (c *Client) closeWith(msgType, requestID string, payload any) {
	c.sendMsg(msgType, requestID, payload)
	go func() {
		time.Sleep(200 * time.Millisecond)
		c.closeConn(websocket.CloseNormalClosure, "")
	}()
}

func (c *Client) closeConn(code int, reason string) {
	c.closeOnce.Do(func() {
		close(c.done)
		_ = c.conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(code, reason), time.Now().Add(time.Second))
		_ = c.conn.Close()
	})
}

func (c *Client) readPump() {
	defer c.closeConn(websocket.CloseNormalClosure, "")
	_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().Add(pongWait))
	})
	for {
		_, data, err := c.conn.ReadMessage()
		if err != nil {
			if errors.Is(err, websocket.ErrReadLimit) {
				c.hub.log.Warn("message too large", "player", c.player.ID)
			}
			return
		}
		_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
		var m ClientMessage
		if err := json.Unmarshal(data, &m); err != nil || m.Type == "" {
			c.sendMsg(MsgError, "", ErrorPayload{Code: "invalid_message", Message: "malformed message envelope"})
			continue
		}
		if !c.limiter.Allow() {
			c.sendMsg(MsgError, m.RequestID, ErrorPayload{Code: "rate_limited", Message: "too many actions, slow down"})
			continue
		}
		if m.V != 0 && m.V != ProtocolVersion {
			c.sendMsg(MsgError, m.RequestID, ErrorPayload{Code: "unsupported_version", Message: "unsupported protocol version"})
			continue
		}
		c.room.handle(c, m)
	}
}

func (c *Client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer ticker.Stop()
	for {
		select {
		case <-c.done:
			return
		case msg := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				c.closeConn(websocket.CloseAbnormalClosure, "")
				return
			}
		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				c.closeConn(websocket.CloseAbnormalClosure, "")
				return
			}
		}
	}
}
