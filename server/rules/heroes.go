package rules

import (
	"crypto/rand"
	"fmt"
	"slices"
)

const Legends = "H160"
const legendVersion = "P4/Y160/1"

// The short title and full rules shown in the codex travel with the same
// immutable roster used for dealing. Identity is independent of character.
type Hero struct{ ID, Name, Role, Skill, Text string }

var roster = [...]Hero{
	{"cloud.1", "赵云", "攻守", "折锋", "每个回合限一次。主动进攻后可耗 1 令重获一次进攻机会，或在本人防御时耗 1 令挡下本次攻击。两种用途共享次数。"},
	{"raid.1", "张辽", "牵制", "断旌", "自己回合的首次主动基础进攻，目标失 1 令，仍能防御。每局首次在回合角色死亡前或将其击杀时取得击杀，若游戏继续且自己存活，回合结束后追加一回合。"},
	{"wall.1", "徐晃", "防守", "砺垒", "每个回合首次受到至少 2 点伤害时减 1。每次濒死首次检查时，若有 2 令则自动消耗并回复 1，未脱险仍要求救。"},
	{"fire.1", "黄盖", "冒险", "灼帆", "自己出牌时限一次。体力至少 2 时可失去 1 点体力，摸 2 张并得 1 令。失去体力不传导，回复后不刷新。"},
	{"herb.1", "华佗", "救援", "续脉", "轮到自己救援时，可令濒死者回复 1，若仍未脱险则自己得 1 令。同一次濒死限一次，仍可继续用军医。"},
	{"grain.1", "荀彧", "调配", "转饷", "自己出牌时限一次。将最早获得的一张手牌暗交另一存活席，双方各得 1 令。公开流向与数量，不公开牌面。"},
	{"gear.1", "孙尚香", "装备", "铸花", "每批失去装备得 1 令。一次同时卸下多件只得 1 令，独立换装分别计。阵亡清理不触发。"},
	{"star.1", "诸葛亮", "筹划", "观烽", "自己出牌时可私看牌堆顶两张，可交换一次，交换后本回合不再预览。自己的营令最终判出军医时获得该牌，判定结果不变。"},
	{"aid.1", "鲁肃", "协作", "通津", "自己出牌时限一次。选另一存活席，双方各摸 1 张，手牌原先较少者再得 1 令。平手无人得令。无需知道身份。"},
	{"tide.1", "陆逊", "补给", "潮生", "每回合首次主动用牌或本人防御用牌后空手且结算完仍空手，若仍存活，摸 1 张并得 1 令。其他方式空手不触发。"},
}

type legendState struct {
	IDs                [6]string
	Used               [6]bool
	Saved              bool
	Bonus, ReturnAfter int
	Granted            bool
}

func Heroes() []Hero { return slices.Clone(roster[:]) }
func NewLegendsRoom() *Game {
	key := make([]byte, 32)
	rand.Read(key)
	return legends(0, key)
}
func legends(seed uint64, key []byte) *Game {
	g := build(seed, key, true)
	g.s.Legends = &legendState{}
	heroes := Heroes()
	rng := g.random(1 << 63)
	rng.Shuffle(len(heroes), func(i, j int) { heroes[i], heroes[j] = heroes[j], heroes[i] })
	for i := 1; i <= 5; i++ {
		g.s.Seats[i].Choices = [2]string{heroes[i*2-2].Name, heroes[i*2-1].Name}
	}
	return g
}
func (g *Game) Mode() string {
	if g.s.Legends != nil {
		return Legends
	}
	if g.IsBeacon() {
		return Beacon
	}
	return ""
}
func (g *Game) hero(i int) string {
	if g.s.Legends == nil || i < 1 || i > 5 || g.s.Seats[i].Dead {
		return ""
	}
	return g.s.Seats[i].Avatar
}
func (g *Game) announce(i, j int) {
	for _, h := range roster {
		if h.Name == g.hero(i) {
			g.emit("技能", i, j, h.Skill)
			return
		}
	}
}
func (g *Game) checkRoster() error {
	if g.s.Legends == nil {
		return nil
	}
	if g.s.Field == nil {
		return ErrInvalid
	}
	seen := map[string]bool{}
	for i := 1; i <= 5; i++ {
		p := g.s.Seats[i]
		for _, name := range p.Choices {
			if seen[name] || !slices.ContainsFunc(roster[:], func(h Hero) bool { return h.Name == name }) {
				return ErrInvalid
			}
			seen[name] = true
		}
		if p.Avatar == "" && g.s.Phase == Pick && g.s.Legends.IDs[i] == "" {
			continue
		}
		if !slices.Contains(p.Choices[:], p.Avatar) || !slices.ContainsFunc(roster[:], func(h Hero) bool { return h.Name == p.Avatar && g.s.Legends.IDs[i] == h.ID }) {
			return ErrInvalid
		}
	}
	return nil
}

type SkillOption struct {
	Label  string
	Target int
}

func (g *Game) skills(i int) []SkillOption {
	s := &g.s
	l := s.Legends
	if l == nil || i != s.Actor || i == 0 {
		return nil
	}
	name := g.hero(i)
	one := func(label string) []SkillOption { return []SkillOption{{Label: label}} }
	if s.Phase == Rescue && name == "华佗" && !l.Saved {
		return one("续脉 · 回复 1")
	}
	if l.Used[i] {
		return nil
	}
	if name == "赵云" && s.Field.Camps[i].Orders > 0 {
		if s.Phase == Defend {
			return one("折锋 · 挡下")
		}
		if s.Phase == Play && s.Attacked {
			return one("折锋 · 再攻")
		}
	}
	if s.Phase != Play {
		return nil
	}
	switch name {
	case "黄盖":
		if s.Seats[i].HP >= 2 {
			return one("灼帆 · 失 1 摸 2")
		}
	case "荀彧", "鲁肃":
		if name == "荀彧" && len(s.Seats[i].Hand) == 0 {
			return nil
		}
		var options []SkillOption
		for j := 1; j <= 5; j++ {
			if j != i && !s.Seats[j].Dead {
				options = append(options, SkillOption{fmt.Sprintf("%d 号", j), j})
			}
		}
		return options
	case "诸葛亮":
		if len(s.Deck) >= 2 {
			return one("观烽 · 交换")
		}
	}
	return nil
}

func (g *Game) skill(c Command) {
	s := &g.s
	l := s.Legends
	i := c.Seat
	j := g.skills(i)[c.Skill-1].Target
	if s.Phase == Rescue {
		j = s.Victim
		l.Saved = true
	} else {
		l.Used[i] = true
	}
	g.announce(i, j)
	switch g.hero(i) {
	case "赵云":
		g.order(i, -1)
		if s.Phase == Defend {
			g.block(i, s.Field.Waiting)
			g.run()
			return
		}
		s.Attacked = false
	case "黄盖":
		s.Seats[i].HP--
		g.order(i, 1)
		if !g.draw(i, 2) {
			return
		}
	case "荀彧":
		id := s.Seats[i].Hand[0]
		g.remove(i, id)
		s.Seats[j].Hand = append(s.Seats[j].Hand, id)
		g.order(i, 1)
		g.order(j, 1)
		g.emit("交牌", i, j, "1")
	case "诸葛亮":
		s.Deck[0], s.Deck[1] = s.Deck[1], s.Deck[0]
	case "鲁肃":
		a, b := len(s.Seats[i].Hand), len(s.Seats[j].Hand)
		if !g.ensure(2) {
			return
		}
		g.draw(i, 1)
		g.draw(j, 1)
		if a < b {
			g.order(i, 1)
		} else if b < a {
			g.order(j, 1)
		}
	case "华佗":
		g.heal(j)
		if s.Seats[j].HP <= 0 {
			g.order(i, 1)
			g.wait(Rescue, i, 12000)
			return
		}
		g.run()
		return
	}
	g.resumePlay()
}

func (g *Game) block(i int, w step) {
	f := g.s.Field
	if w.Pierced {
		f.Ignore[w.To]--
	}
	if f.has(w.From, drum) {
		g.order(w.From, 2)
	}
	if f.has(w.From, hammer) {
		g.order(w.To, -2)
	}
	g.emit("挡下", i, w.To, g.name(g.s.Pending))
}
func (g *Game) nextTurn() int {
	s := &g.s
	l := s.Legends
	next := g.next(s.Current, 1)
	if l == nil {
		return next
	}
	if l.ReturnAfter != 0 {
		next = g.next(l.ReturnAfter, 1)
		l.ReturnAfter = 0
	}
	if l.Bonus != 0 {
		bonus := l.Bonus
		l.Bonus = 0
		if !s.Seats[bonus].Dead {
			l.ReturnAfter = s.Current
			g.emit("追加回合", bonus, 0, "断旌")
			return bonus
		}
	}
	return next
}
