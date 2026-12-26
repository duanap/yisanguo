package main

import (
	"bytes"
	"os"
	"reflect"
	"testing"

	"github.com/duanap/yisanguo/server/rules"
)

func TestFullGames(t *testing.T) {
	games := 100
	if os.Getenv("T40_LONG") == "1" {
		games = 10000
	}
	results := map[string]int{}
	covered := map[string]bool{}
	for seed := 1; seed <= games; seed++ {
		g := rules.New(uint64(seed))
		for g.View(0).Phase != rules.Over {
			if g.Steps() > 2000 {
				t.Fatalf("stalled seed %d", seed)
			}
			phase := g.View(0).Phase
			c := example(g)
			if !covered[phase] {
				covered[phase] = true
				b, err := g.Save()
				if err != nil {
					t.Fatal(err)
				}
				copyGame, err := rules.Restore(b)
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(c, example(copyGame)) {
					t.Fatalf("restored prompt changed: %s", phase)
				}
				g = copyGame
			}
			if _, err := g.Apply(c); err != nil {
				t.Fatalf("seed=%d action=%+v %v", seed, c, err)
			}
		}
		results[g.View(0).Result]++
		if seed <= 20 {
			data, err := g.Save()
			if err != nil {
				t.Fatal(err)
			}
			copyGame, err := rules.Restore(data)
			if err != nil {
				t.Fatal(err)
			}
			rebuilt, err := copyGame.Save()
			if err != nil || !bytes.Equal(data, rebuilt) {
				t.Fatalf("seed=%d replay mismatch", seed)
			}
			for i := 0; i <= 5; i++ {
				frames, err := rules.Replay(data, i)
				if err != nil {
					t.Fatal(err)
				}
				var events []rules.Event
				for _, f := range frames {
					events = append(events, f.Events...)
					if i == 0 && (len(f.View.Hand) > 0 || f.View.Prompt != nil) {
						t.Fatal("private data")
					}
					if f.View.Phase != rules.Over {
						for j, s := range f.View.Seats {
							if i != j+1 && !s.Dead && s.Role != "" && s.Role != rules.Lord {
								t.Fatal("identity leak")
							}
						}
					}
				}
				if !reflect.DeepEqual(events, g.Events()) || !reflect.DeepEqual(frames[len(frames)-1].View, g.View(i)) {
					t.Fatal("projection mismatch")
				}
			}
		}
	}
	if len(covered) != 5 {
		t.Fatal(covered)
	}
	t.Log(games, results)
}
