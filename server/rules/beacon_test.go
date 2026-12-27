package rules

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The historical document is checked only by tests; its contents are never
// compiled into the playable catalogue.
func TestReferenceLedger(t *testing.T) {
	b, err := os.ReadFile("../../三国杀-标准与军争牌表.md")
	if err != nil {
		t.Fatal(err)
	}
	lines := regexp.MustCompile("(?m)^\\|[0-9]+\\|.*").FindAllString(strings.ReplaceAll(string(b), "\r", ""), -1)
	names := map[string]int{}
	groups := map[string]int{}
	for i, row := range lines {
		fields := strings.Split(row, "|")
		if len(fields) != 8 || fields[1] != strconv.Itoa(i+1) {
			t.Fatal(row)
		}
		names[fields[5]]++
		groups[fields[2]]++
	}
	if len(names) != 43 || len(lines) != 160 || groups["标准"] != 104 || groups["军争"] != 52 || groups["EX"] != 4 {
		t.Fatal(len(lines), groups, names)
	}
	if fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(lines, "\n")))) != "229149e2b81716a1b063ad61f268f4fe01e061786050638c08718a3eff19a532" {
		t.Fatal("reference ledger changed; review the revision")
	}
}
func TestBeaconLedger(t *testing.T) {
	ns, groups, suits := map[string]int{}, map[string]int{}, map[string]int{}
	var ranks [14]int
	for id := 1; id <= 160; id++ {
		c := face(id)
		ns[c.Name]++
		suits[c.Suit]++
		groups[c.Group]++
		ranks[c.Rank]++
		if c.Name == "" || c.Hint == "" {
			t.Fatal(id)
		}
	}
	if len(ns) != 43 || len(suits) != 4 || !reflect.DeepEqual(groups, map[string]int{basic: 85, plan: 43, delay: 7, weapon: 12, armor: 6, scout: 3, rear: 4}) {
		t.Fatal(groups, len(ns))
	}
	for _, n := range suits {
		if n != 40 {
			t.Fatal(suits)
		}
	}
	for i, n := range ranks {
		if i == 0 {
			continue
		}
		want := 12
		if i == 2 || i == 12 {
			want = 14
		}
		if n != want {
			t.Fatal(ranks)
		}
	}
}
func campGame() *Game {
	g := build(1, nil, true)
	s := &g.s
	s.Turn = 1
	s.Current = 1
	s.Budget = 45000
	for i, r := range []string{Lord, Rebel, Loyal, Rebel, Spy} {
		s.Seats[i+1] = player{Role: r, HP: 4, Max: 4}
	}
	s.Seats[1].Max = 5
	s.Seats[1].HP = 5
	g.resumePlay()
	return g
}
func extract(g *Game, e effect) int {
	s := &g.s
	for i, id := range s.Deck {
		if catalog[id] == e {
			s.Deck = slices.Delete(s.Deck, i, i+1)
			return id
		}
	}
	panic("fixture lacks " + specs[e].Name)
}
func give(g *Game, i int, es ...effect) {
	for _, e := range es {
		g.s.Seats[i].Hand = append(g.s.Seats[i].Hand, extract(g, e))
	}
}
func equip(g *Game, i int, e effect) {
	k := map[string]int{weapon: 0, armor: 1, scout: 2, rear: 3}[specs[e].Group]
	g.s.Field.Camps[i].Gear[k] = extract(g, e)
}
func use(t *testing.T, g *Game, target int) {
	t.Helper()
	c := cmd(g, 1)
	c.Target = target
	apply(t, g, c)
}
func pass(t *testing.T, g *Game) { t.Helper(); apply(t, g, cmd(g)) }
func expect(t *testing.T, ok bool, g *Game) {
	t.Helper()
	if !ok {
		t.Fatalf("phase %s; events %+v", g.s.Phase, g.Events())
	}
}
func TestAllBeaconCards(t *testing.T) {
	for e := assault; e <= gale; e++ {
		t.Run(specs[e].Name, func(t *testing.T) {
			g := campGame()
			switch e {
			case guard, bridge:
				give(g, 1, assault)
				give(g, 2, e)
				use(t, g, 2)
			case fortify:
				give(g, 1, rally, e)
				use(t, g, 0)
			default:
				give(g, 1, e)
			}
			target := 0
			if targeted(e) {
				target = 2
			}
			switch e {
			case medic, douse:
				g.s.Seats[1].HP--
			case raid:
				give(g, 2, guard)
			case duel:
				give(g, 1, guard)
				give(g, 2, prepare)
			case raidCamp:
				equip(g, 2, lance)
			case relay:
				target = 3
			}
			invalid := cmd(g, 1)
			invalid.Target = g.s.Actor
			reject(t, g, invalid)
			invalid.Target = target
			invalid.Slots = []int{1, 1}
			reject(t, g, invalid)
			old := cmd(g, 1)
			old.Target = target
			use(t, g, target)
			before := saved(t, g)
			apply(t, g, old)
			if !bytes.Equal(before, saved(t, g)) {
				t.Fatal("duplicate changed state")
			}
			old.ID = "stale"
			reject(t, g, old)
			s := &g.s
			f := s.Field
			switch e {
			case assault, storm, ember:
				pass(t, g)
				expect(t, s.Seats[2].HP == 3 && s.Attacked, g)
			case guard:
				expect(t, s.Seats[2].HP == 4 && s.Phase == Play, g)
			case bridge:
				expect(t, s.Seats[1].HP == 4 && s.Seats[2].HP == 4, g)
			case fortify:
				expect(t, len(f.Pool) == 5 && len(s.Seats[1].Hand) == 2, g)
			case medic, douse:
				expect(t, s.Seats[1].HP == 5, g)
			case prepare:
				expect(t, len(s.Seats[1].Hand) == 2, g)
			case muster:
				expect(t, f.Camps[1].Orders == 2 && len(s.Seats[1].Hand) == 1, g)
			case raid:
				expect(t, len(s.Seats[2].Hand) == 0 && f.Camps[2].Orders == 1, g)
			case beacons:
				expect(t, f.Camps[1].Linked && f.Camps[2].Linked, g)
			case duel:
				apply(t, g, g.Timeout())
				expect(t, s.Phase == Play && len(s.Discard) == 3, g)
			case raidCamp:
				expect(t, !f.has(2, lance) && f.Camps[1].Orders == 1, g)
			case rally:
				for range 5 {
					apply(t, g, g.Timeout())
				}
				expect(t, s.Phase == Play && len(s.Seats[1].Hand) == 2, g)
			case relay:
				apply(t, g, g.Timeout())
				expect(t, s.Field.Camps[1].Orders == 1, g)
			case supply:
				expect(t, len(s.Seats[2].Hand) == 2 && f.Camps[1].Orders == 1, g)
			case volley:
				pass(t, g)
				pass(t, g)
				expect(t, s.Seats[2].HP == 3 && s.Seats[3].HP == 3, g)
			case mist, forge, trap:
				j := max(1, target)
				expect(t, len(f.Camps[j].Delayed) == 1, g)
				if e == mist {
					give(g, 1, mist)
					bad := cmd(g, 1)
					bad.Target = 2
					reject(t, g, bad)
				}
				s.Current = j
				g.startTurn()
				expect(t, len(f.Camps[j].Delayed) == 0 && len(s.Discard) == 2, g)
			default:
				expect(t, f.has(1, e), g)
				if e == wind {
					expect(t, f.Camps[1].Orders == 2, g)
				}
				g.clearGear(1)
				expect(t, !f.has(1, e) && len(s.Discard) == 1, g)
			}
			if err := g.Check(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
func TestHiddenContestAndDeathJ03(t *testing.T) {
	for _, first := range []int{1, 2} {
		g := campGame()
		give(g, 1, duel, guard)
		give(g, 2, storm)
		g.s.Field.Camps[2].Linked = true
		g.s.Seats[2].HP = 1
		use(t, g, 2)
		observer := g.View(3)
		c := cmd(g, 1)
		c.Seat = first
		apply(t, g, c)
		expect(t, reflect.DeepEqual(observer, g.View(3)), g)
		apply(t, g, g.Timeout())
		expect(t, g.s.Phase == Rescue, g)
		for range 5 {
			pass(t, g)
		}
		dead, reveal := -1, -1
		for i, x := range g.events {
			if x.What == "阵亡" {
				dead = i
			}
			if x.What == "揭印" {
				reveal = i
			}
		}
		expect(t, dead > 0 && reveal > dead && g.s.Phase == Play, g)
	}
}
func TestRelayTargetLostJ07(t *testing.T) {
	g := campGame()
	give(g, 1, relay)
	give(g, 2, ember)
	equip(g, 2, drum)
	g.s.Seats[3].HP = 1
	g.s.Field.Camps[3].Linked = true
	use(t, g, 3)
	use(t, g, 0)
	for range 5 {
		pass(t, g)
	}
	expect(t, g.s.Seats[3].Dead && g.s.Field.has(2, drum) && g.s.Phase == Play && len(g.s.Discard) == 2, g)
}
func TestRepeatJ08(t *testing.T) {
	g := campGame()
	give(g, 1, assault)
	equip(g, 1, bow)
	equip(g, 2, mistHorse)
	give(g, 2, guard)
	g.order(1, 3)
	use(t, g, 2)
	skip := cmd(g)
	apply(t, g, skip)
	skip.ID = "old"
	reject(t, g, skip)
	use(t, g, 0)
	expect(t, g.s.Seats[2].HP == 3 && g.s.Field.Camps[2].Orders == 2, g)
}
func TestHarvestJ09(t *testing.T) {
	g := campGame()
	give(g, 1, rally, fortify)
	first := g.s.Deck[0]
	use(t, g, 0)
	expect(t, g.s.Seats[1].Hand[1] == first && len(g.View(4).Pool) == 5, g)
	use(t, g, 0)
	for range 4 {
		apply(t, g, g.Timeout())
	}
	expect(t, len(g.s.Discard) == 3 && len(g.s.Field.Pool) == 0, g)
}
func TestReturnJ14(t *testing.T) {
	g := campGame()
	give(g, 1, ember)
	give(g, 2, bridge)
	equip(g, 1, breaker)
	for _, i := range []int{1, 2} {
		equip(g, i, reed)
		g.s.Field.Camps[i].Linked = true
	}
	use(t, g, 2)
	use(t, g, 0)
	expect(t, g.s.Seats[1].HP == 3 && g.s.Seats[2].HP == 1 && g.s.Phase == Play, g)
}
func TestCaptureJ16(t *testing.T) {
	g := campGame()
	give(g, 1, volley)
	equip(g, 1, breaker)
	equip(g, 3, reed)
	for _, i := range []int{2, 3} {
		g.s.Field.Camps[i].Linked = true
	}
	g.order(2, 3)
	use(t, g, 2)
	pass(t, g)
	expect(t, !g.s.Field.has(1, breaker) && g.s.Seats[3].HP == 3 && g.s.Actor == 3, g)
	pass(t, g)
	expect(t, g.s.Seats[3].HP == 2 && g.s.Field.Ignore[3] == 0, g)
}
func TestSupportJ19(t *testing.T) {
	g := campGame()
	give(g, 1, volley)
	equip(g, 1, breaker)
	equip(g, 2, flag)
	equip(g, 3, mail)
	use(t, g, 2)
	expect(t, g.s.Actor == 3 && g.canJudge(3), g)
	pass(t, g)
	pass(t, g)
	expect(t, g.s.Actor == 3 && !g.canJudge(3), g)
	c := cmd(g)
	c.Choice = 1
	reject(t, g, c)
}
