package rules

import (
	"fmt"
	"slices"
)

const (
	Contest = "争印"
	Claim   = "分粮"
	Support = "援防"
	Respond = "援攻"
	Revise  = "改令"
)

type camp struct {
	Orders  int
	Linked  bool
	Gear    [4]int
	Delayed []int
}
type CampView struct {
	Orders        int
	Linked        bool
	Gear, Delayed []Face
}
type step struct {
	Op                      string
	From, To, N             int
	Element                 string
	Pierced, Spread, Direct bool
}
type battlefield struct {
	Ruling    int
	Aid       int
	Camps     [6]camp
	Queue     []step
	Waiting   step
	Pool      []int
	Locked    [6]int
	DrawBonus int
	Ignore    [6]int
}

func (f *battlefield) clone() *battlefield {
	c := *f
	c.Queue = slices.Clone(f.Queue)
	c.Pool = slices.Clone(f.Pool)
	for i, p := range f.Camps {
		c.Camps[i].Delayed = slices.Clone(p.Delayed)
	}
	return &c
}
func (f *battlefield) check(check func([]int) error) error {
	if f.Ruling != 0 {
		if err := check([]int{f.Ruling}); err != nil {
			return err
		}
	}
	if f.Aid != 0 {
		if err := check([]int{f.Aid}); err != nil {
			return err
		}
	}
	if err := check(f.Pool); err != nil {
		return err
	}
	for i, c := range f.Camps {
		if c.Orders < 0 || c.Orders > 3 || f.Ignore[i] < 0 {
			return ErrInvalid
		}
		if err := check(c.Delayed); err != nil {
			return err
		}
		for _, id := range append(c.Gear[:], f.Locked[i]) {
			if id != 0 {
				if err := check([]int{id}); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
func (f *battlefield) has(i int, e effect) bool {
	for _, id := range f.Camps[i].Gear {
		if id != 0 && catalog[id] == e {
			return true
		}
	}
	return false
}
func (g *Game) campView(v *View) {
	f := g.s.Field
	for i, c := range f.Camps[1:] {
		cv := &CampView{Orders: c.Orders, Linked: c.Linked}
		for _, id := range c.Gear {
			if id != 0 {
				cv.Gear = append(cv.Gear, face(id))
			}
		}
		for _, id := range c.Delayed {
			cv.Delayed = append(cv.Delayed, face(id))
		}
		v.Seats[i].Camp = cv
	}
	for _, id := range f.Pool {
		v.Pool = append(v.Pool, face(id))
	}
	if g.s.Pending != 0 {
		v.Focus = g.name(g.s.Pending)
	}
	if f.Ruling != 0 {
		c := f.Camps[g.s.Current].Delayed
		r := face(f.Ruling)
		v.Focus = fmt.Sprintf("%s · %s%s%d", g.name(c[len(c)-1]), r.Name, r.Suit, r.Rank)
	}
}
func (g *Game) distance(i, j int) int {
	f := g.s.Field
	d := 5
	for _, dir := range []int{-1, 1} {
		a := i
		for k := 1; k <= 5; k++ {
			a = g.next(a, dir)
			if a == j {
				d = min(k, d)
				break
			}
		}
	}
	if f.has(j, hill) {
		d++
	}
	if f.has(i, bay) {
		d--
	}
	return max(1, d)
}
func (g *Game) eligible(i, j int, e effect) bool {
	s := &g.s
	f := s.Field
	if j < 1 || j > 5 || i == j || s.Seats[j].Dead {
		return false
	}
	switch e {
	case assault, ember, storm:
		return !s.Attacked && (f.has(i, lance) || g.distance(i, j) == 1)
	case raid:
		return len(s.Seats[j].Hand) > 0
	case duel:
		return len(s.Seats[j].Hand) > 0 && len(s.Seats[i].Hand) > 1
	case raidCamp:
		return f.Camps[j].Gear[0] != 0
	case relay:
		return j != g.next(i, 1)
	case mist, trap:
		return !slices.ContainsFunc(f.Camps[j].Delayed, func(id int) bool { return catalog[id] == e })
	case volley, supply, beacons:
		return true
	}
	return false
}
func targeted(e effect) bool {
	switch e {
	case assault, ember, storm, raid, duel, raidCamp, relay, mist, trap, volley, supply, beacons:
		return true
	}
	return false
}
func (g *Game) usable(i int, e effect) bool {
	s := &g.s
	f := s.Field
	switch s.Phase {
	case Play:
		switch e {
		case medic:
			return s.Seats[i].HP < s.Seats[i].Max
		case guard, bridge, fortify:
			return false
		case douse:
			return f.Camps[i].Linked || s.Seats[i].HP < s.Seats[i].Max
		case forge:
			return !slices.ContainsFunc(f.Camps[i].Delayed, func(id int) bool { return catalog[id] == forge })
		}
		return !targeted(e)
	case Drop, Contest, Revise:
		return true
	case Defend:
		return e == guard || e == bridge && f.Waiting.From != 0 && !s.Seats[f.Waiting.From].Dead
	case Rescue:
		return e == medic
	case Support:
		return e == guard
	case Respond:
		return e == assault || e == ember || e == storm
	case Claim:
		return e == fortify
	}
	return false
}
func (g *Game) canJudge(i int) bool {
	s := &g.s
	return s.Field.has(i, mail) && (s.Phase == Support || s.Phase == Defend && !s.Field.Waiting.Pierced)
}
func (g *Game) campPrompt(v *View, w *Prompt, i int) {
	s := &g.s
	f := s.Field
	if s.Phase == Contest {
		if f.Locked[i] != 0 || i != f.Waiting.From && i != f.Waiting.To {
			return
		}
		w.Required = 1
	} else if s.Actor != i {
		return
	}
	v.Prompt = w
	if s.Phase == Drop {
		w.Required = len(v.Hand) - s.Seats[i].HP
	}
	if s.Phase == Claim {
		for _, c := range v.Pool {
			w.Buttons = append(w.Buttons, c.Name+fmt.Sprint(" ", c.Suit, c.Rank))
		}
	}
	if g.canJudge(i) {
		w.Buttons = []string{"星盘判定"}
	}
	w.Options = map[int][]int{}
	for k, id := range s.Seats[i].Hand {
		e := catalog[id]
		if s.Phase == Play && targeted(e) {
			for j := 1; j <= 5; j++ {
				if g.eligible(i, j, e) {
					w.Options[k+1] = append(w.Options[k+1], j)
				}
			}
			if len(w.Options[k+1]) == 0 {
				continue
			}
		} else if !g.usable(i, e) {
			continue
		}
		w.Allowed = append(w.Allowed, k+1)
	}
}
func (g *Game) campValid(c Command) bool {
	w := g.View(c.Seat).Prompt
	if w == nil {
		return false
	}
	if c.Choice != 0 {
		return len(c.Slots) == 0 && c.Target == 0 && c.Choice > 0 && c.Choice <= len(w.Buttons)
	}
	if len(c.Slots) == 0 {
		return w.Required == 0 && c.Target == 0 && g.s.Phase != Claim
	}
	if len(c.Slots) != max(1, w.Required) {
		return false
	}
	for k, x := range c.Slots {
		if !slices.Contains(w.Allowed, x) || slices.Contains(c.Slots[:k], x) {
			return false
		}
	}
	targets := w.Options[c.Slots[0]]
	if len(targets) == 0 {
		return c.Target == 0
	}
	return slices.Contains(targets, c.Target)
}
func (g *Game) campTimeout() bool {
	s := &g.s
	switch s.Phase {
	case Claim:
		g.campAct(Command{Seat: s.Actor, Choice: 1})
		return true
	case Contest:
		w := s.Field.Waiting
		for _, i := range []int{w.From, w.To} {
			if s.Phase == Contest && s.Field.Locked[i] == 0 {
				g.campAct(Command{Seat: i, Slots: []int{1}})
			}
		}
		return true
	}
	return false
}
func (g *Game) order(i, n int) {
	if i == 0 || g.s.Seats[i].Dead {
		return
	}
	c := &g.s.Field.Camps[i]
	c.Orders = max(0, min(3, c.Orders+n))
}
func (g *Game) heal(i int) {
	p := &g.s.Seats[i]
	if !p.Dead && p.HP < p.Max {
		p.HP++
		g.emit("回复", i, 0, "1")
	}
}
func (g *Game) unequip(i, k, take int) {
	if g.s.Field.Camps[i].Gear[k] != 0 && g.hero(i) == "孙尚香" {
		g.announce(i, 0)
		g.order(i, 1)
	}
	g.moveGear(i, k, take)
}
func (g *Game) moveGear(i, k int, take int) {
	s := &g.s
	f := s.Field
	c := &f.Camps[i]
	id := c.Gear[k]
	if id == 0 {
		return
	}
	c.Gear[k] = 0
	if take == 0 {
		s.Discard = append(s.Discard, id)
	} else {
		s.Seats[take].Hand = append(s.Seats[take].Hand, id)
	}
	g.emit("卸装", i, take, g.name(id))
	if catalog[id] == snow {
		g.heal(i)
	}
}
func (g *Game) clearGear(i int) {
	if g.hero(i) == "孙尚香" && g.s.Field.Camps[i].Gear != [4]int{} {
		g.announce(i, 0)
		g.order(i, 1)
	}
	for k := range 4 {
		g.moveGear(i, k, 0)
	}
}
func (g *Game) clearCamp(i int) {
	g.clearGear(i)
	c := &g.s.Field.Camps[i]
	g.s.Discard = append(g.s.Discard, c.Delayed...)
	*c = camp{}
}
func (g *Game) judge(i int) Face {
	if !g.ensure(1) {
		return Face{}
	}
	s := &g.s
	id := s.Deck[0]
	s.Deck = s.Deck[1:]
	r := face(id)
	g.emit("判定", i, 0, fmt.Sprint(r.Name, r.Suit, r.Rank))
	s.Discard = append(s.Discard, id)
	return r
}
func red(r Face) bool { return r.Suit == "♥" || r.Suit == "♦" }
