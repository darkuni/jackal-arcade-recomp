// Package board is a native port of Konami's GX631 board (MAME "jackal"
// driver): two 6809Es at 1.536 MHz sharing 8K of RAM, two 005885 graphics
// chips run in parallel (their 4-bit tilemaps merged into one 8-bit one),
// the 007327 palette and a YM2151.
package board

import (
	"image/color"

	"github.com/darkuni/jackal-arcade-recomp/internal/assets"
	"github.com/darkuni/jackal-arcade-recomp/internal/m6809"
	"github.com/darkuni/jackal-arcade-recomp/internal/ym2151"
)

const (
	CPUClock   = 1536000 // 18.432 MHz / 12, both CPUs
	YMClock    = 3579545
	Lines      = 256
	LineCycles = CPUClock / 60 / Lines // 100
	VBlankLine = 240

	// visible picture: MAME visarea 8..247 x 16..239 of a 256x256 bitmap
	X0, Y0 = 8, 16
	W, H   = 240, 224

	SampleRate = 48000
)

// Player inputs (IN1 / IN2), active low.
const (
	Left   = 0x01
	Right  = 0x02
	Up     = 0x04
	Down   = 0x08
	Shoot  = 0x10 // machine gun
	Launch = 0x20 // grenades / missiles
)

// IN0 (system), active low.
const (
	Coin1   = 0x01
	Coin2   = 0x02
	Service = 0x04
	Start1  = 0x08
	Start2  = 0x10
)

// The game draws its read-outs (scores, rescued prisoners, jeeps left) with
// the last sprites of the first list, from this slot on.
const HUDSlot = 57

// hudSpot reports whether a read-out sprite at (x, y) is one of the fixed
// read-outs (the score lines, and the prisoner and jeep counts), not a
// pop-up in the play field such as "1000" or "HELP!".
func hudSpot(x, y int) bool {
	switch x {
	case 8, 16:
		return true
	case 24, 32, 224, 232:
		return y >= 200 || y < 40
	}
	return false
}

// NoPixel marks an empty HUD pixel.
const NoPixel = 0xffff

// Board is the whole machine.
type Board struct {
	main, slave m6809.CPU
	rom         []byte
	slaveROM    []byte
	gfx         []byte
	prom        []byte

	ctrl      [4]byte
	shared    [0x2000]byte // $0060-$1FFF main, $6060-$7FFF slave
	slaveRAM  [0x60]byte
	scrollRAM [2][0x40]byte
	videoRAM  [2][0x1000]byte
	spriteRAM [2][0x1000]byte
	palRAM    [0x400]byte

	bankSel   byte // the $001C latch
	irqEnable bool
	flip      bool

	ym      *ym2151.Chip
	samples []float32
	ymFrac  float64

	// Inputs (active low) and DIP switches.
	IN0, IN1, IN2 byte
	DSW1, DSW2    byte
	DSW3          byte // bank 3's four switches: bits 5-7 read in IN0, bit 4 as IN1 bit 7

	Frame [W * H]uint16 // palette entries (0-511)

	// HideHUD draws the read-outs (the sprites from HUDSlot on) into HUD
	// instead of Frame, NoPixel where there are none.
	HideHUD bool
	HUD     [W * H]uint16
	hudBM   [256 * 256]uint16
	pal     [512]color.RGBA

	OnPC    map[uint16]func()
	OnWrite func(a uint16, v byte)
}

// Default DIP switches: 1 coin 1 credit, 3 lives, 30K/150K, normal,
// demo sounds on; bank 3: screen not flipped, upright, stereo.
const (
	DefaultDSW1 = 0xff
	DefaultDSW2 = 0x5e
	DefaultDSW3 = 0x30 // bits 5-7: IN0 bits 5-7 (flip off, upright, stereo); bit 4: IN1 bit 7 (unused, off)
)

// New builds a board around a ROM set.
func New(r *assets.ROMs) *Board {
	b := &Board{rom: r.Main, slaveROM: r.Slave, gfx: r.GFX, prom: r.PROM,
		IN0: 0xff, IN1: 0xff, IN2: 0xff, DSW1: DefaultDSW1, DSW2: DefaultDSW2, DSW3: DefaultDSW3}
	b.main.Bus = mainBus{b}
	b.slave.Bus = slaveBus{b}
	b.main.IRQAck = func() { b.main.IRQ = false }
	b.ym = ym2151.New(YMClock, SampleRate)
	b.ym.Gain = 0.75 // MAME mixes it at 0.5 a side; a little louder here
	b.Reset()
	return b
}

// Reset is the reset button.
func (b *Board) Reset() {
	b.irqEnable = false
	b.bankSel = 0
	b.ym.Reset()
	b.main.IRQ = false
	b.main.Reset()
	b.slave.Reset()
}

// ---- main CPU ----

type mainBus struct{ b *Board }

func (m mainBus) Read(a uint16) byte { return m.b.mainRead(a) }
func (m mainBus) Write(a uint16, v byte) {
	m.b.mainWrite(a, v)
}

func (b *Board) mainRead(a uint16) byte {
	switch {
	case a >= 0xc000:
		return b.rom[a-0xc000]
	case a >= 0x4000:
		return b.rom[0x4000+int(b.bankSel>>5&1)*0x8000+int(a-0x4000)]
	case a >= 0x3000:
		return b.spriteRAM[b.bankSel>>3&1][a-0x3000]
	case a >= 0x2000:
		return b.videoRAM[b.bankSel>>4&1][a-0x2000]
	case a >= 0x60:
		return b.shared[a]
	case a >= 0x20:
		return b.scrollRAM[b.bankSel>>4&1][a-0x20]
	}
	switch a {
	case 0, 1, 2, 3:
		return b.ctrl[a]
	case 0x10:
		return b.DSW1
	case 0x11:
		return b.IN1&0x7f | b.DSW3&0x10<<3
	case 0x12:
		return b.IN2
	case 0x13:
		return b.IN0&0x1f | b.DSW3&0xe0
	case 0x14, 0x15:
		return 0xfe // rotary inputs: the 8-way set has none
	case 0x18:
		return b.DSW2
	}
	return 0
}

func (b *Board) mainWrite(a uint16, v byte) {
	if b.OnWrite != nil {
		b.OnWrite(a, v)
	}
	switch {
	case a >= 0x4000:
	case a >= 0x3000:
		b.spriteRAM[b.bankSel>>3&1][a-0x3000] = v
	case a >= 0x2000:
		b.videoRAM[b.bankSel>>4&1][a-0x2000] = v
	case a >= 0x60:
		b.shared[a] = v
	case a >= 0x20:
		b.scrollRAM[b.bankSel>>4&1][a-0x20] = v
	case a < 4:
		b.ctrl[a] = v
	case a == 4:
		b.irqEnable = v&2 != 0
		b.flip = v&8 != 0
	case a == 0x1c:
		b.bankSel = v
	}
}

// ---- slave (graphics / sound) CPU ----

type slaveBus struct{ b *Board }

func (s slaveBus) Read(a uint16) byte {
	b := s.b
	switch {
	case a >= 0x8000:
		return b.slaveROM[a-0x8000]
	case a >= 0x6060:
		return b.shared[a-0x6000]
	case a >= 0x6000:
		return b.slaveRAM[a-0x6000]
	case a >= 0x4000 && a < 0x4400:
		return b.palRAM[a-0x4000]
	case a == 0x2000 || a == 0x2001:
		return b.ym.Read(int(a & 1))
	}
	return 0
}

func (s slaveBus) Write(a uint16, v byte) {
	b := s.b
	switch {
	case a >= 0x8000:
	case a >= 0x6060:
		b.shared[a-0x6000] = v
	case a >= 0x6000:
		b.slaveRAM[a-0x6000] = v
	case a >= 0x4000 && a < 0x4400:
		b.palRAM[a-0x4000] = v
	case a == 0x2000 || a == 0x2001:
		b.ym.Write(int(a&1), v)
	}
}

// ---- running ----

// RunFrame runs one frame: both CPUs line by line, the interrupts at the
// start of vertical blank, and the picture.
func (b *Board) RunFrame() {
	var md, sd int
	ymPerLine := float64(YMClock) / 60 / Lines
	for l := 0; l < Lines; l++ {
		if l == VBlankLine {
			b.render()
			if b.irqEnable {
				b.main.IRQ = true
				b.slave.SetNMI(true)
				b.slave.SetNMI(false)
			}
		}
		md += LineCycles
		for md > 0 {
			if b.OnPC != nil {
				if f := b.OnPC[b.main.PC]; f != nil {
					f()
				}
			}
			md -= b.main.Step()
		}
		sd += LineCycles
		for sd > 0 {
			sd -= b.slave.Step()
		}
		b.samples = b.ym.Run(ymPerLine, b.samples)
	}
}

// DrainSamples returns the stereo samples (interleaved) made since the last
// call.
func (b *Board) DrainSamples() []float32 {
	s := b.samples
	b.samples = nil
	return s
}

// ---- video ----

// Palette is the current colours of the 512 palette entries (xBGR 555).
func (b *Board) Palette() *[512]color.RGBA {
	for i := range b.pal {
		v := uint16(b.palRAM[2*i]) | uint16(b.palRAM[2*i+1])<<8
		c5 := func(x uint16) uint8 { x &= 31; return uint8(x<<3 | x>>2) }
		b.pal[i] = color.RGBA{c5(v), c5(v >> 5), c5(v >> 10), 255}
	}
	return &b.pal
}

func (b *Board) tilePixel(code, x, y int) byte {
	o := code*32 + y*4 + x>>1
	hi, lo := b.gfx[o], b.gfx[0x40000+o]
	if x&1 == 0 {
		return hi&0xf0 | lo>>4
	}
	return hi<<4 | lo&0x0f
}

func (b *Board) render() {
	var bm [256 * 256]uint16
	// background: 32x32 tiles, 8 bits a pixel, palette entries $100-$1FF
	vr := &b.videoRAM[0]
	sy, sx := int(b.ctrl[0]), int(b.ctrl[1])
	rows := b.ctrl[2]&0x0a == 0x0a
	cols := !rows && b.ctrl[2]&0x06 == 0x06
	for y := Y0; y < Y0+H; y++ {
		for x := X0; x < X0+W; x++ {
			var tx, ty int
			switch {
			case rows:
				ty = (y + sy) & 255
				tx = (x + int(b.scrollRAM[0][ty>>3])) & 255
			case cols:
				tx = (x + sx) & 255
				ty = (y + int(b.scrollRAM[0][tx>>3])) & 255
			default:
				tx, ty = (x+sx)&255, (y+sy)&255
			}
			idx := ty>>3*32 + tx>>3
			attr := int(vr[idx])
			code := int(vr[0x400+idx]) + (attr&0xc0)<<2 + (attr&0x30)<<6
			px, py := tx&7, ty&7
			if attr&0x10 != 0 {
				px = 7 - px
			}
			if attr&0x20 != 0 {
				py = 7 - py
			}
			bm[y*256+x] = 0x100 | uint16(b.tilePixel(code, px, py))
		}
	}
	bank := int(b.ctrl[3]>>3&1) * 0x800
	b.drawSprites(&bm, nil, b.spriteRAM[1][bank:], 0x0f5, 0x60000, 0x100, 0x10)
	var hud *[256 * 256]uint16
	if b.HideHUD {
		hud = &b.hudBM
		for i := range hud {
			hud[i] = NoPixel
		}
	}
	b.drawSprites(&bm, hud, b.spriteRAM[0][bank:], 0x500, 0x20000, 0x000, 0x00)
	for y := 0; y < H; y++ {
		copy(b.Frame[y*W:(y+1)*W], bm[(y+Y0)*256+X0:(y+Y0)*256+X0+W])
		if hud != nil {
			copy(b.HUD[y*W:(y+1)*W], hud[(y+Y0)*256+X0:(y+Y0)*256+X0+W])
		}
	}
}

// sprite draws one 16x16 (or 8x8 when small) sprite.
func (b *Board) sprite(bm *[256 * 256]uint16, base, code, colour int, small, fx, fy bool, sx, sy int, prom, or int) {
	size := 16
	if small {
		size = 8
	}
	for y := 0; y < size; y++ {
		yy := sy + y
		if yy < Y0 || yy >= Y0+H {
			continue
		}
		ry := y
		if fy {
			ry = size - 1 - y
		}
		for x := 0; x < size; x++ {
			xx := sx + x
			if xx < X0 || xx >= X0+W {
				continue
			}
			rx := x
			if fx {
				rx = size - 1 - x
			}
			var o int
			if small {
				o = base + code*32 + ry*4 + rx>>1
			} else {
				o = base + code*128 + (rx>>3)*32 + (ry>>3)*64 + (ry&7)*4 + (rx&7)>>1
			}
			v := b.gfx[o&0x7ffff]
			var p byte
			if rx&1 == 0 {
				p = v >> 4
			} else {
				p = v & 15
			}
			if p == 0 {
				continue
			}
			bm[yy*256+xx] = uint16(b.prom[prom+colour*16+int(p)]&15) | uint16(or)
		}
	}
}

func (b *Board) drawSprites(bm, hud *[256 * 256]uint16, sram []byte, length, base, prom, or int) {
	dst := bm
	for offs := 0; offs+4 < length && offs+4 < len(sram); offs += 5 {
		dst = bm
		if hud != nil && offs/5 >= HUDSlot && hudSpot(int(sram[offs+3]), int(sram[offs+2])) {
			dst = hud
		}
		sn1, sn2 := int(sram[offs]), int(sram[offs+1])
		sy, sx := int(sram[offs+2]), int(sram[offs+3])
		attr := int(sram[offs+4])
		fx, fy := attr&0x20 != 0, attr&0x40 != 0
		colour := sn2 >> 4
		if attr&1 != 0 {
			sx -= 256
		}
		if sy > 0xf0 {
			sy -= 256
		}
		spr := func(code, x, y int, small bool) {
			b.sprite(dst, base, code, colour, small, fx, fy, x, y, prom, or)
		}
		if attr&0x0c != 0 { // half-size sprites
			n := sn1*4 + (sn2&0x0c)>>2 + (sn2&3)<<10
			switch attr & 0x0c {
			case 0x0c:
				spr(n, sx, sy, true)
			case 0x08:
				sy += 8
				spr(n, sx, sy, true)
				spr(n-2, sx, sy-8, true)
			case 0x04:
				spr(n, sx, sy, true)
				spr(n+1, sx-8, sy, true)
			}
			continue
		}
		n := sn1 + (sn2&3)<<8
		if attr&0x10 != 0 { // 32x32
			l, r, t, d := sx, sx+16, sy, sy+16
			if fx {
				l, r = r, l
			}
			if fy {
				t, d = d, t
			}
			spr(n, l, t, false)
			spr(n+1, r, t, false)
			spr(n+2, l, d, false)
			spr(n+3, r, d, false)
			continue
		}
		spr(n, sx, sy, false)
	}
}

// Peek reads main CPU memory without side effects.
func (b *Board) Peek(a uint16) byte {
	if a < 0x20 {
		return 0
	}
	return b.mainRead(a)
}

// CPU exposes the main CPU (research tools).
func (b *Board) CPU() *m6809.CPU { return &b.main }

// PC is the main CPU's program counter.
func (b *Board) PC() uint16 { return b.main.PC }

// VideoState is a debug view of the video registers.
func (b *Board) VideoState() ([4]byte, [0x40]byte) { return b.ctrl, b.scrollRAM[0] }

// SpriteList is a debug view of the bank 1 sprite list: index, x, y, attr.
func (b *Board) SpriteList() [][5]int {
	bank := int(b.ctrl[3]>>3&1) * 0x800
	s := b.spriteRAM[0][bank:]
	var out [][5]int
	for o := 0; o+4 < 0x500; o += 5 {
		if s[o+2] == 0 && s[o+3] == 0 {
			continue
		}
		out = append(out, [5]int{o / 5, int(s[o+3]), int(s[o+2]), int(s[o+4]), int(s[o])})
	}
	return out
}

// Bank is the main CPU's ROM bank at $4000-$BFFF (0 or 1).
func (b *Board) Bank() int { return int(b.bankSel >> 5 & 1) }

// Shared is the RAM the two CPUs share, indexed by main CPU address (the
// slave sees it at $6000 higher). The high score table lives here.
func (b *Board) Shared() []byte { return b.shared[:] }
