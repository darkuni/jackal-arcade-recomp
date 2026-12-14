package cabinet

import (
	"os"
	"testing"

	"github.com/darkuni/jackal-arcade-recomp/internal/achieve"
	"github.com/darkuni/jackal-arcade-recomp/internal/assets"
	"github.com/darkuni/jackal-arcade-recomp/internal/board"
	"github.com/darkuni/jackal-arcade-recomp/internal/stats"
)

// TestAchievementsPlay runs a scripted game (random driving and firing) and lists what
// unlocks, and when. ROM: $ROM_ZIP.
func TestAchievementsPlay(t *testing.T) {
	zip := os.Getenv("ROM_ZIP")
	if zip == "" {
		t.Skip("ROM_ZIP not set")
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	r, err := assets.Load(zip)
	if err != nil {
		t.Fatal(err)
	}
	b := board.New(r)
	a := &Cabinet{b: b, tr: stats.New()}
	a.tr.Attach(b)
	a.ach = achieve.New(achievementGame, achievementList, nil)
	for f := 0; f < 20000; f++ {
		b.IN0, b.IN1, b.IN2 = 0xff, 0xff, 0xff
		switch {
		case f >= 600 && f < 606:
			b.IN0 &^= board.Coin1
		case f >= 700 && f < 706:
			b.IN0 &^= board.Start1
		}
		if f > 800 {
			r := uint32(f/45) * 2654435761
			b.IN1 &^= []byte{board.Up, board.Up | board.Left, board.Up | board.Right, board.Left, board.Right, board.Down}[r>>8%6]
			if f%10 < 3 {
				b.IN1 &^= board.Shoot
			}
			if f%40 < 3 {
				b.IN1 &^= board.Launch
			}
		}
		b.RunFrame()
		b.DrainSamples()
		a.tr.Frame()
		before := map[int]bool{}
		for _, d := range achievementList {
			before[d.ID] = a.ach.Has(d.ID)
		}
		a.updateAchievements()
		for _, d := range achievementList {
			if a.ach.Has(d.ID) && !before[d.ID] {
				t.Logf("frame %5d score %d: %s", f, a.tr.Score(), d.Title)
			}
		}
		if f%6000 == 5999 {
			t.Logf("frame %d counts %+v", f, a.tr.Game)
		}
	}
	t.Logf("all time %+v", a.tr.Life)
	n, total, p, all := a.ach.Count()
	t.Logf("%d / %d achievements, %d / %d points", n, total, p, all)
	if a.tr.Life.Games != 1 || a.tr.Life.Deaths != 3 || a.tr.Life.Kills == 0 {
		t.Fatalf("want 1 game, 3 jeeps lost and some kills: %+v", a.tr.Life)
	}
}
