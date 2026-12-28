// Package rules implements the offline P0.1 training room. One owner serializes
// calls to a Game. No wall clock, storage or transport is consulted here.
package rules

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	prng "math/rand/v2"
	"slices"
)

const Version = "P0.1/T40/1"
const (
	Lord     = "主公"
	Loyal    = "忠臣"
	Rebel    = "反贼"
	Spy      = "内奸"
	CourtWin = "主忠胜"
	RebelWin = "反贼胜"
	SpyWin   = "内奸胜"
	Draw     = "平局"
	Pick     = "选头像"
	Play     = "出牌"
	Defend   = "防御"
	Rescue   = "求救"
	Drop     = "弃牌"
	Over     = "终局"
)

func Kind(id int) string {
	switch {
	case id < 1 || id > 40:
		return ""
	case id <= 18:
		return "进袭"
	case id <= 28:
		return "守势"
	case id <= 36:
		return "军医"
	default:
		return "整备"
	}
}

type player struct {
	Role, Avatar string
	Choices      [2]string
	HP, Max      int
	Dead         bool
	Hand         []int // oldest first, never sorted by client preference
}
type state struct {
	Legends                                      *legendState `json:",omitempty"`
	Field                                        *battlefield `json:",omitempty"`
	Seats                                        [6]player    // index 0 is not a seat
	Deck, Discard                                []int
	Shuffle                                      uint64
	Phase, Result                                string
	Turn, Current, Actor, Victim, Pending, Asked int
	Attacked                                     bool
	Window                                       int
	Now, Deadline, Budget                        int64 // logical milliseconds
}

// Event contains public facts only. Information learned privately is available
// from the corresponding seat projection after each recorded decision.
type Event struct {
	Seq          int
	At           int64
	What         string
	Seat, Target int
	Detail       string
}
type Game struct {
	key      []byte
	seed     uint64
	s        state
	events   []Event
	inputs   []Command
	receipts map[string]int
}

func New(seed uint64) *Game {
	return newGame(seed, nil)
}

// NewRoom uses a private system-generated key. Only the server may store it.
func NewRoom() *Game {
	key := make([]byte, 32)
	rand.Read(key)
	return newGame(0, key)
}
func NewBeaconRoom() *Game {
	key := make([]byte, 32)
	rand.Read(key)
	return build(0, key, true)
}
func (g *Game) random(stream uint64) *prng.Rand {
	if g.key == nil {
		return prng.New(prng.NewPCG(g.seed, stream))
	}
	key := [32]byte(g.key)
	binary.LittleEndian.PutUint64(key[:], binary.LittleEndian.Uint64(key[:])^stream)
	return prng.New(prng.NewChaCha8(key))
}
func newGame(seed uint64, key []byte) *Game {
	return build(seed, key, false)
}
func build(seed uint64, key []byte, expanded bool) *Game {
	g := &Game{key: key, seed: seed, receipts: make(map[string]int)}
	roles := []string{Lord, Loyal, Rebel, Rebel, Spy}
	avatars := []string{"松", "竹", "梅", "兰", "鹤", "鹿", "雁", "鲤", "山", "川"}
	rng := g.random(0)
	rng.Shuffle(5, func(i, j int) { roles[i], roles[j] = roles[j], roles[i] })
	rng.Shuffle(10, func(i, j int) { avatars[i], avatars[j] = avatars[j], avatars[i] })
	for i, r := range roles {
		n := 4
		if r == Lord {
			n++
			g.s.Current = i + 1
		}
		g.s.Seats[i+1] = player{Role: r, HP: n, Max: n, Choices: [2]string{avatars[2*i], avatars[2*i+1]}}
	}
	size := 40
	if expanded {
		size = 160
		g.s.Field = &battlefield{}
	}
	for i := 1; i <= size; i++ {
		g.s.Deck = append(g.s.Deck, i)
	}
	g.shuffle(g.s.Deck)
	g.emit("主公", g.s.Current, 0, "")
	g.wait(Pick, 0, 20000)
	return g
}
func (g *Game) shuffle(cards []int) {
	g.s.Shuffle++
	rng := g.random(g.s.Shuffle)
	rng.Shuffle(len(cards), func(i, j int) { cards[i], cards[j] = cards[j], cards[i] })
}
func (g *Game) emit(what string, seat, target int, detail string) {
	g.events = append(g.events, Event{len(g.events) + 1, g.s.Now, what, seat, target, detail})
}
func (g *Game) wait(phase string, actor int, ms int64) {
	s := &g.s
	s.Phase = phase
	s.Actor = actor
	s.Window++
	s.Deadline = s.Now + ms
}
func (g *Game) finish(result, why string) {
	s := &g.s
	s.Result = result
	s.Actor = 0
	s.Phase = Over
	s.Deadline = 0
	g.emit("终局", 0, 0, result+" / "+why)
}
func (g *Game) draw(seat, n int) bool {
	if !g.ensure(n) {
		return false
	}
	s := &g.s
	p := &s.Seats[seat]
	p.Hand = append(p.Hand, s.Deck[:n]...)
	s.Deck = s.Deck[n:]
	g.emit("摸牌", seat, 0, fmt.Sprint(n))
	return true
}
func (g *Game) ensure(n int) bool {
	s := &g.s
	if len(s.Deck)+len(s.Discard) < n {
		g.finish(Draw, "两堆不足")
		return false
	}
	if len(s.Deck) < n {
		g.shuffle(s.Discard)
		s.Deck = append(s.Deck, s.Discard...)
		s.Discard = nil
		g.emit("洗牌", 0, 0, "")
	}
	return true
}
func (g *Game) next(i, dir int) int {
	for k := 0; k < 5; k++ {
		i = (i-1+dir+5)%5 + 1
		if !g.s.Seats[i].Dead {
			return i
		}
	}
	panic("no living seat")
}
func (g *Game) deal() {
	s := &g.s
	for i := 1; i <= 5; i++ {
		g.emit("亮相", i, 0, s.Seats[i].Avatar)
	}
	for k := 0; k < 20; k++ {
		g.draw((s.Current-1+k)%5+1, 1)
	}
	g.startTurn()
}
func (g *Game) startTurn() {
	s := &g.s
	s.Turn++
	if s.Legends != nil {
		s.Legends.Used = [6]bool{}
	}
	s.Attacked = false
	s.Budget = 45000
	g.emit("准备", s.Current, 0, fmt.Sprint(s.Turn))
	if s.Field != nil {
		g.campStart()
		return
	}
	g.emit("判定", s.Current, 0, "无")
	if g.draw(s.Current, 2) {
		g.resumePlay()
	}
}
func (g *Game) resumePlay() {
	g.wait(Play, g.s.Current, g.s.Budget)
}
func (g *Game) endTurn() {
	s := &g.s
	g.emit("结束回合", s.Current, 0, "")
	if s.Turn == 100 {
		g.finish(Draw, "回合上限")
		return
	}
	s.Current = g.nextTurn()
	g.startTurn()
}
func (g *Game) remove(i, id int) {
	p := &g.s.Seats[i]
	j := slices.Index(p.Hand, id)
	p.Hand = slices.Delete(p.Hand, j, j+1)
}
func (g *Game) discard(i int, cards []int) {
	for _, id := range slices.Clone(cards) {
		g.remove(i, id)
		g.s.Discard = append(g.s.Discard, id)
		g.emit("弃牌", i, 0, g.name(id))
	}
}
func (g *Game) resolve() {
	s := &g.s
	s.Discard = append(s.Discard, s.Pending)
	s.Pending = 0
	s.Victim = 0
	s.Asked = 0
	g.resumePlay()
}
func (g *Game) death() {
	if g.eliminate(g.s.Current) {
		g.resolve()
	}
}
func (g *Game) eliminate(source int) bool {
	s := &g.s
	victim := &s.Seats[s.Victim]
	victim.Dead = true
	g.emit("阵亡", s.Victim, 0, victim.Role)
	var alive, enemy int
	for _, p := range s.Seats[1:] {
		if p.Dead {
			continue
		}
		alive++
		if p.Role == Rebel || p.Role == Spy {
			enemy++
		}
	}
	if victim.Role == Lord {
		if alive == 1 && s.Seats[g.next(s.Victim, 1)].Role == Spy {
			g.finish(SpyWin, "内奸独存")
		} else {
			g.finish(RebelWin, "主公阵亡")
		}
		return false
	}
	if enemy == 0 {
		g.finish(CourtWin, "敌对身份清除")
		return false
	}
	if l := s.Legends; l != nil && !l.Granted && g.hero(source) == "张辽" && (s.Current == s.Victim || !s.Seats[s.Current].Dead) {
		l.Granted = true
		l.Bonus = source
		g.announce(source, s.Victim)
	}
	g.discard(s.Victim, victim.Hand)
	if s.Field != nil {
		g.clearCamp(s.Victim)
	}
	killer := &s.Seats[source]
	if source == 0 || killer.Dead {
		return true
	}
	if victim.Role == Rebel {
		if !g.draw(source, 3) {
			return false
		}
	} else if victim.Role == Loyal && killer.Role == Lord {
		g.discard(source, killer.Hand)
		if s.Field != nil {
			g.clearGear(source)
		}
	}
	return true
}

// Check validates the material ledger at every committed decision boundary.
// A terminal game can still contain a card in resolution.
func (g *Game) Check() error {
	s := &g.s
	if err := g.checkRoster(); err != nil {
		return err
	}
	size := 40
	if s.Field != nil {
		size = 160
	}
	count := make([]int, size+1)
	check := func(ids []int) error {
		for _, id := range ids {
			if id < 1 || id > size || count[id] != 0 {
				return errors.New("invalid or duplicate card")
			}
			count[id]++
		}
		return nil
	}
	for _, ids := range [][]int{s.Deck, s.Discard} {
		if err := check(ids); err != nil {
			return err
		}
	}
	if s.Field != nil {
		if err := s.Field.check(check); err != nil {
			return err
		}
	}
	if s.Pending != 0 {
		if err := check([]int{s.Pending}); err != nil {
			return err
		}
	}
	for _, p := range s.Seats[1:] {
		if err := check(p.Hand); err != nil {
			return err
		}
		if p.HP > p.Max || p.Dead && p.HP > 0 {
			return errors.New("invalid health")
		}
	}
	for _, n := range count[1:] {
		if n != 1 {
			return errors.New("missing card")
		}
	}
	if s.Phase != Over && (s.Deadline <= s.Now || s.Seats[s.Actor].Dead) {
		return errors.New("invalid wait")
	}
	if s.Field == nil && s.Phase != Over && (s.Pending != 0) != (s.Phase == Defend || s.Phase == Rescue) {
		return errors.New("invalid pending attack")
	}
	return nil
}
