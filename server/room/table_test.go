package room

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/duanap/yisanguo/server/rules"
	"strings"
	"testing"
	"time"
)

type memory struct {
	writes int
	fail   bool
	last   []byte
}

func (m *memory) commit(d record, _ string) error {
	if m.fail {
		return errors.New("simulated write failure")
	}
	m.writes++
	m.last, _ = json.Marshal(d)
	return nil
}
func five() (*table, *memory) {
	repo := &memory{}
	t := &table{store: repo, d: record{Match: "abc", Code: "100000", Host: 1, Created: time.Now().UnixMilli(), Seen: map[string]string{}}}
	for i := range t.peers {
		t.d.Seats[i] = member{ID: fmt.Sprint(i + 1), Name: fmt.Sprint(i + 1)}
		t.peers[i] = &peer{queue: make(chan snapshot, 32)}
	}
	return t, repo
}
func drained(c *peer) snapshot {
	var last snapshot
	for len(c.queue) > 0 {
		last = <-c.queue
	}
	return last
}
func startFive(t *testing.T) (*table, *memory) {
	t.Helper()
	room, repo := five()
	for i, c := range room.peers {
		room.handle(i, c, action{Match: "abc", Type: "ready", Ready: true}, time.Now())
	}
	for i, c := range room.peers {
		msg := drained(c)
		if msg.View == nil || msg.View.Phase != rules.Pick || len(msg.View.Prompt.Choices) != 2 || msg.Pass != "" {
			t.Fatal(i, msg)
		}
	}
	return room, repo
}
func TestRosterExpiry(t *testing.T) {
	r, _ := five()
	now := time.Now()
	r.peers[0] = nil
	r.d.Seats[0].Until = now.Add(time.Minute).UnixMilli()
	r.d.Seats[1].Ready = true
	r.advance(now.Add(59 * time.Second))
	if r.d.Host != 1 {
		t.Fatal("seat released early")
	}
	r.advance(now.Add(time.Minute))
	if r.d.Host != 2 || r.d.Seats[1].Ready || r.d.Seats[0].ID != "" {
		t.Fatal("bad host transfer")
	}
	if r.view(1, now).Invite == "" || r.view(2, now).Invite != "" || r.view(1, now.Add(12*time.Minute)).Pass != "" {
		t.Fatal("invitation")
	}
	r.handle(1, r.peers[1], action{Match: "abc", Type: "ready", Ready: true}, now)
	if r.d.Seats[1].Ready || drained(r.peers[1]).Error == "" {
		t.Fatal("stale ready")
	}
	r.peers = [5]*peer{}
	r.advance(now.Add(16 * time.Minute))
	if !r.d.Closed {
		t.Fatal("lobby did not expire")
	}
}
func TestSeatIsolationAndReceipts(t *testing.T) {
	r, m := startFive(t)
	pick := action{Match: "abc", Type: "act", ID: "one", Window: 1, Choice: 2}
	r.handle(0, r.peers[0], pick, r.base)
	if drained(r.peers[0]).Ack != "one" {
		t.Fatal("missing receipt")
	}
	for _, c := range r.peers[1:] {
		if len(c.queue) != 0 {
			t.Fatal("private pick broadcast")
		}
	}
	n := m.writes
	r.handle(0, r.peers[0], pick, r.base)
	if m.writes != n || drained(r.peers[0]).Ack != "one" {
		t.Fatal("duplicate")
	}
	pick.Choice = 1
	r.handle(0, r.peers[0], pick, r.base)
	if m.writes != n || drained(r.peers[0]).Error == "" {
		t.Fatal("conflict accepted")
	}
	r.advance(r.base.Add(20 * time.Second))
	active := r.g.View(0).Current - 1
	other := (active + 1) % 5
	v := r.view(active, r.base)
	payload, _ := json.Marshal(r.view(other, r.base))
	if strings.Contains(string(payload), "Choices") || strings.Contains(string(payload), "Key") || strings.Contains(string(payload), "Seen") {
		t.Fatal("internal fields")
	}
	if len(v.View.Hand) != 6 || v.View.Prompt == nil || r.view(other, r.base).View.Prompt != nil {
		t.Fatal("hand visibility")
	}
	end := action{Match: "abc", Type: "act", ID: "end", Window: v.View.Prompt.Window}
	n = m.writes
	r.handle(other, r.peers[other], end, r.base)
	r.handle(active, &peer{}, end, r.base)
	invalid := end
	invalid.Match = "another"
	r.handle(active, r.peers[active], invalid, r.base)
	if m.writes != n {
		t.Fatal("unauthorized mutation")
	}
	r.advance(r.base.Add(2 * time.Second))
	restored, err := rules.Restore(r.d.State)
	if err != nil || restored.View(active+1).Prompt.Remaining != 43000 {
		t.Fatal("clock checkpoint", err)
	}
	r.handle(active, r.peers[active], end, r.base.Add(43*time.Second))
	if r.g.View(0).Phase != rules.Drop || drained(r.peers[active]).Error == "" {
		t.Fatal("deadline did not win")
	}
}
func TestFailedCommitQuarantines(t *testing.T) {
	r, m := startFive(t)
	m.fail = true
	r.handle(0, r.peers[0], action{Type: "act", ID: "p", Match: "abc", Window: 1, Choice: 1}, r.base)
	if !r.failed {
		t.Fatal("room still live")
	}
	for _, c := range r.peers {
		msg := drained(c)
		if msg.Error == "" || msg.View != nil || msg.Ack != "" {
			t.Fatal("uncommitted choice leaked")
		}
	}
	var prior record
	if err := json.Unmarshal(m.last, &prior); err != nil {
		t.Fatal(err)
	}
	g, err := rules.Restore(prior.State)
	if err != nil || g.View(1).Prompt == nil {
		t.Fatal("lost pending choice")
	}
}
