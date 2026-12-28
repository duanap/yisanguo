package rules

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
)

type SeatView struct {
	Camp           *CampView `json:",omitempty"`
	Role, Avatar   string
	HP, Max, Count int
	Dead           bool
}
type Prompt struct {
	Skills    []SkillOption `json:",omitempty"`
	Peek      []Face        `json:",omitempty"`
	Options   map[int][]int `json:",omitempty"`
	Buttons   []string      `json:",omitempty"`
	Window    int
	Remaining int64
	Choices   []string
	Allowed   []int // one-based hand slots
	Targets   []int
	Required  int
}
type View struct {
	Faces                                []Face `json:",omitempty"`
	Pool                                 []Face `json:",omitempty"`
	Focus                                string `json:",omitempty"`
	Seats                                [5]SeatView
	Phase, Result                        string
	Reason                               string
	Discarded                            []string
	ActiveRemaining                      int64
	Turn, Current, Victim, Deck, Discard int
	Hand                                 []string
	Prompt                               *Prompt
}

func (g *Game) View(seat int) View {
	s := &g.s
	v := View{Phase: s.Phase, Result: s.Result, Turn: s.Turn, Current: s.Current, Victim: s.Victim, Deck: len(s.Deck), Discard: len(s.Discard)}
	for _, id := range s.Discard {
		v.Discarded = append(v.Discarded, g.name(id))
	}
	if s.Phase == Over {
		v.Reason = g.events[len(g.events)-1].Detail
	} else if seat == s.Current && s.Phase != Drop {
		v.ActiveRemaining = s.Budget
	}
	if s.Field != nil {
		g.campView(&v)
	}
	for i := 1; i <= 5; i++ {
		p := s.Seats[i]
		q := &v.Seats[i-1]
		q.Dead = p.Dead
		if p.Role == Lord || p.Dead || i == seat || s.Phase == Over {
			q.Role = p.Role
		}
		if s.Phase != Pick {
			q.Avatar = p.Avatar
			q.HP = p.HP
			q.Max = p.Max
			q.Count = len(p.Hand)
			if s.Field != nil && s.Field.Locked[i] != 0 && i != seat {
				q.Count++
			}
		}
		if i != seat || p.Dead {
			continue
		}
		for _, id := range p.Hand {
			v.Hand = append(v.Hand, g.name(id))
			if s.Field != nil {
				v.Faces = append(v.Faces, face(id))
			}
		}
		w := &Prompt{Window: s.Window, Remaining: s.Deadline - s.Now}
		if s.Phase == Pick {
			if p.Avatar != "" {
				q.Avatar = p.Avatar
				continue
			}
			w.Choices = slices.Clone(p.Choices[:])
			w.Required = 1
			v.Prompt = w
			continue
		}
		if s.Field != nil {
			g.campPrompt(&v, w, i)
			if v.Prompt != nil {
				w.Skills = g.skills(i)
				if g.hero(i) == "诸葛亮" && s.Phase == Play && len(w.Skills) > 0 {
					w.Peek = []Face{face(s.Deck[0]), face(s.Deck[1])}
				}
			}
			continue
		}
		if s.Actor != i {
			continue
		}
		v.Prompt = w
		if s.Phase == Drop {
			w.Required = len(p.Hand) - p.HP
		}
		for j, id := range p.Hand {
			c := Command{Seat: i, Slots: []int{j + 1}}
			if Kind(id) == "进袭" && s.Phase == Play {
				c.Target = g.next(i, 1)
			}
			if s.Phase == Drop || g.valid(c) {
				w.Allowed = append(w.Allowed, j+1)
				if c.Target != 0 && w.Targets == nil {
					w.Targets = slices.Compact([]int{c.Target, g.next(i, -1)})
				}
			}
		}
	}
	return v
}
func (g *Game) Events() []Event { return slices.Clone(g.events) }
func (g *Game) Now() int64      { return g.s.Now }
func (g *Game) Finished() bool  { return g.s.Phase == Over }
func (g *Game) Steps() int      { return len(g.inputs) }
func (g *Game) Tick(at int64) Command {
	return Command{ID: fmt.Sprintf("clock-%d", at), At: at, Window: g.s.Window}
}
func (g *Game) Timeout() Command { return g.Tick(g.s.Deadline) }

// Private archive: never use this as a seat projection. Rebuild from the
// decision log and compare both the public event stream and final snapshot.
type archive struct {
	Key     []byte `json:",omitempty"`
	Version string
	Seed    uint64
	Inputs  []Command
	Events  []Event
	State   state
}

func (g *Game) Save() ([]byte, error) {
	if err := g.Check(); err != nil {
		return nil, err
	}
	version := Version
	if g.s.Field != nil {
		version = beaconVersion
	}
	if g.s.Legends != nil {
		version = legendVersion
	}
	return json.Marshal(archive{g.key, version, g.seed, g.inputs, g.events, g.s})
}

type Frame struct {
	Step   int
	Events []Event
	View   View
}

func Restore(data []byte) (*Game, error) {
	g, _, err := rebuild(data, 0, false)
	return g, err
}
func Replay(data []byte, seat int) ([]Frame, error) {
	if seat < 0 || seat > 5 {
		return nil, ErrInvalid
	}
	_, frames, err := rebuild(data, seat, true)
	return frames, err
}
func rebuild(data []byte, seat int, playback bool) (*Game, []Frame, error) {
	var a archive
	if err := json.Unmarshal(data, &a); err != nil {
		return nil, nil, err
	}
	if a.Version != Version && a.Version != beaconVersion && a.Version != legendVersion {
		return nil, nil, errors.New("unsupported archive version")
	}
	if a.Key != nil && len(a.Key) != 32 {
		return nil, nil, ErrInvalid
	}
	var g *Game
	if a.Version == legendVersion {
		g = legends(a.Seed, a.Key)
	} else {
		g = build(a.Seed, a.Key, a.Version == beaconVersion)
	}
	var out []Frame
	cursor := 0
	capture := func() {
		if !playback {
			return
		}
		view := g.View(seat)
		if cursor == len(g.events) && len(out) > 0 && reflect.DeepEqual(out[len(out)-1].View, view) {
			return
		}
		out = append(out, Frame{len(out), slices.Clone(g.events[cursor:]), view})
		cursor = len(g.events)
	}
	capture()
	for i, c := range a.Inputs {
		n, err := g.Apply(c)
		if err != nil || n != i+1 {
			return nil, nil, fmt.Errorf("invalid decision %d", i+1)
		}
		capture()
	}
	if !reflect.DeepEqual(g.events, a.Events) || !reflect.DeepEqual(g.s, a.State) {
		return nil, nil, errors.New("replay divergence")
	}
	return g, out, nil
}
