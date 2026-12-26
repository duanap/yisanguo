// Command t40 runs a local training table. It has no network listeners.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/duanap/yisanguo/server/rules"
)

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run(args []string, in io.Reader, out io.Writer) error {
	flags := flag.NewFlagSet("t40", flag.ContinueOnError)
	seed := flags.Uint64("seed", 1, "local deterministic seed")
	resume := flags.String("resume", "", "load a private snapshot")
	save := flags.String("save", "", "write a private snapshot")
	replay := flags.String("replay", "", "verify and print replay frames")
	seat := flags.Int("seat", 0, "projection 0 public or 1..5 private")
	pause := flags.String("pause", "", "pause at next phase e.g. 防御 or 求救")
	manual := flags.Bool("stdin", false, "read JSON decisions from stdin instead of demonstration")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 || (*replay != "" && (*resume != "" || *manual || *save != "" || *pause != "")) || (*manual && *pause != "") {
		return fmt.Errorf("incompatible options; use -help")
	}
	switch *pause {
	case "", rules.Pick, rules.Play, rules.Drop, rules.Defend, rules.Rescue, rules.Over:
	default:
		return fmt.Errorf("unknown pause phase %q", *pause)
	}
	if *seat < 0 || *seat > 5 {
		return rules.ErrInvalid
	}
	enc := json.NewEncoder(out)
	if *replay != "" {
		b, e := os.ReadFile(*replay)
		if e != nil {
			return e
		}
		frames, e := rules.Replay(b, *seat)
		if e != nil {
			return e
		}
		for _, f := range frames {
			if err := enc.Encode(f); err != nil {
				return err
			}
		}
		return nil
	}
	g := rules.New(*seed)
	if *resume != "" {
		b, e := os.ReadFile(*resume)
		if e != nil {
			return e
		}
		g, e = rules.Restore(b)
		if e != nil {
			return e
		}
	}
	if *manual {
		dec := json.NewDecoder(in)
		dec.DisallowUnknownFields()
		for {
			if err := enc.Encode(struct {
				Now  int64
				View rules.View
			}{g.Now(), g.View(*seat)}); err != nil {
				return err
			}
			if g.View(0).Phase == rules.Over {
				break
			}
			var c rules.Command
			err := dec.Decode(&c)
			if err == io.EOF {
				break
			}
			if err != nil {
				return err
			}
			if _, err = g.Apply(c); err != nil {
				return err
			}
		}
	} else {
		for g.View(0).Phase != rules.Over {
			if _, err := g.Apply(example(g)); err != nil {
				return err
			}
			if *pause != "" && g.View(0).Phase == *pause {
				break
			}
		}
	}
	b, err := g.Save()
	if err != nil {
		return err
	}
	if _, err = rules.Restore(b); err != nil {
		return err
	}
	if *save != "" {
		if err = writeSnapshot(*save, b); err != nil {
			return err
		}
	}
	return enc.Encode(struct {
		Steps, Events int
		View          rules.View
	}{g.Steps(), len(g.Events()), g.View(*seat)})
}

// Publish only a complete snapshot, including when resuming into the same path.
func writeSnapshot(path string, b []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".t40-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

// Deterministic smoke-test driver. Each decision reads only its own projection.
func example(g *rules.Game) rules.Command {
	for i := 1; i <= 5; i++ {
		v := g.View(i)
		w := v.Prompt
		if w == nil {
			continue
		}
		c := rules.Command{ID: fmt.Sprintf("demo-%d", g.Steps()+1), At: g.Now() + min(500, w.Remaining-1), Window: w.Window, Seat: i}
		switch v.Phase {
		case rules.Pick:
			c.Choice = 1
		case rules.Drop:
			c.Slots = w.Allowed[:w.Required]
		default:
			if len(w.Allowed) > 0 && (v.Phase != rules.Rescue || v.Victim == i) {
				slot := w.Allowed[0]
				c.Slots = []int{slot}
				if v.Hand[slot-1] == "进袭" {
					c.Target = w.Targets[0]
					// Exercise both neighbors and concentrate attacks, without
					// consulting hidden roles or anyone else's hand.
					for _, j := range w.Targets[1:] {
						hp, best := v.Seats[j-1].HP, v.Seats[c.Target-1].HP
						if hp < best || hp == best && j < c.Target {
							c.Target = j
						}
					}
				}
			}
		}
		return c
	}
	panic("unfinished game has no decision")
}
