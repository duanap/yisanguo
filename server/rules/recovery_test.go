package rules

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"reflect"
	"testing"
)

// Exercise legal choices other than the demonstration driver's fixed policy.
// No fixture state or future deck is used to choose actions.
func TestMixedDecisions(t *testing.T) {
	for seed := uint64(0); seed < 80; seed++ {
		rng := rand.New(rand.NewPCG(seed, 41))
		g := New(seed)
		for g.View(0).Phase != Over {
			if g.Steps() > 2000 {
				t.Fatal("stalled", seed)
			}
			var c Command
			for _, n := range rng.Perm(5) {
				i := n + 1
				v := g.View(i)
				w := v.Prompt
				if w == nil {
					continue
				}
				if rng.IntN(4) == 0 {
					c = g.Timeout()
					break
				}
				c = Command{ID: fmt.Sprint(g.Steps()), Seat: i, Window: w.Window, At: g.Now() + rng.Int64N(w.Remaining)}
				switch v.Phase {
				case Pick:
					c.Choice = 1 + rng.IntN(2)
				case Drop:
					order := rng.Perm(len(w.Allowed))
					for _, k := range order[:w.Required] {
						c.Slots = append(c.Slots, w.Allowed[k])
					}
				default:
					if len(w.Allowed) > 0 && rng.IntN(3) != 0 {
						slot := w.Allowed[rng.IntN(len(w.Allowed))]
						c.Slots = []int{slot}
						if v.Hand[slot-1] == "进袭" {
							c.Target = w.Targets[rng.IntN(len(w.Targets))]
						}
					}
				}
				break
			}
			apply(t, g, c)
			if g.Steps()%41 == 0 {
				b := saved(t, g)
				restored, err := Restore(b)
				if err != nil {
					t.Fatal(seed, err)
				}
				for i := 0; i <= 5; i++ {
					if !reflect.DeepEqual(g.View(i), restored.View(i)) {
						t.Fatal("restored view differs")
					}
				}
				apply(t, restored, c)
				if !bytes.Equal(b, saved(t, restored)) {
					t.Fatal("duplicate altered state")
				}
				g = restored
			}
		}
	}
}
func TestMalformedDecisions(t *testing.T) {
	g := New(7)
	for _, i := range []int{-1, 0, 6, 9} {
		reject(t, g, Command{ID: "x", Seat: i, Choice: 1, Window: 1})
	}
	reject(t, g, Command{ID: "x", Seat: 1, Choice: 3, Window: 1})
	apply(t, g, g.Timeout())
	for _, j := range []int{-1, 0, 7, 100} {
		reject(t, g, cmd(g, j))
	}
	wrong := cmd(g)
	wrong.Seat = g.next(g.s.Current, 1)
	reject(t, g, wrong)
	wrong = cmd(g)
	wrong.ID = ""
	reject(t, g, wrong)
	wrong = cmd(g)
	wrong.At--
	reject(t, g, wrong)
	wrong = cmd(g)
	wrong.Choice = 1
	reject(t, g, wrong)
	reject(t, g, g.Tick(g.Now()))
	reject(t, g, g.Tick(g.s.Deadline+1))
	reject(t, g, cmd(g, 1, 2))
}
func TestRescueClockAndCursor(t *testing.T) {
	g := fixture([]int{1}, []int{29})
	g.s.Seats[2].HP = 1
	strike(t, g)
	apply(t, g, g.Timeout())
	first := g.Timeout()
	apply(t, g, first)
	if g.s.Actor != 2 || g.View(2).Prompt.Remaining != 12000 {
		t.Fatal("wrong rescue window")
	}
	stale := first
	stale.ID = "late"
	reject(t, g, stale)
	apply(t, g, g.Timeout())
	if len(g.s.Seats[2].Hand) != 1 || g.s.Actor != 3 {
		t.Fatal("timeout used rescue")
	}
}
func TestKindDistribution(t *testing.T) {
	counts := map[string]int{}
	for i := 1; i <= 40; i++ {
		counts[Kind(i)]++
	}
	if !reflect.DeepEqual(counts, map[string]int{"进袭": 18, "守势": 10, "军医": 8, "整备": 4}) || Kind(41) != "" || Kind(0) != "" {
		t.Fatal(counts)
	}
}
