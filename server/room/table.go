package room

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"math/big"
	"sync"
	"time"

	"github.com/duanap/yisanguo/server/rules"
)

func token() string { var b [24]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }
func number() string {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("%06d", n.Int64())
}

type table struct {
	sync.Mutex
	store  store
	d      record
	g      *rules.Game
	base   time.Time
	peers  [5]*peer
	failed bool
}
type action struct {
	Skill                  int `json:",omitempty"`
	Type, Match, ID        string
	Roster                 int64
	Ready                  bool
	Window, Choice, Target int
	Slots                  []int
}
type publicSeat struct {
	Name          string
	Ready, Online bool
}
type snapshot struct {
	Mode                                        string
	Roster                                      int64
	Code, Match, Name, Pass, Invite, Error, Ack string
	Seat, Host                                  int
	LobbyMS, InviteMS, Remaining                int64
	Players                                     [5]publicSeat
	View                                        *rules.View
	Events                                      []rules.Event
}

func (t *table) elapsed(now time.Time) int64 { return max(0, now.Sub(t.base).Milliseconds()) }
func (t *table) over() bool                  { return t.g != nil && t.g.Finished() }
func (t *table) view(i int, now time.Time) snapshot {
	if t.failed {
		return snapshot{Error: "房间已暂停，请联系本地管理员"}
	}
	d := &t.d
	out := snapshot{Code: d.Code, Match: d.Match, Name: d.Seats[i].Name, Seat: i + 1, Host: d.Host}
	out.Mode = d.Mode
	for j, p := range d.Seats {
		out.Players[j] = publicSeat{p.Name, p.Ready, t.peers[j] != nil}
	}
	if t.g == nil {
		out.Roster = d.Roster
		out.LobbyMS = max(0, d.Created+900000-now.UnixMilli())
		if d.Host == i+1 && d.Expires > now.UnixMilli() {
			out.Pass = d.Pass
			out.Invite = d.Invite
			out.InviteMS = d.Expires - now.UnixMilli()
		}
	} else {
		v := t.g.View(i + 1)
		if v.Prompt != nil {
			v.Prompt.Remaining = max(0, v.Prompt.Remaining-t.elapsed(now))
		}
		if v.Phase == rules.Play && v.Current == i+1 {
			v.ActiveRemaining = max(0, v.ActiveRemaining-t.elapsed(now))
		}
		out.View = &v
		if v.Phase != rules.Over {
			out.Remaining = max(0, t.g.Timeout().At-t.g.Now()-t.elapsed(now))
		}
		events := t.g.Events()
		out.Events = events[max(0, len(events)-16):]
	}
	return out
}
func (t *table) broadcast() {
	now := time.Now()
	for i, c := range t.peers {
		if c != nil {
			c.send(t.view(i, now))
		}
	}
}

// The table mutex prevents observing candidate state during a commit.
// A failed commit quarantines the room, including uncertain commit outcomes.
func (t *table) persist(resetClock bool) bool {
	if t.failed {
		return false
	}
	var result string
	if t.g != nil {
		b, err := t.g.Save()
		if err != nil {
			t.failed = true
			t.broadcast()
			return false
		}
		t.d.State = b
		result = t.g.View(0).Result
	}
	t.d.Rev++
	if err := t.store.commit(t.d, result); err != nil {
		log.Printf("room %s: storage failure (%T)", t.d.Code, err)
		t.failed = true
		t.broadcast()
		return false
	}
	if resetClock {
		t.base = time.Now()
	}
	return true
}
func (t *table) reset() {
	t.d.Roster++
	for i := range t.d.Seats {
		t.d.Seats[i].Ready = false
	}
}
func (t *table) rotate(now time.Time) {
	old := t.d.Pass
	for t.d.Pass == old {
		t.d.Pass = number()
	}
	t.d.Invite = token()
	t.d.Expires = now.Add(10 * time.Minute).UnixMilli()
}
func (t *table) revoke() { t.d.Invite = ""; t.d.Pass = ""; t.d.Expires = 0 }
func (t *table) empty() int {
	for i, p := range t.d.Seats {
		if p.ID == "" {
			return i
		}
	}
	return -1
}
func (t *table) leave(i int, now time.Time) {
	d := &t.d
	if t.g != nil {
		d.Seats[i].Left = true
		for _, p := range d.Seats {
			if !p.Left {
				return
			}
		}
		d.Closed = true
		return
	}
	full := t.empty() < 0
	d.Seats[i] = member{}
	t.reset()
	if d.Host == i+1 {
		d.Host = 0
		t.revoke()
		for k := 1; k < 5; k++ {
			j := (i + k) % 5
			if t.peers[j] != nil {
				d.Host = j + 1
				t.rotate(now)
				break
			}
		}
	} else if full {
		t.revoke()
	}
	for _, p := range d.Seats {
		if p.ID != "" {
			return
		}
	}
	d.Closed = true
}
func (t *table) advance(now time.Time) {
	if t.d.Closed || t.failed || t.over() {
		return
	}
	if t.g != nil {
		timeout := t.g.Timeout()
		at := t.g.Now() + t.elapsed(now)
		if at >= timeout.At {
			if _, err := t.g.Apply(timeout); err != nil {
				t.failed = true
				t.broadcast()
				return
			}
			if t.persist(true) {
				t.broadcast()
			}
		} else if t.elapsed(now) >= 2000 {
			// Bound time credited after a process crash without notifying other seats.
			if _, err := t.g.Apply(t.g.Tick(at)); err != nil {
				t.failed = true
				t.broadcast()
				return
			}
			t.persist(true)
		}
		return
	}
	if now.UnixMilli() >= t.d.Created+900000 {
		t.d.Closed = true
		if t.persist(false) {
			for _, c := range t.peers {
				if c != nil {
					c.stop(4002, "expired")
				}
			}
		}
		return
	}
	changed := false
	for i, p := range t.d.Seats {
		if p.ID != "" && p.Until > 0 && p.Until <= now.UnixMilli() && t.peers[i] == nil {
			t.leave(i, now)
			changed = true
		}
	}
	if changed && t.persist(false) {
		t.broadcast()
	}
}
func (t *table) handle(i int, c *peer, a action, now time.Time) {
	t.Lock()
	defer t.Unlock()
	if t.peers[i] != c {
		return
	}
	t.advance(now)
	if t.failed || t.d.Closed {
		return
	}
	bad := func() { s := t.view(i, time.Now()); s.Error = "操作已失效，请按当前提示重试"; c.send(s) }
	if a.Match != t.d.Match {
		bad()
		return
	}
	switch a.Type {
	case "leave":
		if t.g != nil && !t.over() {
			bad()
			return
		}
		t.leave(i, now)
		if t.persist(false) {
			t.peers[i] = nil
			c.stop(4002, "left")
			t.broadcast()
		}
	case "invite":
		if t.g != nil || t.d.Host != i+1 || t.empty() < 0 {
			bad()
			return
		}
		t.rotate(now)
		if t.persist(false) {
			t.broadcast()
		}
	case "ready":
		if t.g != nil || a.Roster != t.d.Roster {
			bad()
			return
		}
		t.d.Seats[i].Ready = a.Ready
		start := true
		for j, p := range t.d.Seats {
			if !p.Ready || t.peers[j] == nil {
				start = false
			}
		}
		if start {
			if t.d.Mode == rules.Legends {
				t.g = rules.NewLegendsRoom()
			} else if t.d.Mode == rules.Beacon {
				t.g = rules.NewBeaconRoom()
			} else {
				t.g = rules.NewRoom()
			}
			t.revoke()
			t.d.Host = 0
		}
		if t.persist(start) {
			t.broadcast()
		}
	case "act":
		if t.g == nil || a.ID == "" || len(a.ID) > 80 {
			bad()
			return
		}
		key := fmt.Sprintf("%d/%s", i, a.ID)
		payload, _ := json.Marshal(a)
		ack := func() { v := t.view(i, time.Now()); v.Ack = a.ID; c.send(v) }
		if old, ok := t.d.Seen[key]; ok {
			if old != string(payload) {
				bad()
			} else {
				ack()
			}
			return
		}
		if t.over() {
			bad()
			return
		}
		phase := t.g.View(0).Phase
		_, err := t.g.Apply(rules.Command{Skill: a.Skill, ID: a.ID, Window: a.Window, Seat: i + 1, Choice: a.Choice, Slots: a.Slots, Target: a.Target, At: t.g.Now() + t.elapsed(now)})
		if err != nil {
			bad()
			return
		}
		t.d.Seen[key] = string(payload)
		if t.persist(true) {
			if (phase != rules.Pick && phase != rules.Contest) || phase != t.g.View(0).Phase {
				for j, other := range t.peers {
					if j != i && other != nil {
						other.send(t.view(j, time.Now()))
					}
				}
			}
			ack()
		}
	default:
		bad()
	}
}
