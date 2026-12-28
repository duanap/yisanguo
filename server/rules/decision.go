package rules

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Slots are 1-based positions in the private hand for this window only.
// An empty Slots list means end play / pass. Pick uses Choice 1 or 2.
type Command struct {
	Skill                        int `json:",omitempty"`
	ID                           string
	Window, Seat, Choice, Target int
	Slots                        []int
	At                           int64
}

var ErrInvalid = errors.New("invalid decision")
var ErrStale = errors.New("stale window or time")
var ErrConflict = errors.New("command ID reused")

// Apply returns the original decision number for an identical retry.
// Seat zero is reserved for a trusted clock tick, never a player command.
func (g *Game) Apply(c Command) (int, error) {
	s := &g.s
	if c.ID == "" || !validID(c.ID) {
		return 0, ErrInvalid
	}
	key := fmt.Sprintf("%d/%s", c.Seat, c.ID)
	if idx, ok := g.receipts[key]; ok {
		old := g.inputs[idx]
		if old.Skill != c.Skill || old.At != c.At || old.Window != c.Window || old.Target != c.Target || old.Choice != c.Choice || !slices.Equal(old.Slots, c.Slots) {
			return 0, ErrConflict
		}
		return idx + 1, nil
	}
	if s.Phase == Over || c.Window != s.Window || c.At < s.Now || c.At > s.Deadline {
		return 0, ErrStale
	}
	if c.Seat == 0 {
		if c.Skill != 0 || c.At <= s.Now || len(c.Slots) > 0 || c.Choice != 0 || c.Target != 0 {
			return 0, ErrInvalid
		}
	} else {
		if c.At == s.Deadline {
			return 0, ErrStale
		}
		if !g.valid(c) {
			return 0, ErrInvalid
		}
	}
	// Work on separate card buffers. Invalid transitions never reach the log.
	next := *g
	ns := &next.s
	if ns.Legends != nil {
		x := *ns.Legends
		ns.Legends = &x
	}
	if s.Field != nil {
		ns.Field = s.Field.clone()
	}
	ns.Deck = slices.Clone(s.Deck)
	ns.Discard = slices.Clone(s.Discard)
	for i := 1; i <= 5; i++ {
		ns.Seats[i].Hand = slices.Clone(s.Seats[i].Hand)
	}
	if ns.Phase == Play {
		ns.Budget -= c.At - ns.Now
	}
	ns.Now = c.At
	if c.Seat != 0 {
		next.act(c)
	} else if ns.Now == ns.Deadline {
		next.expire()
	}
	if err := next.Check(); err != nil {
		return 0, err
	}
	c.Slots = slices.Clone(c.Slots)
	next.receipts[key] = len(next.inputs)
	next.inputs = append(next.inputs, c)
	*g = next
	return len(g.inputs), nil
}
func validID(s string) bool {
	if len(s) > 80 {
		return false
	}
	return strings.IndexFunc(s, func(r rune) bool { return r < 33 || r > 126 }) < 0
}
func (g *Game) valid(c Command) bool {
	s := &g.s
	if c.Seat < 1 || c.Seat > 5 {
		return false
	}
	if c.Skill != 0 {
		return c.Skill > 0 && c.Skill <= len(g.skills(c.Seat)) && c.Choice == 0 && c.Target == 0 && len(c.Slots) == 0
	}
	p := s.Seats[c.Seat]
	if s.Phase == Pick {
		return p.Avatar == "" && (c.Choice == 1 || c.Choice == 2) && len(c.Slots) == 0 && c.Target == 0
	}
	if s.Field != nil {
		return g.campValid(c)
	}
	if c.Seat != s.Actor || c.Choice != 0 || len(c.Slots) > len(p.Hand) {
		return false
	}
	var seen [41]bool
	for _, j := range c.Slots {
		if j < 1 || j > len(p.Hand) || seen[j] {
			return false
		}
		seen[j] = true
	}
	if s.Phase == Drop {
		return len(c.Slots) == len(p.Hand)-p.HP && c.Target == 0
	}
	if len(c.Slots) == 0 {
		return c.Target == 0
	}
	if len(c.Slots) != 1 {
		return false
	}
	kind := Kind(p.Hand[c.Slots[0]-1])
	switch s.Phase {
	case Play:
		if kind == "进袭" {
			return !s.Attacked && (c.Target == g.next(c.Seat, 1) || c.Target == g.next(c.Seat, -1))
		}
		return c.Target == 0 && (kind == "整备" || kind == "军医" && p.HP < p.Max)
	case Defend:
		return kind == "守势" && c.Target == 0
	case Rescue:
		return kind == "军医" && c.Target == 0
	}
	return false
}
func (g *Game) expire() {
	s := &g.s
	if s.Phase == Pick {
		for i := 1; i <= 5; i++ {
			if s.Seats[i].Avatar == "" {
				g.act(Command{Seat: i, Choice: 1})
			}
		}
		return
	}
	if s.Field != nil && g.campTimeout() {
		return
	}
	c := Command{Seat: s.Actor}
	if s.Phase == Drop {
		p := s.Seats[s.Actor]
		for i := 1; i <= len(p.Hand)-p.HP; i++ {
			c.Slots = append(c.Slots, i)
		}
	}
	g.act(c)
}
func (g *Game) act(c Command) {
	s := &g.s
	if c.Skill != 0 {
		g.skill(c)
		return
	}
	p := &s.Seats[c.Seat]
	if s.Phase == Pick {
		p.Avatar = p.Choices[c.Choice-1]
		if s.Legends != nil {
			for _, h := range roster {
				if h.Name == p.Avatar {
					s.Legends.IDs[c.Seat] = h.ID
				}
			}
		}
		for _, q := range s.Seats[1:] {
			if q.Avatar == "" {
				return
			}
		}
		g.deal()
		return
	}
	if s.Phase == Drop {
		var ids []int
		for _, j := range c.Slots {
			ids = append(ids, p.Hand[j-1])
		}
		g.discard(c.Seat, ids)
		g.endTurn()
		return
	}
	if s.Field != nil {
		g.campAct(c)
		return
	}
	if len(c.Slots) == 0 {
		switch s.Phase {
		case Play:
			if len(p.Hand) > p.HP {
				g.wait(Drop, c.Seat, 15000)
			} else {
				g.endTurn()
			}
		case Defend:
			p.HP--
			g.emit("受伤", s.Current, c.Seat, "1")
			if p.HP <= 0 {
				g.wait(Rescue, s.Current, 12000)
			} else {
				g.resolve()
			}
		case Rescue:
			s.Asked++
			next := g.next(c.Seat, 1)
			if next == s.Current {
				g.death()
			} else {
				g.wait(Rescue, next, 12000)
			}
		}
		return
	}
	id := p.Hand[c.Slots[0]-1]
	g.remove(c.Seat, id)
	target := c.Target
	if s.Phase == Rescue {
		target = s.Victim
	}
	g.emit("使用", c.Seat, target, Kind(id))
	switch Kind(id) {
	case "进袭":
		s.Pending = id
		s.Victim = target
		s.Attacked = true
		g.wait(Defend, target, 10000)
	case "守势":
		s.Discard = append(s.Discard, id)
		g.resolve()
	case "军医":
		if s.Phase == Play {
			target = c.Seat
		}
		s.Seats[target].HP++
		g.emit("回复", c.Seat, target, "1")
		s.Discard = append(s.Discard, id)
		if s.Phase == Play {
			g.resumePlay()
		} else if s.Seats[target].HP > 0 {
			g.resolve()
		} else {
			g.wait(Rescue, c.Seat, 12000)
		}
	case "整备":
		s.Pending = id
		if g.draw(c.Seat, 2) {
			g.resolve()
		}
	}
}
