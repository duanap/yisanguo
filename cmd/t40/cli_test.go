package main

import (
	"bytes"
	"encoding/json"
	"os"

	"path/filepath"
	"testing"

	"github.com/duanap/yisanguo/server/rules"
)

func TestCLI(t *testing.T) {
	dir := t.TempDir()
	wait := filepath.Join(dir, "waiting.t40")
	end := filepath.Join(dir, "end.t40")
	runCLI := func(input string, args ...string) []byte {
		t.Helper()
		var output bytes.Buffer
		if err := run(args, bytes.NewBufferString(input), &output); err != nil {
			t.Fatal(err)
		}
		return output.Bytes()
	}
	runCLI("", "-seed", "2", "-pause", rules.Defend, "-save", wait)
	load := func(file string) (*rules.Game, []byte) {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		g, err := rules.Restore(b)
		if err != nil {
			t.Fatal(err)
		}
		return g, b
	}
	g, _ := load(wait)
	v := g.View(2)
	if v.Phase != rules.Defend || v.Prompt == nil {
		t.Fatal(v)
	}
	// Trusted local controller can submit a private-seat decision over stdin.
	input, _ := json.Marshal(rules.Command{ID: "pass", Seat: 2, Window: v.Prompt.Window, At: g.Now()})
	manual := filepath.Join(dir, "manual.t40")
	runCLI(string(input), "-stdin", "-seat", "2", "-resume", wait, "-save", manual)
	changed, _ := load(manual)
	if changed.View(0).Phase != rules.Play {
		t.Fatal("manual pass")
	}
	runCLI("", "-resume", wait, "-pause", rules.Rescue, "-save", wait)
	g, _ = load(wait)
	if g.View(0).Phase != rules.Rescue {
		t.Fatal("not waiting for help")
	}
	runCLI("", "-resume", wait, "-save", end)
	g, b := load(end)
	if g.View(0).Result != rules.CourtWin {
		t.Fatal("wrong winner")
	}
	runCLI("", "-seed", "2", "-save", wait)
	_, straight := load(wait)
	if !bytes.Equal(straight, b) {
		t.Fatal("different saves")
	}
	output := runCLI("", "-replay", end)
	if !bytes.Contains(output, []byte(rules.CourtWin)) {
		t.Fatal("missing replay result")
	}
}
