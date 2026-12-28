package room

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/duanap/yisanguo/server/rules"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Opt in only with a disposable loopback database. Parallel runs never share tables.
func TestPostgresHTTP(t *testing.T) {
	dsn := os.Getenv("P2_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set P2_TEST_DATABASE_URL for local integration tests")
	}
	u, err := url.Parse(dsn)
	if err != nil || (u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost") {
		t.Fatal("local database required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ns := "test_" + token()
	if _, err = db.Exec(ctx, "create schema "+ns); err != nil {
		t.Fatal(err)
	}
	defer db.Exec(context.Background(), "drop schema "+ns+" cascade")
	q := u.Query()
	q.Set("search_path", ns)
	u.RawQuery = q.Encode()
	s, err := Open(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	srv := httptest.NewServer(s.Handler(t.TempDir()))
	defer srv.Close()
	post := func(path, body string, cookie *http.Cookie, status int) (response, *http.Cookie) {
		t.Helper()
		r, _ := http.NewRequestWithContext(ctx, "POST", srv.URL+"/api/"+path, strings.NewReader(body))
		if status != 403 || path != "me" {
			r.Header.Set("Origin", srv.URL)
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		res, e := http.DefaultClient.Do(r)
		if e != nil {
			t.Fatal(e)
		}
		defer res.Body.Close()
		if res.StatusCode != status {
			t.Fatal(path, res.StatusCode, status)
		}
		var data response
		if status == 200 {
			if e = json.NewDecoder(res.Body).Decode(&data); e != nil {
				t.Fatal(e)
			}
		}
		if len(res.Cookies()) > 0 {
			cookie = res.Cookies()[0]
		}
		return data, cookie
	}
	post("me", "{}", nil, 403)
	post("create", "{}", nil, 401)
	_, host := post("guest", `{"Name":"甲"}`, nil, 200)
	if !host.HttpOnly {
		t.Fatal("readable session cookie")
	}
	_, guest := post("guest", `{"Name":"乙"}`, nil, 200)
	post("create", `{"Mode":"unknown"}`, host, 400)
	info, _ := post("create", `{"Mode":"Y160"}`, host, 200)
	same, _ := post("create", "{}", host, 200)
	if same.Code != info.Code {
		t.Fatal("duplicate room")
	}
	token1, _ := post("ticket", "{}", host, 200)
	dial := func(ticket string, cookie *http.Cookie, valid bool) (*websocket.Conn, snapshot) {
		t.Helper()
		hdr := http.Header{}
		hdr.Set("Cookie", cookie.Name+"="+cookie.Value)
		hdr.Set("Origin", srv.URL)
		c, _, e := websocket.Dial(ctx, "ws"+srv.URL[4:]+"/ws", &websocket.DialOptions{HTTPHeader: hdr})
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { c.CloseNow() })
		if e = c.Write(ctx, websocket.MessageText, []byte(ticket)); e != nil {
			t.Fatal(e)
		}
		var view snapshot
		e = wsjson.Read(ctx, c, &view)
		if valid && e != nil {
			t.Fatal(e)
		}
		if !valid && websocket.CloseStatus(e) != 4001 {
			t.Fatal("replayed or stolen ticket accepted", e)
		}
		return c, view
	}
	c1, view := dial(token1.Ticket, host, true)
	dial(token1.Ticket, host, false)
	other, _ := post("ticket", "{}", host, 200)
	dial(other.Ticket, guest, false)
	if len(view.Pass) != 6 || view.Invite == "" || view.Mode != "Y160" {
		t.Fatal("missing invitation")
	}
	join, _ := json.Marshal(request{Code: view.Code, Invite: view.Invite})
	post("join", string(join), guest, 200)
	guestTicket, _ := post("ticket", "{}", guest, 200)
	c2, g := dial(guestTicket.Ticket, guest, true)
	if g.Seat != 2 || g.Pass != "" || g.Invite != "" {
		t.Fatal("private lobby data")
	}
	if err = wsjson.Write(ctx, c2, action{Type: "invite", Match: g.Match}); err != nil {
		t.Fatal(err)
	}
	if err = wsjson.Read(ctx, c2, &g); err != nil || g.Error == "" {
		t.Fatal("guest rotated invite", err)
	}
	if err = wsjson.Write(ctx, c1, action{Type: "leave", Match: view.Match}); err != nil {
		t.Fatal(err)
	}
	if err = wsjson.Read(ctx, c2, &g); err != nil || g.Host != 2 || g.Invite == view.Invite {
		t.Fatal("host transfer failed", err)
	}
	post("join", string(join), host, 403)
	// A conflicting revision must not insert a result. Repeating an archive
	// update must not produce another result for the same match.
	store := postgres{s.db}
	archive, err := rules.NewBeaconRoom().Save()
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"", rules.Beacon, rules.Legends} {
		if err = store.commit(record{Code: "mode" + mode, Mode: mode, Match: token(), Rev: 1, State: archive}, ""); err != nil {
			t.Fatal(err)
		}
	}
	reloaded, err := Open(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer reloaded.Close()
	if !reloaded.rooms["mode"+rules.Legends].failed || !reloaded.rooms["mode"].failed || reloaded.rooms["mode"+rules.Beacon].failed {
		t.Fatal("archive mode guard")
	}
	d := record{Code: "test", Match: token(), Rev: 1}
	if err = store.commit(d, ""); err != nil {
		t.Fatal(err)
	}
	if err = store.commit(d, "invalid"); err == nil {
		t.Fatal("stale write")
	}
	for i := int64(2); i <= 3; i++ {
		d.Rev = i
		if err = store.commit(d, "ok"); err != nil {
			t.Fatal(err)
		}
	}
	var count int
	if err = s.db.QueryRow(ctx, "select count(*) from p2_results where result='ok'").Scan(&count); err != nil || count != 1 {
		t.Fatal("missing or duplicated result", count, err)
	}
	c1.CloseNow()
	c2.CloseNow()
	// Wait for the handler to persist the disconnected seat before closing DB.
	room := s.rooms[view.Code]
	for {
		room.Lock()
		gone := room.peers[1] == nil
		room.Unlock()
		if gone {
			break
		}
		if ctx.Err() != nil {
			t.Fatal(ctx.Err())
		}
		time.Sleep(time.Millisecond)
	}
}
