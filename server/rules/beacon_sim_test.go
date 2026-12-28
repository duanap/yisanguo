package rules

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"os"
	"reflect"
	"testing"
)

func TestCampaign(t *testing.T)        { simulateCampaign(t, false) }
func TestLegendsCampaign(t *testing.T) { simulateCampaign(t, true) }
func simulateCampaign(t *testing.T, heroes bool) {
	fired := map[string]int{}
	runs := 100
	if os.Getenv("Y160_LONG") == "1" {
		runs = 1000
	}
	phases := map[string]bool{}
	results := map[string]int{}
	cards := map[string]int{}
	for seed := 1; seed <= runs; seed++ {
		g := build(uint64(seed), nil, true)
		if heroes {
			g = legends(uint64(seed), nil)
		}
		r := rand.New(rand.NewPCG(uint64(seed), 77))
		for !g.Finished() {
			if g.Steps() > 2500 {
				t.Fatal("stalled", seed)
			}
			phase := g.s.Phase
			if !phases[phase] || g.Steps() > 0 && seed <= 10 && g.Steps()%37 == 0 {
				phases[phase] = true
				data := saved(t, g)
				restored, err := Restore(data)
				if err != nil || !bytes.Equal(data, saved(t, restored)) {
					t.Fatal("restore", seed, phase, err)
				}
				for i := 0; i <= 5; i++ {
					if !reflect.DeepEqual(g.View(i), restored.View(i)) {
						t.Fatal("view drift")
					}
				}
				g = restored
			}
			if r.IntN(12) == 0 || phase == Pick {
				apply(t, g, g.Timeout())
				continue
			}
			seat := g.s.Actor
			if phase == Contest {
				w := g.s.Field.Waiting
				seat = w.To
				if g.s.Field.Locked[seat] != 0 {
					seat = w.From
				}
			}
			v := g.View(seat)
			w := v.Prompt
			if w == nil {
				t.Fatal(seed, phase, "missing prompt")
			}
			c := Command{Seat: seat, ID: fmt.Sprint(g.Steps()), Window: w.Window, At: g.Now() + r.Int64N(min(400, w.Remaining))}
			switch {
			case len(w.Skills) > 0 && r.IntN(2) == 0:
				c.Skill = 1 + r.IntN(len(w.Skills))
			case phase == Drop:
				c.Slots = w.Allowed[:w.Required]
			case len(w.Buttons) > 0 && (len(w.Allowed) == 0 || r.IntN(2) == 0):
				c.Choice = 1 + r.IntN(len(w.Buttons))
			case len(w.Allowed) > 0 && (phase == Claim || phase == Contest || phase == Play || r.IntN(2) == 0):
				idx := w.Allowed[r.IntN(len(w.Allowed))]
				c.Slots = []int{idx}
				cards[v.Hand[idx-1]]++
				if targets := w.Options[idx]; len(targets) > 0 {
					c.Target = targets[r.IntN(len(targets))]
				}
			}
			apply(t, g, c)
		}
		results[g.s.Result]++
		for _, event := range g.Events() {
			if event.What == "技能" {
				fired[event.Detail]++
			}
		}
		if seed <= 5 {
			b := saved(t, g)
			for i := 0; i <= 5; i++ {
				frames, err := Replay(b, i)
				if err != nil || !reflect.DeepEqual(frames[len(frames)-1].View, g.View(i)) {
					t.Fatal("replay", err)
				}
				for _, x := range frames {
					if i == 0 && (x.View.Prompt != nil || len(x.View.Faces) != 0) {
						t.Fatal("public leakage")
					}
				}
			}
		}
	}
	if len(cards) != 43 || len(phases) != 10 {
		t.Fatal(cards, phases)
	}
	if heroes && len(fired) != 10 {
		t.Fatal(fired)
	}
	t.Log(runs, results, phases, len(cards), fired)
}

func TestEquipmentAndElementEffects(t *testing.T) {
	for _, e := range []effect{torch, hook, drum, blade, hammer, staff, edge, mirror, mantle, gale, courier, snow, lance, bay, hill} {
		t.Run(specs[e].Name, func(t *testing.T) {
			g := campGame()
			switch e {
			case lance, bay, hill:
				give(g, 1, assault)
				if e == hill {
					equip(g, 2, hill)
					expect(t, !g.eligible(1, 2, assault), g)
					equip(g, 1, bay)
					expect(t, g.eligible(1, 2, assault), g)
				} else {
					expect(t, !g.eligible(1, 3, assault), g)
					equip(g, 1, e)
					expect(t, g.eligible(1, 3, assault), g)
				}
			case snow:
				equip(g, 1, snow)
				give(g, 1, hill)
				g.s.Seats[1].HP = 2
				use(t, g, 0)
				expect(t, g.s.Seats[1].HP == 3, g)
			case gale:
				equip(g, 1, gale)
				g.startTurn()
				expect(t, g.s.Field.Camps[1].Orders == 1, g)
			case courier:
				equip(g, 1, courier)
				give(g, 1, muster)
				use(t, g, 0)
				expect(t, len(g.s.Seats[1].Hand) == 2, g)
			case staff:
				equip(g, 1, staff)
				g.s.Seats[1].HP--
				give(g, 1, medic)
				use(t, g, 0)
				expect(t, g.s.Field.Camps[1].Orders == 2, g)
			case mantle:
				equip(g, 2, mantle)
				g.order(2, 1)
				g.s.Field.Camps[2].Linked = true
				give(g, 1, storm)
				use(t, g, 2)
				pass(t, g)
				expect(t, g.s.Seats[2].HP == 4 && g.s.Field.Camps[2].Linked && g.s.Field.Camps[2].Orders == 0, g)
			case mirror:
				equip(g, 1, torch)
				equip(g, 2, mirror)
				give(g, 1, assault)
				use(t, g, 2)
				pass(t, g)
				expect(t, catalog[g.s.Seats[2].Hand[0]] == torch && !g.s.Field.has(1, torch), g)
			default:
				equip(g, 1, e)
				give(g, 1, assault)
				give(g, 2, guard)
				if e == torch {
					equip(g, 2, reed)
				}
				if e == hook {
					equip(g, 2, hill)
					equip(g, 1, bay)
				}
				g.order(2, 2)
				use(t, g, 2)
				if e == drum || e == hammer {
					use(t, g, 0)
				} else {
					pass(t, g)
				}
				switch e {
				case torch, blade:
					expect(t, g.s.Seats[2].HP == 2, g)
				case hook:
					expect(t, !g.s.Field.has(2, hill), g)
				case edge:
					expect(t, len(g.s.Seats[1].Hand) == 1, g)
				case drum:
					expect(t, g.s.Field.Camps[1].Orders == 2, g)
				case hammer:
					expect(t, g.s.Field.Camps[2].Orders == 0, g)
				}
			}
			if err := g.Check(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
