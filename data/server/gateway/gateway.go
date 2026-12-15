package gateway

import (
	"bytes"
	"github.com/gorilla/websocket"
	"github.com/vmihailenco/msgpack/v5"
	"log"
	"net/http"
	"net/url"
	"shiguang/game/message"
	"shiguang/proto"
	"time"
)

type Gateway struct {
	Registry *message.Registry
	Monitor  *TrafficMonitor
	// Resolve cookie identity once per connection, never once per request.
	ClientIdentity func(*http.Request) (username, roleAccount string)
}

func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	u := websocket.Upgrader{EnableCompression: true, CheckOrigin: func(r *http.Request) bool {
		v, e := url.Parse(r.Header.Get("Origin"))
		return e == nil && v.Host == r.Host
	}}
	conn, err := u.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("websocket upgrade failed")
		return
	}
	log.Printf("websocket connected")
	defer conn.Close()
	conn.SetReadLimit(1024 * 1024)
	session := &message.Session{}
	username, account := "", ""
	if g.Monitor != nil && g.ClientIdentity != nil {
		username, account = g.ClientIdentity(r)
	}
	traffic := g.Monitor.connect(session, clientIP(r), username, account)
	defer traffic.close()
	write := func(v any) error {
		if g.Registry.ProjectFrame != nil {
			var err error
			v, err = g.Registry.ProjectFrame(session, v)
			if err != nil {
				return err
			}
			if v == nil {
				return nil
			}
		}
		b, e := msgpack.Marshal(v)
		if e != nil {
			return e
		}
		conn.SetWriteDeadline(time.Now().Add(30 * time.Second))
		return conn.WriteMessage(websocket.BinaryMessage, b)
	}
	drain := func() error {
		if g.Registry.DrainPushes != nil {
			for _, push := range g.Registry.DrainPushes(session) {
				if err := write(push); err != nil {
					return err
				}
			}
		}
		return nil
	}
	// The reader owns only the socket's read side. Dispatch, Session mutations,
	// projection and all writes remain serialized in this event loop.
	type incomingFrame struct {
		kind int
		data []byte
		err  error
	}
	incoming := make(chan incomingFrame, 1)
	stopReader := make(chan struct{})
	readerDone := make(chan struct{})
	go func() {
		defer close(readerDone)
		for {
			conn.SetReadDeadline(time.Now().Add(120 * time.Second))
			kind, data, err := conn.ReadMessage()
			select {
			case incoming <- incomingFrame{kind, data, err}:
			case <-stopReader:
				return
			}
			if err != nil {
				return
			}
		}
	}()
	defer func() {
		close(stopReader)
		conn.Close() // Unblocks ReadMessage before waiting for the reader.
		<-readerDone
	}()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		var frame incomingFrame
		select {
		case frame = <-incoming:
		case <-ticker.C:
			if !session.Authenticated {
				continue
			}
			// Mailbox scan hits MySQL every tick; 5s is enough for delivery UX and
			// keeps ~100 online from paying one JSON_EXTRACT per connection/sec.
			if g.Registry.PollRealtime != nil && time.Since(session.MailPollAt) >= 5*time.Second {
				session.MailPollAt = time.Now()
				pushes, err := g.Registry.PollRealtime(session)
				if err != nil {
					// Mailbox poll failures must not drop the gameplay socket.
					log.Printf("realtime message refresh failed")
				} else {
					for _, push := range pushes {
						if write(push) != nil {
							return
						}
					}
				}
			}
			if drain() != nil {
				return
			}
			continue
		}
		kind, b, e := frame.kind, frame.data, frame.err
		if e != nil {
			closeCode := 0
			if closeError, ok := e.(*websocket.CloseError); ok {
				closeCode = closeError.Code
			}
			log.Printf("websocket disconnected authenticated=%t closeCode=%d errorType=%T", session.Authenticated, closeCode, e)
			return
		}
		if !session.Authenticated {
			log.Printf("websocket prelogin frame kind=%d bytes=%d", kind, len(b))
		}
		if kind != websocket.BinaryMessage {
			traffic.request("<non_binary>", false)
			traffic.outcome("<non_binary>", "binary MessagePack required", false)
			if write(proto.Refuse(0, "binary MessagePack required")) != nil {
				return
			}
			continue
		}
		// Client heartbeat is the MessagePack string "p", not an empty WebSocket ping.
		if bytes.Equal(b, []byte{0xa1, 'p'}) {
			traffic.request("heartbeat", true)
			pong := map[string]any{"t": time.Now().UnixMilli()}
			if g.Registry.PollChanges != nil {
				changed, err := g.Registry.PollChanges(session)
				if err != nil {
					// Never tear down the socket for a stale cross-window snapshot.
					// MySQL timeouts here were freezing clients on advisor/battle UIs.
					log.Printf("heartbeat state refresh failed")
					traffic.outcome("heartbeat", "state refresh: "+err.Error(), true)
				} else if len(changed) > 0 {
					pong["changed"] = changed
				}
			}
			if write(pong) != nil {
				return
			}
			if g.Registry.PollPushes != nil {
				pushes, err := g.Registry.PollPushes(session)
				if err != nil {
					log.Printf("heartbeat message refresh failed")
					traffic.outcome("heartbeat", "message refresh: "+err.Error(), true)
				} else {
					for _, push := range pushes {
						if write(push) != nil {
							return
						}
					}
				}
			}
			if drain() != nil {
				return
			}
			continue
		}
		var request proto.Request
		decoder := msgpack.NewDecoder(bytes.NewReader(b))
		if e = decoder.Decode(&request); e != nil {
			traffic.request("<malformed>", false)
			traffic.outcome("<malformed>", "malformed MessagePack", false)
			log.Printf("malformed request: %v", e)
			return
		}
		if request.Module == "" || request.Operation == "" {
			traffic.request("<missing_route>", false)
			traffic.outcome("<missing_route>", "missing route", false)
			log.Printf("websocket request missing route seq=%d", request.Sequence)
			if write(proto.Refuse(request.Sequence, "missing route")) != nil {
				return
			}
			continue
		}
		route := bounded(request.Module+"."+request.Operation, 128)
		traffic.request(route, false)
		result, e := g.Registry.Dispatch(session, request)
		traffic.outcome(route, responseFailure(result.Response, e), false)
		if e != nil {
			if g.Monitor == nil {
				log.Printf("handler %s.%s failed: %v", request.Module, request.Operation, e)
			}
			result.Response = proto.Refuse(request.Sequence, "local persistence or handler failure")
		}
		if g.Monitor == nil {
			log.Printf("request %s.%s seq=%d success=%t", request.Module, request.Operation, request.Sequence, result.Response.Code == nil)
		}
		if g.Monitor == nil && result.Response.Code != nil {
			log.Printf("business refusal %s.%s code=%v", request.Module, request.Operation, result.Response.Code)
		}
		for _, push := range result.BeforeResponse {
			if e = write(push); e != nil {
				return
			}
		}
		if write(result.Response) != nil {
			return
		}
		for _, push := range result.Pushes {
			if e = write(push); e != nil {
				return
			}
		}
		if drain() != nil {
			return
		}
	}
}
