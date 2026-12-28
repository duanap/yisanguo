package rules

import (
	"fmt"
	"slices"
)

// A continuation holds only values. Nested work goes ahead of the remaining
// targets. Waiting is separate so a timeout or restart cannot pop two frames.
func (f *battlefield) before(steps ...step) { f.Queue = append(slices.Clone(steps), f.Queue...) }
func (g *Game) campStart() {
	s := &g.s
	f := s.Field
	f.DrawBonus = 0
	if f.has(s.Current, gale) {
		g.order(s.Current, 1)
	}
	f.before(step{Op: "judge", To: s.Current}, step{Op: "refill", To: s.Current})
	g.run()
}

func (g *Game) campAct(c Command) {
	s := &g.s
	f := s.Field
	i := c.Seat
	var id int
	if len(c.Slots) > 0 {
		id = s.Seats[i].Hand[c.Slots[0]-1]
		g.remove(i, id)
	}
	if s.Phase == Contest {
		f.Locked[i] = id
		w := f.Waiting
		if f.Locked[w.From] == 0 || f.Locked[w.To] == 0 {
			return
		}
		w.Op = "reveal"
		f.before(w)
		// An empty-handed challenger pays the torch toll before the reveal.
		for _, seat := range []int{w.To, w.From} {
			if len(s.Seats[seat].Hand) == 0 && f.Camps[seat].Linked {
				f.before(step{Op: "damage", To: seat, N: 1})
			}
		}
		g.run()
		return
	}
	if s.Phase == Revise {
		if id != 0 {
			g.order(i, -1)
			s.Discard = append(s.Discard, f.Ruling)
			f.Ruling = id
			r := face(id)
			g.emit("改令", i, s.Current, fmt.Sprint(r.Name, r.Suit, r.Rank))
		}
		g.run()
		return
	}
	e := catalog[id]
	if id != 0 {
		g.emit("使用", i, c.Target, g.name(id))
	}
	w := f.Waiting
	if s.Phase != Play && s.Phase != Respond && id != 0 {
		s.Discard = append(s.Discard, id)
	}
	switch s.Phase {
	case Play:
		if id == 0 {
			if len(s.Seats[i].Hand) > s.Seats[i].HP {
				g.wait(Drop, i, 15000)
			} else {
				g.endTurn()
			}
			return
		}
		s.Pending = id
		g.playBeacon(i, c.Target, e)
		g.resupply(i)
	case Claim:
		if id != 0 {
			g.draw(i, 1)
		} else {
			k := c.Choice - 1
			take := f.Pool[k]
			f.Pool = slices.Delete(f.Pool, k, k+1)
			s.Seats[i].Hand = append(s.Seats[i].Hand, take)
			g.emit("取粮", i, 0, g.name(take))
		}
	case Respond:
		if id == 0 {
			g.order(s.Current, 1)
		} else {
			// The aid was supplied even if the target disappears before resolution.
			f.Aid = id
			g.strike(i, w.To, e)
			if f.Camps[w.To].Linked && len(s.Seats[i].Hand) == 0 {
				f.before(step{Op: "damage", From: i, To: w.To, N: 1})
			}
		}
	case Support, Defend:
		if s.Phase == Defend && id != 0 {
			g.resupply(i)
		}
		held := e == guard
		if c.Choice == 1 {
			held = red(g.judge(i))
			if g.Finished() {
				return
			}
		}
		if held {
			g.block(i, w)
		} else if s.Phase == Support {
			g.wait(Defend, w.To, 10000)
			return
		} else {
			if w.Pierced {
				f.Ignore[w.To]--
			}
			w.Op = "damage"
			if e == bridge {
				w.To = w.From
				w.Pierced = false
				w.Direct = false
				g.emit("转移", i, w.To, w.Element)
			}
			f.before(w)
		}
	case Rescue:
		if id != 0 {
			g.heal(w.To)
			if s.Seats[w.To].HP > 0 {
				s.Victim = 0
				g.run()
				return
			}
		} else {
			s.Asked++
			i = g.next(i, 1)
		}
		if s.Asked < g.alive() {
			g.wait(Rescue, i, 12000)
			return
		}
		if !g.eliminate(w.From) {
			return
		}
	}
	g.run()
}

func (g *Game) alive() int {
	n := 0
	for _, p := range g.s.Seats[1:] {
		if !p.Dead {
			n++
		}
	}
	return n
}
func (g *Game) reveal(i, j int) {
	s := &g.s
	f := s.Field
	a, b := f.Locked[i], f.Locked[j]
	f.Locked[i], f.Locked[j] = 0, 0
	s.Discard = append(s.Discard, a, b)
	x, y := face(a), face(b)
	g.emit("揭印", i, j, fmt.Sprintf("%s%s%d / %s%s%d", x.Name, x.Suit, x.Rank, y.Name, y.Suit, y.Rank))
	if x.Rank == y.Rank {
		return
	}
	if x.Rank < y.Rank {
		i, j = j, i
	}
	g.order(i, 1)
	f.before(step{Op: "damage", From: i, To: j, N: 1})
}

func (g *Game) playBeacon(i, j int, e effect) {
	s := &g.s
	f := s.Field
	a, b := &f.Camps[i], &f.Camps[j]
	group := specs[e].Group
	if group == plan && f.has(i, courier) {
		f.before(step{Op: "bonus", To: i})
	}
	switch group {
	case weapon, armor, scout, rear:
		k := map[string]int{weapon: 0, armor: 1, scout: 2, rear: 3}[group]
		g.unequip(i, k, 0)
		a.Gear[k] = s.Pending
		s.Pending = 0
		if e == wind {
			g.order(i, 2)
		}
		return
	case delay:
		if j == 0 {
			b = a
		}
		b.Delayed = append(b.Delayed, s.Pending)
		s.Pending = 0
		return
	}
	switch e {
	case assault, ember, storm:
		if g.hero(i) == "张辽" && !s.Legends.Used[i] {
			s.Legends.Used[i] = true
			g.announce(i, j)
			g.order(j, -1)
		}
		s.Attacked = true
		g.strike(i, j, e)
	case medic:
		g.heal(i)
		if f.has(i, staff) {
			g.order(i, 2)
		}
	case prepare:
		g.draw(i, 2)
	case muster:
		g.order(i, 2)
		g.draw(i, 1)
	case raid:
		id := s.Seats[j].Hand[0]
		g.remove(j, id)
		s.Seats[i].Hand = append(s.Seats[i].Hand, id)
		g.order(j, 1)
	case douse:
		a.Linked = false
		g.heal(i)
	case beacons:
		a.Linked = !a.Linked
		b.Linked = !b.Linked
	case duel:
		f.before(step{Op: "contest", From: i, To: j})
	case raidCamp:
		g.unequip(j, 0, 0)
		g.order(i, 1)
	case rally:
		if !g.draw(i, 1) {
			return
		}
		n := g.alive()
		if !g.ensure(n) {
			return
		}
		f.Pool = slices.Clone(s.Deck[:n])
		s.Deck = s.Deck[n:]
		f.before(step{Op: "leftovers"})
		for k := 4; k >= 0; k-- {
			f.before(step{Op: "claim", To: (i+k-1)%5 + 1})
		}
		for _, id := range f.Pool {
			g.emit("亮粮", i, 0, g.name(id))
		}
	case relay:
		f.before(step{Op: "ask", From: g.next(i, 1), To: j})
	case supply:
		g.order(i, 1)
		g.draw(j, 2)
	case volley:
		if k := g.next(j, 1); k != i {
			g.strike(i, k, volley)
		}
		g.strike(i, j, volley)
	default:
		panic("invalid proactive card")
	}
}

func (g *Game) strike(i, j int, e effect) {
	s := &g.s
	f := s.Field
	hit := step{Op: "strike", From: i, To: j, N: 1, Direct: true, Pierced: f.has(i, breaker)}
	repeat := f.has(i, bow) && f.Camps[i].Orders == 3
	if repeat {
		g.order(i, -3)
	}
	if e == volley || e == ember || e == assault && f.has(i, torch) {
		hit.Element = "火"
	}
	if e == storm {
		hit.Element = "雷"
	}
	if e == ember && f.Camps[i].Orders >= 2 {
		hit.N++
		g.order(i, -2)
	}
	if f.has(i, blade) && len(s.Seats[j].Hand) > len(s.Seats[i].Hand) {
		hit.N++
	}
	f.before(hit)
	if repeat {
		f.before(hit)
	}
	if hit.Pierced {
		f.Ignore[j]++
	}
}

func (g *Game) run() {
	s := &g.s
	f := s.Field
	f.Waiting = step{}
	s.Victim = 0
	s.Asked = 0
	for !g.Finished() && len(f.Queue) > 0 {
		w := f.Queue[0]
		f.Queue = f.Queue[1:]
		i, j := w.From, w.To
		if w.Op != "reveal" && j != 0 && s.Seats[j].Dead {
			if w.Op == "strike" && w.Pierced {
				f.Ignore[j]--
			}
			continue
		}
		switch w.Op {
		case "reveal":
			g.reveal(i, j)
		case "resupply":
			if len(s.Seats[j].Hand) == 0 && !s.Legends.Used[j] {
				s.Legends.Used[j] = true
				g.announce(j, 0)
				g.order(j, 1)
				g.draw(j, 1)
			}
		case "refill":
			g.draw(j, 2+f.DrawBonus)
		case "bonus":
			g.draw(j, 1)
		case "judge":
			b := &f.Camps[j]
			n := len(b.Delayed)
			if n == 0 {
				continue
			}
			card := b.Delayed[n-1]
			g.emit("执行营令", j, 0, g.name(card))
			if !g.ensure(1) {
				return
			}
			f.Ruling = s.Deck[0]
			s.Deck = s.Deck[1:]
			initial := face(f.Ruling)
			g.emit("初判", j, 0, fmt.Sprint(initial.Name, initial.Suit, initial.Rank))
			f.before(step{Op: "settle", To: j}, w)
			for k := 4; k >= 0; k-- {
				seat := (j+k-1)%5 + 1
				if f.Camps[seat].Orders > 0 && len(s.Seats[seat].Hand) > 0 {
					f.before(step{Op: "revise", To: seat})
				}
			}
		case "revise":
			f.Waiting = w
			g.wait(Revise, j, 10000)
			return
		case "settle":
			b := &f.Camps[j]
			n := len(b.Delayed)
			card := b.Delayed[n-1]
			r := face(f.Ruling)
			g.emit("判定", j, 0, fmt.Sprint(r.Name, r.Suit, r.Rank))
			if g.hero(j) == "诸葛亮" && catalog[f.Ruling] == medic {
				g.announce(j, 0)
				s.Seats[j].Hand = append(s.Seats[j].Hand, f.Ruling)
			} else {
				s.Discard = append(s.Discard, f.Ruling)
			}
			f.Ruling = 0
			b.Delayed = b.Delayed[:n-1]
			s.Discard = append(s.Discard, card)
			switch catalog[card] {
			case mist:
				if red(r) {
					g.order(j, 1)
				} else {
					f.DrawBonus--
				}
			case forge:
				if red(r) {
					f.DrawBonus += 2
				} else {
					g.order(j, 1)
				}
			case trap:
				if r.Rank%2 == 1 {
					f.before(step{Op: "damage", To: j, N: 1, Element: "火"})
				} else {
					b.Linked = false
				}
			}
		case "contest":
			f.Waiting = w
			g.wait(Contest, 0, 12000)
			return
		case "claim":
			f.Waiting = w
			g.wait(Claim, j, 10000)
			return
		case "leftovers":
			s.Discard = append(s.Discard, f.Pool...)
			f.Pool = nil
		case "ask":
			f.Waiting = w
			s.Victim = j
			g.wait(Respond, i, 10000)
			return
		case "strike":
			f.Waiting = w
			s.Victim = j
			if f.has(j, mistHorse) {
				g.order(j, 1)
			}
			g.emit("迎击", i, j, fmt.Sprint(w.Element, w.N))
			if f.has(j, flag) && g.next(j, 1) != i {
				g.wait(Support, g.next(j, 1), 10000)
			} else {
				g.wait(Defend, j, 10000)
			}
			return
		case "damage":
			if g.damage(w) {
				return
			}
		case "spread":
			if f.Camps[j].Linked {
				w.Op = "damage"
				w.Pierced = f.Ignore[j] > 0
				f.before(w)
			}
		default:
			panic("invalid continuation")
		}
	}
	if g.Finished() {
		return
	}
	if f.Aid != 0 {
		s.Discard = append(s.Discard, f.Aid)
		f.Aid = 0
	}
	if s.Pending != 0 {
		s.Discard = append(s.Discard, s.Pending)
		s.Pending = 0
	}
	if s.Seats[s.Current].Dead {
		g.endTurn()
		return
	}
	g.resumePlay()
}

func (g *Game) damage(w step) bool {
	s := &g.s
	f := s.Field
	i, j := w.From, w.To
	b := &f.Camps[j]
	if !w.Pierced {
		if w.Element == "火" && f.has(j, reed) {
			w.N++
		}
		if w.Element == "雷" && f.has(j, mantle) && b.Orders > 0 {
			w.N--
			g.order(j, -1)
		}
	}
	if g.hero(j) == "徐晃" && w.N >= 2 && !s.Legends.Used[j] {
		w.N--
		s.Legends.Used[j] = true
		g.announce(j, 0)
	}
	if w.N == 0 {
		g.emit("免伤", j, 0, w.Element)
		return false
	}
	s.Seats[j].HP -= w.N
	g.emit("受伤", i, j, fmt.Sprint(w.Element, w.N))
	if w.Element != "" && b.Linked {
		b.Linked = false
		if !w.Spread {
			for k := 4; k >= 0; k-- {
				seat := (s.Current-1+k)%5 + 1
				if seat != j {
					f.before(step{Op: "spread", From: i, To: seat, N: w.N, Element: w.Element, Spread: true})
				}
			}
		}
	}
	if !w.Pierced && w.Element == "" && f.has(j, reed) {
		g.order(j, 2)
	}
	if w.Direct {
		e := catalog[s.Pending]
		if f.Aid != 0 {
			e = catalog[f.Aid]
		}
		if e == assault {
			g.order(i, 1)
		}
		if e == storm {
			g.order(j, -1)
		}
		if f.has(i, hook) {
			g.unequip(j, 3, 0)
		}
		if f.has(i, edge) {
			f.before(step{Op: "bonus", To: i})
		}
		// A fully supplied camp can requisition the weapon independently of armor.
		requisition := b.Orders == 3 && f.Camps[i].Gear[0] != 0
		if (requisition || !w.Pierced && f.has(j, mirror)) && !s.Seats[i].Dead {
			if requisition {
				g.order(j, -3)
			}
			g.unequip(i, 0, j)
		}
	}
	if s.Seats[j].HP <= 0 && g.hero(j) == "徐晃" && b.Orders >= 2 {
		g.order(j, -2)
		g.announce(j, 0)
		g.heal(j)
	}
	if s.Seats[j].HP <= 0 {
		if s.Legends != nil {
			s.Legends.Saved = false
		}
		f.Waiting = w
		s.Victim = j
		s.Asked = 0
		first := s.Current
		if s.Seats[first].Dead {
			first = g.next(first, 1)
		}
		g.wait(Rescue, first, 12000)
		return true
	}
	return false
}

func (g *Game) resupply(i int) {
	if g.hero(i) == "陆逊" && len(g.s.Seats[i].Hand) == 0 && !g.s.Legends.Used[i] {
		g.s.Field.Queue = append(g.s.Field.Queue, step{Op: "resupply", To: i})
	}
}
