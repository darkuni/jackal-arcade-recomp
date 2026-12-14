package board_test

import (
	"math"
	"os"
	"testing"

	"github.com/darkuni/jackal-arcade-recomp/internal/assets"
	"github.com/darkuni/jackal-arcade-recomp/internal/board"
)

// TestSound checks the YM2151 plays once a game starts. ROM: $ROM_ZIP.
func TestSound(t *testing.T) {
	zip := os.Getenv("ROM_ZIP")
	if zip == "" {
		t.Skip("ROM_ZIP not set")
	}
	r, err := assets.Load(zip)
	if err != nil {
		t.Fatal(err)
	}
	b := board.New(r)
	var e float64
	n := 0
	for f := 0; f < 1500; f++ {
		b.IN0, b.IN1 = 0xff, 0xff
		switch {
		case f >= 600 && f < 606:
			b.IN0 &^= board.Coin1
		case f >= 700 && f < 706:
			b.IN0 &^= board.Start1
		}
		if f > 800 && f%10 < 3 {
			b.IN1 &^= board.Shoot
		}
		b.RunFrame()
		s := b.DrainSamples()
		if f > 700 {
			for _, v := range s {
				e += float64(v) * float64(v)
				n++
			}
		}
	}
	rms := math.Sqrt(e / float64(n))
	t.Logf("rms %.4f over %d samples (%d a frame)", rms, n, n/799)
	if rms < 0.01 {
		t.Fatal("silent")
	}
}
