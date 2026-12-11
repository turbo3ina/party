package room

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

const (
	pongWait    = 60 * time.Second
	pingPeriod  = 30 * time.Second
	writeWait   = 5 * time.Second
	maxMsgSize  = 64 << 10 // JSON-состояние игры и WebRTC-сигналинг
	maxNameLen  = 16
	sendBufSize = 256
)

type Client struct {
	conn     *websocket.Conn
	send     chan []byte
	player   *Player
	observer bool // служебный клиент записи (headless-браузер)
	local    bool // подключение с 127.0.0.1
}

// push не блокирует: медленный клиент просто пропускает сообщения.
func (c *Client) push(msg []byte) {
	select {
	case c.send <- msg:
	default:
	}
}

var upgrader = websocket.Upgrader{CheckOrigin: checkWSOrigin}

func checkWSOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		// Для небраузерных клиентов Origin может отсутствовать.
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Host, r.Host)
}

func isLoopback(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	ip := net.ParseIP(host)
	return err == nil && ip != nil && ip.IsLoopback()
}

func (g *Game) handleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	c := &Client{conn: conn, send: make(chan []byte, sendBufSize), local: isLoopback(r)}
	go c.writePump()
	g.readPump(c)
}

// RegisterRoutes registers realtime and recording routes on the application mux.
func (g *Game) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/ws", g.handleWS)
	mux.HandleFunc("POST /api/rec/chunk", g.handleRecChunk)
	mux.HandleFunc("POST /api/rec/done", g.handleRecDone)
	mux.HandleFunc("GET /api/rec/list", g.handleRecList)
	mux.HandleFunc("GET /api/rec/download", g.handleRecDownload)
}

func (g *Game) readPump(c *Client) {
	defer g.disconnect(c)
	c.conn.SetReadLimit(maxMsgSize)
	c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().Add(pongWait))
	})

	for {
		kind, data, err := c.conn.ReadMessage()
		if err != nil {
			return
		}
		var m inMsg
		g.mu.Lock()
		if kind == websocket.TextMessage && json.Unmarshal(data, &m) == nil {
			g.handleMsg(c, m)
		}
		g.mu.Unlock()
	}
}

func (g *Game) disconnect(c *Client) {
	g.mu.Lock()
	defer g.mu.Unlock()
	leftID := ""
	if c.player != nil {
		leftID = c.player.ID
	}
	delete(g.clients, c)
	if c.player != nil && g.layout.Screen.StreamerID == c.player.ID {
		g.setStreamer(nil)
	}
	// Все игроки вышли или упал наблюдатель — останавливаем запись
	if g.rec != nil && (c.observer || g.humans() == 0) {
		g.finishRecording()
	}
	if leftID != "" {
		g.broadcast(mustJSON(map[string]string{"type": "rtc_peer_left", "id": leftID}))
	}
	close(c.send) // writePump отправит Close и закроет соединение
}

// Вызывать под g.mu.
func (g *Game) handleMsg(c *Client, m inMsg) {
	if m.Type == "join" {
		g.join(c, m)
		return
	}
	p := c.player
	if c.observer && (m.Type == "rtc_offer" || m.Type == "rtc_answer" || m.Type == "rtc_ice") {
		g.relayRTCSignal("observer", m)
		return
	}
	if p == nil {
		return
	}
	switch m.Type {
	case "input":
		p.input = m.Input
	case "action":
		p.toggleAction(m.Action)
	case "rtc_offer", "rtc_answer", "rtc_ice":
		g.relayRTCSignal(p.ID, m)
	case "start_screen":
		if id := g.layout.Screen.StreamerID; id == "" || id == p.ID {
			g.setStreamer(p)
		}
	case "stop_screen":
		if g.layout.Screen.StreamerID == p.ID {
			g.setStreamer(nil)
		}
	case "rec_start":
		g.startRecording(c)
	case "rec_stop":
		g.finishRecording()
	}
}

// relayRTCSignal пересылает SDP/ICE только целевому игроку. Вызывать под g.mu.
func (g *Game) relayRTCSignal(fromID string, m inMsg) {
	if fromID == "" || m.To == "" {
		return
	}
	var to *Client
	for c := range g.clients {
		if (c.player != nil && c.player.ID == m.To) || (c.observer && m.To == "observer") {
			to = c
			break
		}
	}
	if to == nil {
		return
	}
	out := map[string]string{"type": m.Type, "from": fromID}
	switch m.Type {
	case "rtc_offer", "rtc_answer":
		if m.SDP == "" {
			return
		}
		out["sdp"] = m.SDP
	case "rtc_ice":
		if m.Candidate == "" {
			return
		}
		out["candidate"] = m.Candidate
	}
	to.push(mustJSON(out))
}

// Вызывать под g.mu.
func (g *Game) join(c *Client, m inMsg) {
	if c.player != nil || c.observer {
		return
	}
	id := "observer"
	if m.Observer {
		if !c.local { // наблюдатель допускается только с самого сервера
			return
		}
		c.observer = true
	} else {
		c.player = g.newPlayer(m.Name)
		id = c.player.ID
	}
	g.clients[c] = struct{}{}
	c.push(mustJSON(welcomeMsg{Type: "welcome", ID: id, Layout: g.layout}))
	c.push(g.recStatus())
	if c.observer {
		g.broadcastExcept(mustJSON(map[string]string{"type": "rtc_observer_ready", "id": id}), c)
	}
}

// Вызывать под g.mu.
func (g *Game) newPlayer(name string) *Player {
	name = strings.TrimSpace(name)
	if r := []rune(name); len(r) > maxNameLen {
		name = string(r[:maxNameLen])
	}
	if name == "" {
		g.guestN++
		name = fmt.Sprintf("Гость %d", g.guestN)
	}
	var id string
	for {
		id = strconv.FormatUint(rand.Uint64(), 16)
		exists := false
		for c := range g.clients {
			if c.player != nil && c.player.ID == id {
				exists = true
				break
			}
		}
		if !exists {
			break
		}
	}

	x, y := g.spawnPoint()
	return &Player{
		ID:    id,
		Name:  name,
		Color: palette[rand.IntN(len(palette))],
		X:     x, Y: y, Dir: 1,
	}
}

func (c *Client) write(kind int, data []byte) error {
	c.conn.SetWriteDeadline(time.Now().Add(writeWait))
	return c.conn.WriteMessage(kind, data)
}

func (c *Client) writePump() {
	ping := time.NewTicker(pingPeriod)
	defer func() {
		ping.Stop()
		c.conn.Close()
	}()
	for {
		kind, msg := websocket.PingMessage, []byte(nil)
		select {
		case m, ok := <-c.send:
			if !ok {
				c.write(websocket.CloseMessage, nil)
				return
			}
			if len(m) == 0 {
				continue
			}
			// Канал send содержит только JSON-сообщения состояния и сигналинга.
			kind, msg = websocket.TextMessage, m
		case <-ping.C:
		}
		if c.write(kind, msg) != nil {
			return
		}
	}
}
