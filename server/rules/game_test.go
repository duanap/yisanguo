package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"testing"
)

func apply(t *testing.T, g *Game, c Command) {
	t.Helper()
	if _, err := g.Apply(c); err != nil {
		t.Fatalf("%+v: %v", c, err)
	}
	if err := g.Check(); err != nil {
		t.Fatal(err)
	}
}
func saved(t *testing.T, g *Game) []byte {
	t.Helper()
	b, err := g.Save()
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func cmd(g *Game, slots ...int) Command {
	return Command{ID: fmt.Sprint(g.Steps() + 1), Seat: g.s.Actor, Window: g.s.Window, At: g.Now(), Slots: slots}
}
func reject(t *testing.T, g *Game, c Command) {
	t.Helper()
	before := saved(t, g)
	if _, err := g.Apply(c); err == nil || !bytes.Equal(before, saved(t, g)) {
		t.Fatalf("bad rejection %+v", c)
	}
}

func TestDealAndPrivacy(t *testing.T) {
	g := New(1)
	public := g.View(0)
	initial := slices.Clone(g.s.Deck)
	seen := map[string]bool{}
	for i := 1; i <= 5; i++ {
		v := g.View(i)
		for _, x := range v.Prompt.Choices {
			if seen[x] {
				t.Fatal("overlap")
			}
			seen[x] = true
		}
		if v.Seats[i-1].Role == "" {
			t.Fatal("own role missing")
		}
		for j, p := range v.Seats {
			if j != i-1 && p.Role != "" && p.Role != Lord {
				t.Fatal("role leak")
			}
		}
	}
	c := Command{ID: "pick", Seat: 1, Window: 1, Choice: 2, At: 1}
	apply(t, g, c)
	if !reflect.DeepEqual(public, g.View(0)) {
		t.Fatal("private pick leaked")
	}
	apply(t, g, g.Timeout())
	for seat := 1; seat <= 5; seat++ {
		p := g.s.Seats[seat]
		offset := (seat - g.s.Current + 5) % 5
		if p.Avatar != p.Choices[map[bool]int{true: 1}[seat == 1]] {
			t.Fatal("avatar")
		}
		for k := 0; k < 4; k++ {
			if p.Hand[k] != initial[offset+5*k] {
				t.Fatal("deal order")
			}
		}
	}
	if len(g.s.Deck) != 18 || len(g.s.Seats[g.s.Current].Hand) != 6 {
		t.Fatal("opening")
	}
	v := g.View(g.s.Current)
	other := g.next(g.s.Current, 1)
	s := &g.s.Seats[other]
	s.Hand[0], g.s.Deck[0] = g.s.Deck[0], s.Hand[0]
	if !reflect.DeepEqual(v, g.View(g.s.Current)) {
		t.Fatal("other hand visible")
	}
}
func TestBudgetRecoveryAndRetries(t *testing.T) {
	g := New(1)
	apply(t, g, g.Timeout())
	i := g.s.Current
	slot := slices.IndexFunc(g.s.Seats[i].Hand, func(x int) bool { return Kind(x) == "进袭" }) + 1
	attack := cmd(g, slot)
	attack.Target = g.next(i, 1)
	attack.At += 7000
	invalid := attack
	invalid.Target = g.next(attack.Target, 1)
	reject(t, g, invalid)
	apply(t, g, attack)
	apply(t, g, g.Tick(g.Now()+3400))
	restored, e := Restore(saved(t, g))
	if e != nil {
		t.Fatal(e)
	}
	if restored.View(attack.Target).Prompt.Remaining != 6600 {
		t.Fatal("timer reset")
	}
	if restored.View(i).Prompt != nil {
		t.Fatal("wrong controller")
	}
	retry := cmd(g)
	retry.At = g.s.Deadline
	reject(t, g, retry)
	retry.At++
	reject(t, g, retry)
	for _, game := range []*Game{g, restored} {
		n := game.Steps()
		apply(t, game, attack)
		if game.Steps() != n {
			t.Fatal("retry mutated")
		}
		reject(t, game, invalid)
		pass := cmd(game)
		pass.At = game.s.Deadline - 1
		apply(t, game, pass)
		if game.View(i).Prompt.Remaining != 38000 {
			t.Fatal("response used turn time")
		}
		stale := pass
		stale.ID = "late"
		reject(t, game, stale)
		again := cmd(game, slot)
		again.Target = attack.Target
		reject(t, game, again)
	}
	if !bytes.Equal(saved(t, g), saved(t, restored)) {
		t.Fatal("recovery divergence")
	}
}

// Synthetic edge fixtures always allocate all forty cards exactly once.
func fixture(hand, other []int) *Game {
	g := New(0)
	s := &g.s
	s.Current = 1
	s.Turn = 1
	s.Budget = 45000
	s.Deck = nil
	for i, r := range []string{Lord, Rebel, Loyal, Rebel, Spy} {
		s.Seats[i+1] = player{Role: r, HP: 4, Max: 4}
	}
	s.Seats[1].HP = 5
	s.Seats[1].Max = 5
	s.Seats[1].Hand = slices.Clone(hand)
	s.Seats[2].Hand = slices.Clone(other)
	for id := 1; id <= 40; id++ {
		if !slices.Contains(hand, id) && !slices.Contains(other, id) {
			s.Deck = append(s.Deck, id)
		}
	}
	g.resumePlay()
	return g
}
func strike(t *testing.T, g *Game) {
	t.Helper()
	c := cmd(g, 1)
	c.Target = g.next(c.Seat, 1)
	apply(t, g, c)
}
func TestDefenseHealAndDiscard(t *testing.T) {
	g := fixture([]int{1, 2, 29, 37}, []int{19})
	reject(t, g, cmd(g, 3))
	strike(t, g)
	apply(t, g, cmd(g, 1))
	if g.s.Seats[2].HP != 4 || !slices.Equal(g.s.Discard, []int{19, 1}) {
		t.Fatal("defense order")
	}
	g.s.Seats[1].HP = 3
	apply(t, g, cmd(g, 2))
	if g.s.Seats[1].HP != 4 {
		t.Fatal("heal")
	}
	g = fixture([]int{9, 4, 20, 33, 1, 2, 3}, nil)
	apply(t, g, g.Timeout())
	reject(t, g, cmd(g, 1, 1))
	reject(t, g, cmd(g, 2))
	apply(t, g, g.Timeout())
	if !slices.Equal(g.s.Discard, []int{9, 4}) || g.s.Current != 2 {
		t.Fatal("discard order")
	}
}
func TestDrawBoundaries(t *testing.T) {
	for _, d := range []int{0, 1, 2} {
		g := fixture([]int{37}, nil)
		s := &g.s
		s.Seats[3].Hand = s.Deck[max(1, d):]
		if d == 1 {
			s.Discard = []int{s.Deck[1]}
			s.Seats[3].Hand = s.Deck[2:]
		}
		s.Deck = s.Deck[:max(1, d):max(1, d)]
		apply(t, g, cmd(g, 1))
		if d == 0 {
			if g.s.Result != Draw || len(g.s.Seats[1].Hand) != 0 || g.s.Pending != 37 {
				t.Fatal("partial draw or recycled card")
			}
		} else if !slices.Equal(g.s.Seats[1].Hand, []int{1, 2}) || g.s.Shuffle != uint64(3-d) {
			t.Fatal("refill")
		}
	}
}
func TestRescueAndRewards(t *testing.T) {
	g := fixture([]int{1}, []int{29})
	g.s.Seats[2].HP = 1
	strike(t, g)
	apply(t, g, g.Timeout())
	if g.s.Actor != 1 || g.s.Phase != Rescue {
		t.Fatal("rescue start")
	}
	apply(t, g, g.Timeout())
	apply(t, g, cmd(g, 1))
	if g.s.Seats[2].HP != 1 || g.s.Phase != Play {
		t.Fatal("self rescue")
	}
	for _, loyal := range []bool{true, false} {
		g = fixture([]int{1, 5}, []int{10})
		if loyal {
			g.s.Seats[2].Role, g.s.Seats[3].Role = Loyal, Rebel
		}
		g.s.Seats[2].HP = 1
		strike(t, g)
		apply(t, g, g.Timeout())
		for i := 1; i <= 5; i++ {
			if g.s.Actor != i {
				t.Fatal("seat order")
			}
			apply(t, g, g.Timeout())
		}
		want := 4
		if loyal {
			want = 0
		}
		if !g.s.Seats[2].Dead || len(g.s.Seats[1].Hand) != want || g.next(1, 1) != 3 {
			t.Fatal("reward")
		}
	}
}
func TestJ25AndRebelWin(t *testing.T) {
	for _, result := range []string{SpyWin, CourtWin, RebelWin} {
		g := fixture([]int{1}, nil)
		if result != RebelWin {
			for i := 2; i <= 4; i++ {
				g.s.Seats[i].Dead = true
				g.s.Seats[i].HP = 0
			}
		}
		if result != CourtWin {
			g.s.Current = 5
			g.s.Actor = 5
			g.s.Seats[5].Hand, g.s.Seats[1].Hand = g.s.Seats[1].Hand, nil
		}
		target := g.next(g.s.Current, 1)
		g.s.Seats[target].HP = 1
		strike(t, g)
		for i := 0; i < 6 && g.s.Phase != Over; i++ {
			apply(t, g, g.Timeout())
		}
		if g.s.Result != result {
			t.Fatal(g.s.Result, result)
		}
		reject(t, g, cmd(g))
		for _, v := range g.View(0).Seats {
			if v.Role == "" {
				t.Fatal("final reveal")
			}
		}
	}
}
func TestTimeoutLimitAndCorruption(t *testing.T) {
	g := New(8)
	for i := 0; i < 210 && g.s.Phase != Over; i++ {
		apply(t, g, g.Timeout())
	}
	if g.s.Turn != 100 || g.s.Result != Draw {
		t.Fatal("turn limit")
	}
	var a archive
	if err := json.Unmarshal(saved(t, g), &a); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*archive){
		func(x *archive) { x.State.Turn++ }, func(x *archive) { x.Version = "other" },
		func(x *archive) { x.Events[0].Seat = 99 }, func(x *archive) { x.Inputs[0].Window++ },
	} {
		var x archive
		b, _ := json.Marshal(a)
		json.Unmarshal(b, &x)
		change(&x)
		b, _ = json.Marshal(x)
		if _, e := Restore(b); e == nil {
			t.Fatal("bad archive accepted")
		}
	}
}
