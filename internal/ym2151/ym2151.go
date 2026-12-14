// Package ym2151 is the Yamaha YM2151 (OPM) FM synthesizer: eight 4-operator
// channels, LFO, noise and the two timers. It is a Go port of the OPM parts
// of MAME's ymfm (BSD-3-Clause, Aaron Giles).
//
// The chip makes one stereo sample every 64 input clocks (55.9 kHz from a
// 3.579545 MHz clock); Render resamples to the output rate.
package ym2151

const (
	egAttack = iota + 1
	egDecay
	egSustain
	egRelease

	egQuiet = 0x380

	statusTimerA = 0x01
	statusTimerB = 0x02
)

type opCache struct {
	phaseStep  uint32 // dynamicStep when the LFO modulates pitch
	totalLevel uint32
	blockFreq  uint32
	detune     int32
	multiple   uint32
	egSustain  uint32
	egRate     [6]uint32
}

const dynamicStep = 1

type operator struct {
	off       uint32 // register offset (0-31)
	ch        uint32
	phase     uint32
	att       uint32 // envelope attenuation, 10 bits
	state     int
	keyState  uint32
	keyonLive uint32
	cache     opCache
}

type channel struct {
	n          uint32
	feedback   [2]int32
	feedbackIn int32
	op         [4]*operator // M1, C1, M2, C2
}

// Chip is one YM2151.
type Chip struct {
	regs     [0x100]byte
	addr     byte
	ops      [32]operator
	chans    [8]channel
	envCount uint32
	modified bool
	prepN    int

	lfoCounter uint32
	lfoAM      uint32
	noiseLFSR  uint32
	noiseCount uint32
	noiseState uint32
	lfoWave    [4][256]uint16
	wave       [1024]uint16

	status       byte
	timerCount   [2]int
	timerRunning [2]bool
	totalClocks  uint32
	clock        float64 // input clock
	outRate      float64
	frac, pos    float64
	sum          [2]int32
	n            int32
	PortWrite    func(v byte) // CT1/CT2 output pins (register $1B bits 6-7)
	IRQ          func(level bool)
	Gain         float32 // output level (1: full scale is the chip's)
	irqState     bool
}

func bit(v uint32, n uint) uint32 { return v >> n & 1 }

// New makes a chip on the given input clock producing samples at outRate.
func New(clock, outRate float64) *Chip {
	c := &Chip{clock: clock, outRate: outRate, noiseLFSR: 1, Gain: 1}
	for i := range c.wave {
		c.wave[i] = uint16(absSinAtt(uint32(i)) | bit(uint32(i), 9)<<15)
	}
	for i := 0; i < 256; i++ {
		am := uint32(i ^ 0xff)
		pm := uint32(i)
		c.lfoWave[0][i] = uint16(am | pm<<8)
		if bit(uint32(i), 7) != 0 {
			am = 0
		} else {
			am = 0xff
		}
		pm = am ^ 0x80
		c.lfoWave[1][i] = uint16(am | pm<<8&0xff00)
		if bit(uint32(i), 7) != 0 {
			am = uint32(i<<1) & 0xff
		} else {
			am = uint32((i^0xff)<<1) & 0xff
		}
		if bit(uint32(i), 6) != 0 {
			pm = am
		} else {
			pm = ^am & 0xff
		}
		c.lfoWave[2][i] = uint16(am | pm<<8)
	}
	for ch := uint32(0); ch < 8; ch++ {
		c.chans[ch].n = ch
		for k, o := range [4]uint32{ch, ch + 16, ch + 8, ch + 24} {
			c.ops[o].off = o
			c.ops[o].ch = ch
			c.chans[ch].op[k] = &c.ops[o]
		}
	}
	c.Reset()
	return c
}

// Reset clears the chip.
func (c *Chip) Reset() {
	c.regs = [0x100]byte{}
	for i := 0x20; i < 0x28; i++ {
		c.regs[i] = 0xc0
	}
	c.status = 0
	c.timerRunning = [2]bool{}
	for i := range c.ops {
		o := &c.ops[i]
		o.phase, o.att, o.state, o.keyState, o.keyonLive = 0, 0x3ff, egRelease, 0, 0
	}
	for i := range c.chans {
		c.chans[i].feedback = [2]int32{}
		c.chans[i].feedbackIn = 0
	}
	c.modified = true
}

func absSinAtt(in uint32) uint32 {
	if bit(in, 8) != 0 {
		in = ^in
	}
	return uint32(sinTable[in&0xff])
}

func attToVolume(in uint32) uint32 {
	sh := in >> 8
	if sh > 31 {
		return 0
	}
	return uint32(powerTable[in&0xff]) >> sh
}

func attIncrement(rate, idx uint32) uint32 { return incrementTable[rate] >> (4 * idx) & 15 }

func detuneAdj(detune, keycode uint32) int32 {
	r := int32(detuneTable[keycode*4+detune&3])
	if bit(detune, 2) != 0 {
		return -r
	}
	return r
}

func keyCodeToPhaseStep(blockFreq uint32, delta int32) uint32 {
	block := blockFreq >> 10 & 7
	adj := (blockFreq >> 6 & 15) - (blockFreq >> 8 & 3)
	eff := int32(adj<<6|blockFreq&0x3f) + delta
	if uint32(eff) >= 768 {
		if eff < 0 {
			eff += 768
			if block == 0 {
				return phaseStepTable[0] >> 7
			}
			block--
		} else {
			eff -= 768
			if eff >= 768 {
				block++
				eff -= 768
			}
			if block >= 7 {
				return phaseStepTable[767]
			}
			block++
		}
	}
	return phaseStepTable[eff] >> (block ^ 7)
}

func effRate(raw, ksr uint32) uint32 {
	if raw == 0 {
		return 0
	}
	return min(raw+ksr, 63)
}

// register fields
func (c *Chip) r(a uint32) uint32 { return uint32(c.regs[a]) }

func (c *Chip) lfoPMDepth() uint32        { return c.r(0x1a) & 0x7f }
func (c *Chip) lfoAMDepth() uint32        { return c.r(0x19) & 0x7f }
func (c *Chip) noiseEnable() bool         { return c.regs[0x0f]&0x80 != 0 }
func (c *Chip) chPMSens(ch uint32) uint32 { return c.r(0x38+ch) >> 4 & 7 }
func (c *Chip) chAMSens(ch uint32) uint32 { return c.r(0x38+ch) & 3 }
func (c *Chip) chBlockFreq(ch uint32) uint32 {
	return (c.r(0x28+ch)&0x7f)<<6 | c.r(0x30+ch)>>2&0x3f
}

// Write writes the address (offset 0) or data (offset 1) port.
func (c *Chip) Write(offset int, v byte) {
	if offset&1 == 0 {
		c.addr = v
		return
	}
	c.writeReg(c.addr, v)
}

// Read returns the status (timer flags); the chip is never busy here.
func (c *Chip) Read(offset int) byte {
	if offset&1 == 1 {
		return c.status
	}
	return 0xff
}

func (c *Chip) writeReg(a, v byte) {
	if a == 0x14 {
		c.regs[0x14] = v
		mask := byte(0)
		if v&0x20 != 0 {
			mask |= statusTimerB
		}
		if v&0x10 != 0 {
			mask |= statusTimerA
		}
		c.status &^= mask
		c.updateTimer(1, v&2 != 0)
		c.updateTimer(0, v&1 != 0)
		c.checkIRQ()
		return
	}
	c.modified = true
	switch {
	case a == 0x19:
		c.regs[0x19+uint32(v>>7)] = v
	case a != 0x1a:
		c.regs[a] = v
	}
	if a == 0x08 {
		ch := c.chans[v&7]
		mask := uint32(v >> 3 & 15)
		for k, o := range ch.op {
			o.keyonLive = mask >> k & 1
		}
	}
	if a == 0x1b && c.PortWrite != nil {
		c.PortWrite(v >> 6)
	}
}

func (c *Chip) timerPeriod(t int) int {
	if t == 0 {
		return 1024 - int(c.r(0x10)<<2|c.r(0x11)&3)
	}
	return 16 * (256 - int(c.r(0x12)))
}

func (c *Chip) updateTimer(t int, enable bool) {
	if enable && !c.timerRunning[t] {
		c.timerCount[t] = c.timerPeriod(t)
		c.timerRunning[t] = true
	} else if !enable {
		c.timerRunning[t] = false
	}
}

func (c *Chip) checkIRQ() {
	on := c.status&(statusTimerA|statusTimerB) != 0
	if on != c.irqState {
		c.irqState = on
		if c.IRQ != nil {
			c.IRQ(on)
		}
	}
}

func (c *Chip) clockTimers() {
	for t := 0; t < 2; t++ {
		if !c.timerRunning[t] {
			continue
		}
		c.timerCount[t]--
		if c.timerCount[t] <= 0 {
			if t == 0 && c.regs[0x14]&4 != 0 {
				c.status |= statusTimerA
			}
			if t == 1 && c.regs[0x14]&8 != 0 {
				c.status |= statusTimerB
			}
			c.timerCount[t] += c.timerPeriod(t)
			c.checkIRQ()
		}
	}
}

// ---- operators ----

func (c *Chip) cacheOp(o *operator) {
	ch, off := o.ch, o.off
	k := &o.cache
	k.blockFreq = c.chBlockFreq(ch)
	keycode := k.blockFreq >> 8 & 0x1f
	k.detune = detuneAdj(c.r(0x40+off)>>4&7, keycode)
	k.multiple = (c.r(0x40+off) & 15) * 2
	if k.multiple == 0 {
		k.multiple = 1
	}
	if c.lfoPMDepth() == 0 || c.chPMSens(ch) == 0 {
		k.phaseStep = c.phaseStep(o, 0)
	} else {
		k.phaseStep = dynamicStep
	}
	k.totalLevel = (c.r(0x60+off) & 0x7f) << 3
	sl := c.r(0xe0+off) >> 4
	sl |= (sl + 1) & 0x10
	k.egSustain = sl << 5
	ksr := keycode >> (c.r(0x80+off)>>6 ^ 3)
	k.egRate[egAttack] = effRate((c.r(0x80+off)&0x1f)*2, ksr)
	k.egRate[egDecay] = effRate((c.r(0xa0+off)&0x1f)*2, ksr)
	k.egRate[egSustain] = effRate((c.r(0xc0+off)&0x1f)*2, ksr)
	k.egRate[egRelease] = effRate((c.r(0xe0+off)&15)*4+2, ksr)
}

var detune2 = [4]int32{0, (600*64 + 50) / 100, (781*64 + 50) / 100, (950*64 + 50) / 100}

func (c *Chip) phaseStep(o *operator, pm int32) uint32 {
	delta := detune2[c.r(0xc0+o.off)>>6]
	if s := c.chPMSens(o.ch); s != 0 {
		if s < 6 {
			delta += pm >> (6 - s)
		} else {
			delta += int32(uint32(pm) << (s - 5))
		}
	}
	step := keyCodeToPhaseStep(o.cache.blockFreq, delta)
	step = uint32(int32(step) + o.cache.detune)
	return step * o.cache.multiple >> 1
}

func (o *operator) startAttack() {
	if o.state == egAttack {
		return
	}
	o.state = egAttack
	o.phase = 0
	if o.cache.egRate[egAttack] >= 62 {
		o.att = 0
	}
}

func (o *operator) startRelease() {
	if o.state >= egRelease {
		return
	}
	o.state = egRelease
}

func (c *Chip) prepareOp(o *operator) {
	c.cacheOp(o)
	ks := uint32(0)
	if o.keyonLive != 0 {
		ks = 1
	}
	if ks != o.keyState {
		o.keyState = ks
		if ks != 0 {
			o.startAttack()
		} else {
			o.startRelease()
		}
	}
}

func (o *operator) clockEnvelope(cnt uint32) {
	if o.state == egAttack && o.att == 0 {
		o.state = egDecay
	}
	if o.state == egDecay && o.att >= o.cache.egSustain {
		o.state = egSustain
	}
	rate := o.cache.egRate[o.state]
	shift := rate >> 2
	cnt <<= shift
	if cnt&0x7ff != 0 {
		return
	}
	from := uint32(11)
	if shift > 11 {
		from = shift
	}
	inc := attIncrement(rate, cnt>>from&7)
	if o.state == egAttack {
		if rate < 62 {
			o.att += (^o.att * inc) >> 4
			o.att &= 0x3ff
		}
	} else {
		o.att += inc
		if o.att >= 0x400 {
			o.att = 0x3ff
		}
	}
}

func (c *Chip) envAtt(o *operator, am uint32) uint32 {
	r := o.att
	if c.r(0xa0+o.off)&0x80 != 0 {
		r += am
	}
	r += o.cache.totalLevel
	return min(r, 0x3ff)
}

func (c *Chip) volume(o *operator, phase, am uint32) int32 {
	if o.att > egQuiet {
		return 0
	}
	s := uint32(c.wave[phase&0x3ff])
	e := c.envAtt(o, am) << 2
	v := int32(attToVolume(s&0x7fff + e))
	if s&0x8000 != 0 {
		return -v
	}
	return v
}

func (c *Chip) noiseVolume(o *operator, am uint32) int32 {
	v := int32((c.envAtt(o, am) ^ 0x3ff) << 1)
	if c.noiseState&1 != 0 {
		return -v
	}
	return v
}

// ---- LFO and noise ----

func (c *Chip) clockNoiseLFO() int32 {
	freq := c.r(0x0f)&0x1f ^ 0x1f
	for i := 0; i < 2; i++ {
		c.noiseLFSR <<= 1
		c.noiseLFSR |= bit(c.noiseLFSR, 17) ^ bit(c.noiseLFSR, 14) ^ 1
		c.noiseCount++
		if c.noiseCount-1 >= freq {
			c.noiseCount = 0
			c.noiseState = bit(c.noiseLFSR, 17)
		}
	}
	rate := c.r(0x18)
	c.lfoCounter += (0x10 | rate&15) << (rate >> 4)
	if c.regs[0x01]&2 != 0 {
		c.lfoCounter = 0
	}
	lfo := c.lfoCounter >> 22 & 0xff
	n := c.noiseLFSR >> 17 & 0xff
	c.lfoWave[3][(lfo+1)&0xff] = uint16(n | n<<8)
	ampm := int32(c.lfoWave[c.r(0x1b)&3][lfo])
	c.lfoAM = uint32((ampm&0xff)*int32(c.lfoAMDepth())) >> 7
	return (int32(int8(ampm>>8)) * int32(c.lfoPMDepth())) >> 7
}

func (c *Chip) amOffset(ch uint32) uint32 {
	s := c.chAMSens(ch)
	if s == 0 {
		return 0
	}
	return c.lfoAM << (s - 1)
}

// ---- one sample ----

func clamp(v, lo, hi int32) int32 { return max(lo, min(v, hi)) }

var algorithms = [8]uint16{
	alg(1, 2, 3, 0, 0, 0), alg(0, 5, 3, 0, 0, 0), alg(0, 2, 6, 0, 0, 0), alg(1, 0, 7, 0, 0, 0),
	alg(1, 0, 3, 0, 1, 0), alg(1, 1, 1, 0, 1, 1), alg(1, 0, 0, 0, 1, 1), alg(0, 0, 0, 1, 1, 1),
}

func alg(op2in, op3in, op4in, op1out, op2out, op3out uint16) uint16 {
	return op2in | op3in<<1 | op4in<<4 | op1out<<7 | op2out<<8 | op3out<<9
}

func (c *Chip) sample() (l, r int32) {
	c.totalClocks++
	if c.modified || c.prepN >= 4096 {
		for i := range c.ops {
			c.prepareOp(&c.ops[i])
		}
		c.modified, c.prepN = false, 0
	}
	c.prepN++
	c.envCount++
	if c.envCount&3 == 3 {
		c.envCount++
	}
	pm := c.clockNoiseLFO()
	for i := range c.chans {
		ch := &c.chans[i]
		ch.feedback[0] = ch.feedback[1]
		ch.feedback[1] = ch.feedbackIn
		for _, o := range ch.op {
			if c.envCount&3 == 0 {
				o.clockEnvelope(c.envCount >> 2)
			}
			step := o.cache.phaseStep
			if step == dynamicStep {
				step = c.phaseStep(o, pm)
			}
			o.phase += step
		}
	}
	for i := range c.chans {
		ch := &c.chans[i]
		n := ch.n
		am := c.amOffset(n)
		var mod int32
		if fb := c.r(0x20+n) >> 3 & 7; fb != 0 {
			mod = (ch.feedback[0] + ch.feedback[1]) >> (10 - fb)
		}
		op1 := c.volume(ch.op[0], uint32(int32(ch.op[0].phase>>10)+mod), am)
		ch.feedbackIn = op1
		outs := c.regs[0x20+n] >> 6
		if outs == 0 {
			continue
		}
		a := uint32(algorithms[c.r(0x20+n)&7])
		var o [8]int32
		o[1] = op1
		o[2] = c.volume(ch.op[1], uint32(int32(ch.op[1].phase>>10)+(o[a&1]>>1)), am)
		o[5] = o[1] + o[2]
		o[3] = c.volume(ch.op[2], uint32(int32(ch.op[2].phase>>10)+(o[a>>1&7]>>1)), am)
		o[6] = o[1] + o[3]
		o[7] = o[2] + o[3]
		var res int32
		if c.noiseEnable() && n == 7 {
			res = c.noiseVolume(ch.op[3], am)
		} else {
			res = c.volume(ch.op[3], uint32(int32(ch.op[3].phase>>10)+(o[a>>4&7]>>1)), am)
		}
		if a>>7&1 != 0 {
			res = clamp(res+o[1], -32768, 32767)
		}
		if a>>8&1 != 0 {
			res = clamp(res+o[2], -32768, 32767)
		}
		if a>>9&1 != 0 {
			res = clamp(res+o[3], -32768, 32767)
		}
		if outs&1 != 0 {
			l += res
		}
		if outs&2 != 0 {
			r += res
		}
	}
	c.clockTimers()
	return roundtrip(l), roundtrip(r)
}

// roundtrip models the chip's floating-point DAC.
func roundtrip(v int32) int32 {
	if v < -32768 {
		return -32768
	}
	if v > 32767 {
		return 32767
	}
	scan := v ^ (v >> 31)
	exp := 7 - clz(uint32(scan)<<17)
	if exp < 1 {
		exp = 1
	}
	exp--
	return v &^ (1<<exp - 1)
}

func clz(v uint32) int {
	n := 0
	for i := 31; i >= 0 && v>>uint(i)&1 == 0; i-- {
		n++
	}
	return n
}

// Run advances the chip by the given number of input clocks, appending
// output-rate stereo samples (interleaved, -1 .. 1) to out. Each output
// sample is the average of the chip samples since the one before.
func (c *Chip) Run(clocks float64, out []float32) []float32 {
	ratio := c.outRate / (c.clock / 64)
	c.frac += clocks / 64
	for c.frac >= 1 {
		c.frac--
		l, r := c.sample()
		c.sum[0] += l
		c.sum[1] += r
		c.n++
		c.pos += ratio
		if c.pos >= 1 {
			c.pos--
			k := c.Gain / 32768 / float32(c.n)
			out = append(out, float32(c.sum[0])*k, float32(c.sum[1])*k)
			c.sum, c.n = [2]int32{}, 0
		}
	}
	return out
}
