package rules

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
)

func heroFixture(name string, seat int) *Game {
	g := campGame()
	l := &legendState{}
	g.s.Legends = l
	pool := Heroes()
	for i, h := range pool {
		if h.Name == name {
			pool[i], pool[seat-1] = pool[seat-1], pool[i]
			break
		}
	}
	for i := 1; i <= 5; i++ {
		h := pool[i-1]
		g.s.Seats[i].Avatar = h.Name
		g.s.Seats[i].Choices = [2]string{h.Name, pool[i+4].Name}
		l.IDs[i] = h.ID
	}
	return g
}
func invoke(t *testing.T, g *Game) {
	t.Helper()
	c := cmd(g)
	c.Skill = 1
	apply(t, g, c)
	n := g.Steps()
	apply(t, g, c)
	if g.Steps() != n {
		t.Fatal("duplicate skill")
	}
}
func TestDraftAndVersions(t *testing.T) {
	g := NewLegendsRoom()
	candidates := map[string]bool{}
	for i := 1; i <= 5; i++ {
		v := g.View(i)
		if len(v.Prompt.Choices) != 2 {
			t.Fatal("draft")
		}
		for _, name := range v.Prompt.Choices {
			if candidates[name] {
				t.Fatal("duplicate")
			}
			candidates[name] = true
		}
	}
	c := Command{Seat: 1, Choice: 2, ID: "choose", Window: 1}
	reject(t, g, Command{Seat: 1, Choice: 3, ID: "bad", Window: 1})
	apply(t, g, c)
	c.ID = "repeat"
	reject(t, g, c)
	expect(t, g.View(2).Seats[0].Avatar == "" && g.View(1).Prompt == nil, g)
	restored, err := Restore(saved(t, g))
	if err != nil {
		t.Fatal(err)
	}
	apply(t, restored, restored.Timeout())
	for i := 1; i <= 5; i++ {
		pick := 0
		if i == 1 {
			pick = 1
		}
		expect(t, restored.View(0).Seats[i-1].Avatar == g.s.Seats[i].Choices[pick], restored)
	}
	b := saved(t, restored)
	var a archive
	if err = json.Unmarshal(b, &a); err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"invalid", beaconVersion, Version} {
		a.Version = v
		bad, _ := json.Marshal(a)
		if _, err = Restore(bad); err == nil {
			t.Fatal("mixed archive", v)
		}
	}
	restored.s.Legends.IDs[1] = "cloud.2"
	if restored.Check() == nil {
		t.Fatal("unavailable version")
	}
	g.s.Seats[2].Choices[0] = g.s.Seats[1].Choices[1]
	if g.Check() == nil {
		t.Fatal("duplicate hero")
	}
}
func TestOffenseDefense(t *testing.T) {
	g := heroFixture("赵云", 1)
	g.order(1, 2)
	g.s.Attacked = true
	invoke(t, g)
	expect(t, !g.s.Attacked && g.s.Field.Camps[1].Orders == 1, g)
	g.s.Attacked = true
	c := cmd(g)
	c.Skill = 1
	reject(t, g, c)
	g = heroFixture("赵云", 2)
	g.order(2, 2)
	give(g, 1, assault)
	use(t, g, 2)
	invoke(t, g)
	expect(t, g.s.Seats[2].HP == 4 && g.s.Phase == Play, g)

	g = heroFixture("张辽", 1)
	give(g, 1, assault)
	g.order(2, 1)
	use(t, g, 2)
	expect(t, g.s.Phase == Defend && g.s.Field.Camps[2].Orders == 0, g)
	g = heroFixture("黄盖", 1)
	g.s.Seats[1].HP = 2
	invoke(t, g)
	g.heal(1)
	expect(t, len(g.s.Seats[1].Hand) == 2 && len(g.skills(1)) == 0, g)
	g.s.Seats[1].HP = 1
	g.s.Legends.Used[1] = false
	expect(t, len(g.skills(1)) == 0, g)
}
func TestDistributeAndScout(t *testing.T) {
	g := heroFixture("荀彧", 1)
	give(g, 1, guard, medic)
	c := cmd(g, 1)
	c.Skill = 1
	reject(t, g, c)
	invoke(t, g)
	expect(t, g.View(2).Hand[0] == "守势" && len(g.View(3).Hand) == 0 && g.events[len(g.events)-1].Detail == "1", g)
	g = heroFixture("鲁肃", 1)
	give(g, 1, guard)
	invoke(t, g)
	expect(t, len(g.s.Seats[1].Hand) == 2 && len(g.s.Seats[2].Hand) == 1 && g.s.Field.Camps[2].Orders == 1, g)
	g = heroFixture("诸葛亮", 1)
	top := g.s.Deck[0]
	expect(t, len(g.View(1).Prompt.Peek) == 2 && g.View(2).Prompt == nil && g.View(0).Prompt == nil, g)
	invoke(t, g)
	expect(t, g.s.Deck[1] == top && len(g.View(1).Prompt.Peek) == 0, g)
}
func TestEquipmentAndRefill(t *testing.T) {
	g := heroFixture("孙尚香", 1)
	equip(g, 1, mail)
	equip(g, 1, drum)
	g.clearGear(1)
	expect(t, g.s.Field.Camps[1].Orders == 1, g)
	equip(g, 1, bow)
	equip(g, 1, wind)
	g.unequip(1, 0, 0)
	g.unequip(1, 2, 0)
	expect(t, g.s.Field.Camps[1].Orders == 3, g)
	g = heroFixture("陆逊", 1)
	give(g, 1, bow)
	use(t, g, 0)
	expect(t, len(g.s.Seats[1].Hand) == 1, g)
	g.discard(1, g.s.Seats[1].Hand)
	give(g, 1, wind)
	use(t, g, 0)
	expect(t, len(g.s.Seats[1].Hand) == 0, g)
}
func TestJ11JudgmentRescue(t *testing.T) {
	g := heroFixture("诸葛亮", 1)
	g.s.Seats[1].HP = 1
	g.s.Field.Camps[1].Delayed = []int{extract(g, trap)}
	for k, id := range g.s.Deck {
		if catalog[id] == medic && face(id).Rank%2 == 1 {
			g.s.Deck[0], g.s.Deck[k] = id, g.s.Deck[0]
			break
		}
	}
	g.startTurn()
	expect(t, g.s.Phase == Rescue && len(g.View(1).Hand) == 1, g)
	use(t, g, 0)
	expect(t, g.s.Seats[1].HP == 1 && g.s.Phase == Play && len(g.s.Seats[1].Hand) == 2, g)
}
func TestJ21J22Emergency(t *testing.T) {
	g := heroFixture("华佗", 1)
	give(g, 1, medic)
	g.s.Seats[3].HP = 1
	// 徐晃先把三点降为两点，再由华佗续脉。
	g.damage(step{To: 3, N: 3})
	invoke(t, g)
	expect(t, g.s.Phase == Rescue && g.s.Seats[3].HP == 0 && len(g.skills(1)) == 0, g)
	c := cmd(g)
	c.Skill = 1
	reject(t, g, c)
	use(t, g, 0)
	expect(t, g.s.Seats[3].HP == 1, g)
	g.damage(step{To: 3, N: 1})
	invoke(t, g)
	expect(t, g.s.Phase == Play, g)
	g = heroFixture("徐晃", 1)
	g.s.Seats[1].HP = 1
	g.order(1, 3)
	g.damage(step{To: 1, N: 3})
	expect(t, g.s.Seats[1].HP == 0 && g.s.Field.Camps[1].Orders == 1 && g.s.Phase == Rescue, g)
	pass(t, g)
	expect(t, g.s.Actor == 2 && g.s.Seats[1].HP == 0, g)
}
func TestJ23DeferredTurn(t *testing.T) {
	g := heroFixture("张辽", 4)
	g.s.Current = 3
	g.s.Victim = 3
	g.eliminate(4)
	expect(t, g.s.Legends.Bonus == 4 && g.s.Current == 3, g)
	g.endTurn()
	expect(t, g.s.Current == 4 && g.s.Legends.ReturnAfter == 3, g)
	g.endTurn()
	expect(t, g.s.Current == 4 && g.s.Legends.ReturnAfter == 0, g)
	g.endTurn()
	expect(t, g.s.Current == 5, g)
	g = heroFixture("张辽", 4)
	g.s.Current = 3
	g.s.Seats[3].Dead = true
	g.s.Victim = 2
	g.eliminate(4)
	expect(t, g.s.Legends.Bonus == 0, g)
}
func TestHeroRecovery(t *testing.T) {
	for seed := uint64(0); seed < 20; seed++ {
		g := legends(seed, nil)
		apply(t, g, g.Timeout())
		for i := 0; i < 30 && !g.Finished(); i++ {
			if len(g.skills(g.s.Actor)) > 0 {
				invoke(t, g)
			} else {
				apply(t, g, g.Timeout())
			}
		}
		b := saved(t, g)
		copy, err := Restore(b)
		if err != nil || !bytes.Equal(b, saved(t, copy)) {
			t.Fatal(seed, err)
		}
		for seat := 0; seat <= 5; seat++ {
			frames, err := Replay(b, seat)
			if err != nil || !reflect.DeepEqual(frames[len(frames)-1].View, g.View(seat)) {
				t.Fatal(seat, err)
			}
		}
	}
}
