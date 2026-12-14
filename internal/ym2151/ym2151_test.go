package ym2151

import "testing"

// TestTone plays A4 (key code $4A) on one carrier and checks the pitch.
func TestTone(t *testing.T) {
	c := New(3579545, 48000)
	w := func(a, v byte) { c.Write(0, a); c.Write(1, v) }
	w(0x20, 0xc7) // L+R, no feedback, algorithm 7
	w(0x28, 0x4a) // A4
	w(0x30, 0x00)
	for _, op := range []byte{0x00, 0x08, 0x10, 0x18} {
		w(0x40+op, 0x01) // MUL 1
		w(0x60+op, 0x7f) // silent
		w(0x80+op, 0x1f) // AR 31
		w(0xe0+op, 0x0f) // RR
	}
	w(0x60+0x18, 0x00) // C2 full volume
	w(0x08, 0x78)      // key on all
	var s []float32
	s = c.Run(3579545, s) // one second
	n := 0
	peak := float32(0)
	for i := 2; i < len(s); i += 2 {
		if s[i-2] < 0 && s[i] >= 0 {
			n++
		}
		if s[i] > peak {
			peak = s[i]
		}
	}
	t.Logf("%d samples, %d cycles a second, peak %.3f", len(s)/2, n, peak)
	if n < 435 || n > 445 || peak < 0.1 {
		t.Fatal("wrong tone")
	}
}
