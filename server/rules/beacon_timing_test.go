package rules

import (
	"reflect"
	"testing"
)

func TestDelayedOrderAndRevision(t *testing.T) {
	g := campGame()
	s := &g.s
	give(g, 1, mist, trap, assault)
	give(g, 2, guard, guard)
	g.order(1, 2)
	g.order(2, 2)
	use(t, g, 2)
	use(t, g, 2)
	pass(t, g)
	expect(t, s.Actor == 2 && s.Phase == Revise && catalog[s.Field.Camps[2].Delayed[1]] == trap, g)
	first := cmd(g, 1)
	apply(t, g, first)
	expect(t, s.Actor == 1 && s.Field.Camps[2].Orders == 1, g)
	original := s.Field.Ruling
	apply(t, g, g.Timeout())
	expect(t, s.Phase == Revise && s.Actor == 2 && catalog[s.Field.Camps[2].Delayed[0]] == mist, g)
	if s.Field.Ruling == original {
		t.Fatal("judgment reused without shuffle")
	}
	first.ID = "retry"
	reject(t, g, first)
	pass(t, g)
	chosen := face(s.Seats[1].Hand[0])
	use(t, g, 0)
	n := 2
	if !red(chosen) {
		n--
	}
	expect(t, s.Phase == Play && len(s.Seats[2].Hand) == 1+n && s.Field.Ruling == 0 && s.Field.Camps[1].Orders == 1, g)
}

func TestBattlefieldResourceLimits(t *testing.T) {
	g := campGame()
	give(g, 1, muster, muster, ember)
	use(t, g, 0)
	use(t, g, 0)
	expect(t, g.s.Field.Camps[1].Orders == 3, g)
	use(t, g, 2)
	pass(t, g)
	expect(t, g.s.Seats[2].HP == 2 && g.s.Field.Camps[1].Orders == 1, g)
	g = campGame()
	give(g, 1, assault)
	equip(g, 2, mail)
	use(t, g, 2)
	redCard := red(face(g.s.Deck[0]))
	c := cmd(g)
	c.Choice = 1
	apply(t, g, c)
	expect(t, (g.s.Seats[2].HP == 4) == redCard, g)
}

func TestNestedRecovery(t *testing.T) {
	// A linked victim dies on a propagated hit before their own attack window.
	g := campGame()
	give(g, 1, volley)
	equip(g, 1, breaker)
	g.s.Seats[3].HP = 1
	for _, i := range []int{2, 3, 4} {
		g.s.Field.Camps[i].Linked = true
	}
	use(t, g, 2)
	pass(t, g)
	expect(t, g.s.Phase == Rescue && g.s.Victim == 3 && g.s.Seats[4].HP == 4, g)
	for range 5 {
		pass(t, g)
	}
	expect(t, g.s.Seats[3].Dead && g.s.Seats[4].HP == 3 && g.s.Field.Ignore[3] == 0 && g.s.Phase == Play, g)
}

func TestPrivateContestNoLeak(t *testing.T) {
	g := campGame()
	give(g, 1, duel, guard, assault)
	give(g, 2, storm)
	use(t, g, 2)
	other := g.View(2)
	count := len(g.events)
	c := cmd(g, 2)
	c.Seat = 1
	apply(t, g, c)
	expect(t, reflect.DeepEqual(other, g.View(2)) && len(g.events) == count && g.View(1).Prompt == nil, g)
	c.ID = "new"
	reject(t, g, c)
	apply(t, g, g.Timeout())
	expect(t, g.s.Phase == Play && g.s.Field.Locked == [6]int{}, g)
}

func TestCampRebuildSecretKey(t *testing.T) {
	g := NewBeaconRoom()
	apply(t, g, g.Timeout())
	b := saved(t, g)
	after, e := Restore(b)
	if e != nil || !reflect.DeepEqual(g.s, after.s) || after.s.Field == nil {
		t.Fatal(e)
	}
	if g.View(0).Faces != nil || g.View(0).Prompt != nil {
		t.Fatal("hidden data visible")
	}
}
