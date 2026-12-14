package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/darkuni/jackal-arcade-recomp/internal/board"
)

// watchWrites logs main CPU writes to the addresses in $WATCH (hex, comma
// separated, lo-hi ranges allowed) with the PC that made them.
func watchWrites(b *board.Board, frame *int) {
	w := os.Getenv("WATCH")
	if w == "" {
		return
	}
	type rng struct{ lo, hi uint16 }
	var rs []rng
	for _, f := range strings.Split(w, ",") {
		p := strings.Split(f, "-")
		lo, _ := strconv.ParseUint(p[0], 16, 16)
		hi := lo
		if len(p) > 1 {
			hi, _ = strconv.ParseUint(p[1], 16, 16)
		}
		rs = append(rs, rng{uint16(lo), uint16(hi)})
	}
	seen := map[string]int{}
	b.OnWrite = func(a uint16, v byte) {
		for _, r := range rs {
			if a >= r.lo && a <= r.hi {
				k := fmt.Sprintf("%04x pc=%04x", a, b.PC())
				seen[k]++
				if seen[k] <= 3 {
					fmt.Printf("f%d %s v=%02x\n", *frame, k, v)
				}
			}
		}
	}
}

// tracePC logs entries to the PCs in $TRACE with A, B, X and the return
// address on the stack.
func tracePC(b *board.Board, frame *int) {
	t := os.Getenv("TRACE")
	if t == "" {
		return
	}
	b.OnPC = map[uint16]func(){}
	cnt := map[string]int{}
	for _, f := range strings.Split(t, ",") {
		pc, _ := strconv.ParseUint(f, 16, 16)
		p := uint16(pc)
		b.OnPC[p] = func() {
			c := b.CPU()
			ret := uint16(b.Peek(c.S))<<8 | uint16(b.Peek(c.S+1))
			k := fmt.Sprintf("%04x a=%02x b=%02x ret=%04x", p, c.A, c.B, ret)
			cnt[k]++
			if cnt[k] <= 4 {
				fmt.Printf("f%d %s x=%04x dp=%02x\n", *frame, k, c.X, c.DP)
			}
		}
	}
}
