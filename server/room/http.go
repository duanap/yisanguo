package room

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/coder/websocket"
	"github.com/duanap/yisanguo/server/rules"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ticket struct {
	user  string
	t     *table
	until time.Time
}
type bucket struct {
	start time.Time
	count int
}
type Server struct {
	mu      sync.Mutex
	db      *pgxpool.Pool
	rooms   map[string]*table
	tickets map[string]ticket
	limits  map[string]bucket
}

func (s *Server) Close() { s.db.Close() }
func (s *Server) Run(ctx context.Context) {
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tick.C:
			s.mu.Lock()
			list := make([]*table, 0, len(s.rooms))
			for _, t := range s.rooms {
				list = append(list, t)
			}
			for k, x := range s.tickets {
				if !now.Before(x.until) {
					delete(s.tickets, k)
				}
			}
			for k, x := range s.limits {
				if now.Sub(x.start) > time.Minute {
					delete(s.limits, k)
				}
			}
			s.mu.Unlock()
			for _, t := range list {
				if t.TryLock() {
					if t.d.Closed || t.failed || t.over() {
						t.Unlock()
						continue
					}
					go func() { defer t.Unlock(); t.advance(now) }()
				}
			}
		}
	}
}
func (s *Server) Handler(dir string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/heroes", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(rules.Heroes())
	})
	mux.Handle("GET /", http.FileServer(http.Dir(dir)))
	mux.HandleFunc("POST /api/{op}", s.api)
	mux.HandleFunc("GET /ws", s.socket)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'")
		if (strings.HasPrefix(r.URL.Path, "/api/") && r.URL.Path != "/api/heroes") || r.URL.Path == "/ws" {
			scheme := "http://"
			if r.TLS != nil {
				scheme = "https://"
			}
			if r.Header.Get("Origin") != scheme+r.Host {
				http.Error(w, "来源无效", 403)
				return
			}
			ip, _, _ := net.SplitHostPort(r.RemoteAddr)
			s.mu.Lock()
			b := s.limits[ip]
			if time.Since(b.start) > time.Minute {
				b = bucket{start: time.Now()}
			}
			b.count++
			s.limits[ip] = b
			s.mu.Unlock()
			if b.count > 240 {
				http.Error(w, "请求过于频繁", 429)
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}
func session(r *http.Request) string {
	c, err := r.Cookie("ysg")
	if err != nil || len(c.Value) != 48 {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(c.Value)))
}

type request struct{ Name, Code, Pass, Invite, Mode string }
type response struct{ Name, Code, Ticket string }

func validMode(mode string) bool { return mode == "" || mode == rules.Beacon || mode == rules.Legends }

func (s *Server) api(w http.ResponseWriter, r *http.Request) {
	var req request
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&req) != nil {
		http.Error(w, "请求无效", 400)
		return
	}
	op := r.PathValue("op")
	if op == "create" && !validMode(req.Mode) {
		http.Error(w, "不支持的牌组", 400)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	id := session(r)
	var name string
	if id != "" {
		err := s.db.QueryRow(ctx, "SELECT name FROM p2_guests WHERE id=$1 AND expires>now()", id).Scan(&name)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "服务暂不可用", 503)
			return
		}
		if err != nil {
			name = ""
		}
	}
	if op == "guest" && name == "" {
		name = strings.TrimSpace(req.Name)
		if name == "" || utf8.RuneCountInString(name) > 12 {
			http.Error(w, "昵称需为 1–12 个字", 400)
			return
		}
		secret := token()
		id = fmt.Sprintf("%x", sha256.Sum256([]byte(secret)))
		if _, err := s.db.Exec(ctx, "INSERT INTO p2_guests VALUES($1,$2,now()+interval '7 days')", id, name); err != nil {
			http.Error(w, "暂时无法创建访客", 503)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "ysg", Value: secret, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: r.TLS != nil, MaxAge: 604800})
	}
	w.Header().Set("Content-Type", "application/json")
	if name == "" {
		if op == "me" {
			json.NewEncoder(w).Encode(response{})
			return
		}
		http.Error(w, "请先设置昵称", 401)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	var current *table
	for _, t := range s.rooms {
		t.Lock()
		if !t.failed && t.g == nil {
			t.advance(now)
		}
		found := !t.d.Closed && t.d.seat(id) > 0
		t.Unlock()
		if found {
			current = t
			break
		}
	}
	if op == "create" && current == nil {
		code := number()
		for s.rooms[code] != nil {
			code = number()
		}
		t := &table{d: record{Match: token(), Code: code, Host: 1, Created: now.UnixMilli(), Seen: map[string]string{}}, store: postgres{s.db}}
		t.d.Seats[0] = member{ID: id, Name: name, Until: now.Add(time.Minute).UnixMilli()}
		t.d.Mode = req.Mode
		t.rotate(now)
		if !t.persist(false) {
			http.Error(w, "创建失败", 503)
			return
		}
		current = t
		s.rooms[code] = t
	} else if op == "join" && current == nil {
		if t := s.rooms[req.Code]; t != nil {
			t.Lock()
			defer t.Unlock()
			t.advance(now)
			d := &t.d
			i := t.empty()
			if !t.failed && !d.Closed && t.g == nil && i >= 0 && d.Expires > now.UnixMilli() &&
				((req.Pass != "" && req.Pass == d.Pass) || (req.Invite != "" && req.Invite == d.Invite)) {
				d.Seats[i] = member{ID: id, Name: name, Until: now.Add(time.Minute).UnixMilli()}
				t.reset()
				if t.empty() < 0 {
					t.revoke()
				}
				if t.persist(false) {
					current = t
					t.broadcast()
				}
			}
		}
		if current == nil {
			http.Error(w, "邀请已失效、口令错误或房间已满", 403)
			return
		}
	} else if op != "me" && op != "guest" && op != "join" && op != "create" && op != "ticket" {
		http.NotFound(w, r)
		return
	}
	out := response{Name: name}
	if current != nil {
		out.Code = current.d.Code
		if op == "ticket" {
			out.Ticket = token()
			s.tickets[out.Ticket] = ticket{id, current, now.Add(20 * time.Second)}
		}
	}
	json.NewEncoder(w).Encode(out)
}

type peer struct {
	conn  *websocket.Conn
	queue chan snapshot
	once  sync.Once
}

func (p *peer) stop(code websocket.StatusCode, reason string) {
	p.once.Do(func() { go p.conn.Close(code, reason) })
}
func (p *peer) send(s snapshot) {
	select {
	case p.queue <- s:
	default:
		p.stop(4003, "resync")
	}
}
func (s *Server) socket(w http.ResponseWriter, r *http.Request) {
	id := session(r)
	if id == "" {
		http.Error(w, "访客会话无效", 401)
		return
	}
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(4096)
	auth, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	_, b, err := conn.Read(auth)
	cancel()
	if err != nil {
		return
	}
	s.mu.Lock()
	tk, ok := s.tickets[string(b)]
	delete(s.tickets, string(b))
	s.mu.Unlock()
	if !ok || tk.user != id || time.Now().After(tk.until) {
		conn.Close(4001, "ticket")
		return
	}
	t := tk.t
	p := &peer{conn: conn, queue: make(chan snapshot, 32)}
	t.Lock()
	now := time.Now()
	t.advance(now)
	i := t.d.seat(id) - 1
	if i < 0 || t.d.Closed {
		t.Unlock()
		conn.Close(4002, "closed")
		return
	}
	if old := t.peers[i]; old != nil {
		old.stop(4001, "replaced")
	}
	t.peers[i] = p
	if t.g == nil && !t.failed {
		t.d.Seats[i].Until = 0
		if t.d.Host == 0 {
			t.d.Host = i + 1
			t.rotate(now)
		}
		t.persist(false)
	}
	t.broadcast()
	t.Unlock()
	ctx, done := context.WithCancel(r.Context())
	defer func() {
		done()
		t.Lock()
		defer t.Unlock()
		if t.peers[i] != p {
			return
		}
		t.peers[i] = nil
		if t.g == nil && !t.failed && !t.d.Closed {
			t.reset()
			t.d.Seats[i].Until = time.Now().Add(time.Minute).UnixMilli()
			t.persist(false)
		}
		t.broadcast()
	}()
	go func() {
		ping := time.NewTicker(5 * time.Second)
		defer ping.Stop()
		for {
			var err error
			select {
			case <-ctx.Done():
				return
			case msg := <-p.queue:
				data, _ := json.Marshal(msg)
				wc, cancel := context.WithTimeout(ctx, 3*time.Second)
				err = conn.Write(wc, websocket.MessageText, data)
				cancel()
			case <-ping.C:
				pc, cancel := context.WithTimeout(ctx, 4*time.Second)
				err = conn.Ping(pc)
				cancel()
			}
			if err != nil {
				conn.CloseNow()
				return
			}
		}
	}()
	start := time.Now()
	count := 0
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
		now := time.Now()
		if now.Sub(start) > time.Second {
			count = 0
			start = now
		}
		count++
		if count > 40 {
			conn.Close(4003, "rate")
			return
		}
		var a action
		if json.Unmarshal(data, &a) != nil {
			return
		}
		t.handle(i, p, a, now)
	}
}
