// Package stats keeps the Jackal+ statistics and draws them in the side
// panels. It only watches the game (its RAM and which of its own routines
// run); it never changes how the game plays.
//
// Scores go through a queue: an enemy destroyed by a player queues its award
// at $E11C (B = the award's index in the points table at $F0EA), and the
// other awards (bonus targets, the prisoners' thanks) are queued elsewhere.
// A jeep that is destroyed runs $5486 with X = the jeep.
package stats

import (
	"encoding/json"
	"os"

	"github.com/darkuni/jackal-arcade-recomp/internal/board"
)

// RAM and code the tracker reads.
const (
	ramPlaying = 0x1254 // non-zero through a credited game (0 in the demo)
	ramScore1  = 0x1338 // 4 BCD bytes, highest first
	ramScore2  = 0x133c
	ramVarPts  = 0x134d // award 0 is a variable amount: 3 BCD bytes here
	ramJeeps1  = 0x1478 // jeeps left (after the one in play)
	ramJeeps2  = 0x14b8
	ramPOW1    = 0x0afc // prisoners on board player 1's jeep
	ramPOW2    = 0x0b74
	jeep1      = 0x0ae0

	pcKill      = 0xe11e // JSR to queue an enemy's award (B = index)
	pcQueue     = 0xcd42 // queue a command (A = 4: award, B = index)
	pcJeepLost  = 0x5486
	pcGameStart = 0xc493 // just after $1254 is set: a credited game begins
	retKillPath = 0xe121
)

// points is the table at $F0EA (index 0 reads ramVarPts).
var points = [...]int{0, 10, 20, 50, 100, 200, 400, 800, 1000, 2000, 4000, 5000, 6000, 7000, 8000, 10000, 20000, 30000}

// Counts are one set of totals (this game, or all games).
type Counts struct {
	Games     int
	Kills     int
	KillPts   int
	BestKill  int
	Bonuses   int
	BonusPts  int
	POWs      int // prisoners picked up
	MostPOWs  int // most on board at once
	Deaths    int
	BestKills int
	BestScore int
}

// Tracker follows the game.
type Tracker struct {
	Game, Life Counts
	Active     bool
	Dirty      bool
	JeepKills  int // since the jeep came on (player 1's, or the last to score)
	BestBonus  int // the biggest bonus award this game

	b      *board.Board
	pow    [2]byte
	inPlay bool
}

func New() *Tracker { return &Tracker{} }

func bcd(v byte) (int, bool) {
	if v&15 > 9 || v>>4 > 9 {
		return 0, false
	}
	return int(v>>4)*10 + int(v&15), true
}

func (t *Tracker) bcdAt(a uint16, n int) int {
	s := 0
	for i := 0; i < n; i++ {
		d, ok := bcd(t.b.Peek(a + uint16(i)))
		if !ok {
			return 0
		}
		s = s*100 + d
	}
	return s
}

// Score is the higher of the two players' scores.
func (t *Tracker) Score() int {
	return max(t.bcdAt(ramScore1, 4), t.bcdAt(ramScore2, 4))
}

// Jeeps is player 1's jeeps left, the one in play included.
func (t *Tracker) Jeeps() int { return int(t.b.Peek(ramJeeps1)) + 1 }

// POWs is the prisoners on board player 1's jeep.
func (t *Tracker) POWs() int { return int(t.b.Peek(ramPOW1)) }

// Attach starts watching the board.
func (t *Tracker) Attach(b *board.Board) {
	t.b = b
	if b.OnPC == nil {
		b.OnPC = map[uint16]func(){}
	}
	b.OnPC[pcKill] = t.onKill
	b.OnPC[pcQueue] = t.onQueue
	b.OnPC[pcJeepLost] = t.onJeepLost
	b.OnPC[pcGameStart] = t.onGameStart
}

func (t *Tracker) onGameStart() {
	if t.inPlay {
		return
	}
	t.inPlay = true
	t.Game = Counts{}
	t.JeepKills, t.BestBonus = 0, 0
	t.pow = [2]byte{}
	t.both(func(c *Counts) { c.Games++ })
}

func (t *Tracker) both(f func(c *Counts)) {
	f(&t.Game)
	f(&t.Life)
	t.Dirty = true
}

func (t *Tracker) award(idx byte) int {
	if int(idx) >= len(points) {
		return 0
	}
	if idx == 0 {
		return t.bcdAt(ramVarPts, 3)
	}
	return points[idx]
}

func (t *Tracker) onKill() {
	if !t.inPlay {
		return
	}
	pts := t.award(t.b.CPU().B)
	t.JeepKills++
	t.both(func(c *Counts) {
		c.Kills++
		c.KillPts += pts
		c.BestKill = max(c.BestKill, pts)
	})
}

// onQueue sees every award queued; the enemy kills are counted at pcKill,
// the rest are bonuses.
func (t *Tracker) onQueue() {
	c := t.b.CPU()
	if !t.inPlay || c.A != 4 {
		return
	}
	ret := uint16(t.b.Peek(c.S))<<8 | uint16(t.b.Peek(c.S+1))
	if ret == retKillPath {
		return
	}
	pts := t.award(c.B)
	t.BestBonus = max(t.BestBonus, pts)
	t.both(func(c *Counts) { c.Bonuses++; c.BonusPts += pts })
}

func (t *Tracker) onJeepLost() {
	c := t.b.CPU()
	// $5481 DEC 22,X / BNE: we are here only when the jeep is destroyed
	if !t.inPlay || t.b.Bank() != 0 {
		return
	}
	if c.X == jeep1 {
		t.JeepKills = 0
	}
	t.both(func(c *Counts) { c.Deaths++ })
}

// Frame is called once per emulated frame.
func (t *Tracker) Frame() {
	if t.b == nil {
		return
	}
	if t.b.Peek(ramPlaying) == 0 {
		t.inPlay = false // game over
	}
	t.Active = t.inPlay
	if !t.inPlay {
		return
	}
	for i, a := range []uint16{ramPOW1, ramPOW2} {
		v := t.b.Peek(a)
		if v > t.pow[i] && v < 20 {
			n := int(v - t.pow[i])
			t.both(func(c *Counts) {
				c.POWs += n
				c.MostPOWs = max(c.MostPOWs, int(v))
			})
		}
		t.pow[i] = v
	}
	sc := t.Score()
	for _, c := range []*Counts{&t.Game, &t.Life} {
		if sc > c.BestScore {
			c.BestScore = sc
			t.Dirty = true
		}
		if t.Game.Kills > c.BestKills {
			c.BestKills = t.Game.Kills
			t.Dirty = true
		}
	}
}

// Total is the all-time counts.
func (t *Tracker) Total() Counts { return t.Life }

type saved struct{ Life Counts }

// Save writes the all-time counts.
func (t *Tracker) Save(file string) error {
	d, err := json.MarshalIndent(saved{t.Life}, "", " ")
	if err != nil {
		return err
	}
	t.Dirty = false
	return os.WriteFile(file, d, 0o644)
}

// Load reads the all-time counts.
func (t *Tracker) Load(file string) {
	d, err := os.ReadFile(file)
	if err != nil {
		return
	}
	var s saved
	if json.Unmarshal(d, &s) == nil {
		t.Life = s.Life
	}
}
