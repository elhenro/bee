package remote

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"time"
)

// Engine is the minimal surface the relay needs to drive a session.
// The cmd layer adapts *loop.Engine to this.
type Engine interface {
	// Send runs ONE turn with the given user text. It streams assistant text
	// deltas via onDelta (may be called many times) and returns the final text.
	Send(ctx context.Context, text string, onDelta func(string)) (string, error)
}

// Msg is one transcript entry.
type Msg struct {
	Role string `json:"role"`
	Text string `json:"text"`
}

// Options configure a Server.
type Options struct {
	Addr  string    // listen addr, e.g. ":0" or "0.0.0.0:8765"; default ":0"
	Title string    // page title / shown in UI
	Log   io.Writer // activity log sink; nil => io.Discard
}

// sseEvent is one server-sent event queued for subscribers.
type sseEvent struct {
	typ  string
	data any
}

// Server is a local web relay that drives a single bee session over LAN.
type Server struct {
	eng   Engine
	opts  Options
	log   io.Writer
	token string // random per-instance bearer token embedded in the URL path
	// life bounds every turn: it ends with the server, not with the request
	// that started the turn, so a client dropping off wifi cannot cancel the
	// agent mid-edit. Serve swaps in a context cancelled on shutdown.
	life context.Context

	mu          sync.Mutex
	history     []Msg
	subscribers map[int]chan sseEvent
	nextSub     int
	busy        bool
}

// New builds a Server. Defaults: Addr ":0", Title "bee remote", Log io.Discard.
// A random bearer token is generated; it is embedded in every route as a URL
// path prefix so only clients that received the printed URL (or scanned the QR)
// can reach the agent-execution endpoint.
func New(eng Engine, opts Options) *Server {
	if opts.Addr == "" {
		opts.Addr = ":0"
	}
	if opts.Title == "" {
		opts.Title = "bee remote"
	}
	logw := opts.Log
	if logw == nil {
		logw = io.Discard
	}
	return &Server{
		eng:         eng,
		opts:        opts,
		log:         logw,
		token:       genToken(),
		life:        context.Background(),
		subscribers: make(map[int]chan sseEvent),
	}
}

// genToken returns a 16-char URL-safe random string.
func genToken() string {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		panic("remote: crypto/rand: " + err.Error())
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// Handler returns the http mux. All routes are scoped under /<token>/ so only
// clients that received the printed URL can reach the agent endpoints.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	base := "/" + s.token
	mux.HandleFunc(base+"/", s.handleIndex)
	mux.HandleFunc(base+"/events", s.handleEvents)
	mux.HandleFunc(base+"/send", s.handleSend)
	return mux
}

func (s *Server) logf(format string, args ...any) {
	_, _ = fmt.Fprintf(s.log, "remote: "+format+"\n", args...)
}

// subscribe registers a buffered channel and returns it plus a history snapshot.
func (s *Server) subscribe() (chan sseEvent, int, []Msg) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := s.nextSub
	s.nextSub++
	ch := make(chan sseEvent, 64)
	s.subscribers[id] = ch
	replay := make([]Msg, len(s.history))
	copy(replay, s.history)
	return ch, id, replay
}

func (s *Server) unsubscribe(id int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ch, ok := s.subscribers[id]; ok {
		delete(s.subscribers, id)
		close(ch)
	}
}

// broadcast sends to all subscribers without blocking; drops on full buffer.
func (s *Server) broadcast(ev sseEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, ch := range s.subscribers {
		select {
		case ch <- ev:
		default:
		}
	}
}

// Start binds a listener and returns it plus the best LAN URL to advertise.
// The URL includes the bearer token path so the QR code carries full auth.
func (s *Server) Start() (net.Listener, string, error) {
	ln, err := net.Listen("tcp", s.opts.Addr)
	if err != nil {
		return nil, "", err
	}
	addr := ln.Addr().(*net.TCPAddr)
	port := addr.Port
	// when bound to a specific interface (loopback, the default), advertise that
	// address; only fall back to the LAN IP for an all-interfaces (--lan) bind.
	host := ""
	if addr.IP != nil && !addr.IP.IsUnspecified() {
		host = addr.IP.String()
	}
	if host == "" {
		host = LANIP()
	}
	if host == "" {
		host = "localhost"
	}
	url := fmt.Sprintf("http://%s:%d/%s/", host, port, s.token)
	return ln, url, nil
}

// Serve blocks serving on ln until ctx is done, then shuts down gracefully.
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	// handler contexts derive from base: cancelling it ends open SSE streams
	// and in-flight turns, which Shutdown alone waits on until its deadline
	base, cancelBase := context.WithCancel(context.Background())
	defer cancelBase()
	s.life = base
	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return base },
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()

	select {
	case <-ctx.Done():
		cancelBase()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shutdown)
	case err := <-errc:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}
