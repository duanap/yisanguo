package rules

// Beacon is an independent five-seat training set. IDs are local to this set.
// The research table is never loaded by the server.
const Beacon = "Y160"
const beaconVersion = "P3/Beacon/1"

func (g *Game) IsBeacon() bool { return g.s.Field != nil }

type effect int

const (
	none effect = iota
	assault
	guard
	medic
	prepare
	ember
	storm
	muster
	raid
	douse
	bridge
	beacons
	duel
	raidCamp
	rally
	fortify
	relay
	supply
	volley
	mist
	forge
	trap
	lance
	breaker
	torch
	hook
	drum
	bow
	blade
	hammer
	staff
	edge
	flag
	reed
	mantle
	mirror
	mail
	bay
	wind
	courier
	hill
	snow
	mistHorse
	gale
)

type cardSpec struct {
	Name, Hint, Group string
	Copies            int
}

const (
	basic  = "基础"
	plan   = "军略"
	delay  = "营令"
	weapon = "兵器"
	armor  = "护具"
	scout  = "前骑"
	rear   = "后骑"
)

var specs = [...]cardSpec{
	none:      {},
	assault:   {"进袭", "近战 1 · 命中得令", basic, 32},
	guard:     {"守势", "抵挡一次进攻", basic, 15},
	medic:     {"军医", "自疗或救援 1", basic, 12},
	prepare:   {"整备", "摸 2 张", basic, 10},
	ember:     {"烽矢", "火攻 1 · 消耗 2 令加伤", basic, 9},
	storm:     {"鸣镝", "雷攻 1 · 命中削令", basic, 7},
	muster:    {"点兵", "得 2 令，摸 1 张", plan, 4},
	raid:      {"抄营", "夺对手最早手牌，给其 1 令", plan, 4},
	douse:     {"清渠", "解除自己连营并回复 1", plan, 4},
	bridge:    {"移烽", "受击时把伤害转回来源", plan, 4},
	beacons:   {"连烽", "切换自己与对手的连营", plan, 4},
	duel:      {"夺印", "暗比，连营扣空手先受伤，败者失 1", plan, 4},
	raidCamp:  {"折旗", "拆敌兵器，自己得令", plan, 4},
	rally:     {"开仓", "先摸 1，再亮牌逐席分取", plan, 3},
	fortify:   {"拒征", "响应开仓，改摸 1 张", plan, 3},
	relay:     {"鸣援", "下家援攻，耗末手先伤连营目标", plan, 3},
	supply:    {"传粮", "他人摸 2，自己得令", plan, 3},
	volley:    {"夹击", "火攻目标及其下家，跳过自己", plan, 3},
	mist:      {"夜雾", "下次判黑少摸 1，红则得令", delay, 3},
	forge:     {"铸台", "下次判红多摸 2，黑则得令", delay, 2},
	trap:      {"伏炭", "下次判奇数受火伤 1，偶数解除连营", delay, 2},
	lance:     {"长铍", "进攻触及全场", weapon, 2},
	breaker:   {"破阵锥", "指定时压制目标护具", weapon, 1},
	torch:     {"引火弩", "进袭改为火攻", weapon, 1},
	hook:      {"钩镰", "命中时卸下后骑", weapon, 1},
	drum:      {"鸣鼓", "进攻被守势挡下时得 2 令", weapon, 1},
	bow:       {"双弦", "进攻时有 3 令则全耗，重复攻击", weapon, 1},
	blade:     {"砺锋", "指定手牌多于自己的目标加伤 1", weapon, 1},
	hammer:    {"震锤", "进攻受阻时削去目标 2 令", weapon, 1},
	staff:     {"节杖", "主动用军医时额外得 2 令", weapon, 1},
	edge:      {"疾刃", "进攻命中后摸 1", weapon, 1},
	flag:      {"护军旗", "受击时先向下家求助守势", weapon, 1},
	reed:      {"苇屏", "火伤加 1，普通受伤后得 2 令", armor, 2},
	mantle:    {"避雷衣", "有令时消耗 1 令抵消 1 点雷伤", armor, 2},
	mirror:    {"夺锋甲", "直接受伤后收走对方兵器", armor, 1},
	mail:      {"星盘", "防御或支援时可判红代守势", armor, 1},
	bay:       {"枣骝", "进攻距离增加 1", scout, 1},
	wind:      {"踏风", "装备时得 2 令", scout, 1},
	courier:   {"驿骑", "主动打出军略后摸 1", scout, 1},
	hill:      {"山驹", "他人进攻你时距离增加 1", rear, 1},
	snow:      {"雪蹄", "离开骑位时若受伤回复 1", rear, 1},
	mistHorse: {"隐踪", "每次成为直接进攻目标得令", rear, 1},
	gale:      {"巡骑", "自己的回合开始时得令", rear, 1},
}

var catalog = func() (out [161]effect) {
	i := 1
	for e, c := range specs {
		for range c.Copies {
			out[i] = effect(e)
			i++
		}
	}
	if i != 161 {
		panic("invalid beacon deck")
	}
	return
}()

type Face struct {
	Name, Hint, Group, Suit string
	Rank                    int
}

func face(id int) Face {
	spec := specs[catalog[id]]
	// Interleave suits and ranks; cycle the ranks three times per suit.
	n := (id - 1) * 37 % 160
	rank := (n/4)%13 + 1
	if n >= 156 {
		rank = []int{2, 12, 2, 12}[n%4]
	}
	return Face{spec.Name, spec.Hint, spec.Group, []string{"♠", "♥", "♣", "♦"}[n%4], rank}
}
func (g *Game) name(id int) string {
	if g.s.Field != nil {
		return specs[catalog[id]].Name
	}
	return Kind(id)
}
