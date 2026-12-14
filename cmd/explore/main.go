// Command explore runs Jackal headless for research: it saves the raw
// (landscape) frame and a RAM dump at the frames asked for, and logs main
// CPU writes ($WATCH, hex addresses or ranges) and routine calls ($TRACE).
//
//	explore <roms> <outprefix> frame ...
package main

import (
	"fmt"
	"image"
	"image/png"
	"log"
	"os"
	"strconv"

	"github.com/darkuni/jackal-arcade-recomp/internal/assets"
	"github.com/darkuni/jackal-arcade-recomp/internal/board"
)

func main() {
	roms, err := assets.Load(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	b := board.New(roms)
	b.HideHUD = os.Getenv("HUD") != ""
	want := map[int]bool{}
	last := 0
	for _, a := range os.Args[3:] {
		n, _ := strconv.Atoi(a)
		want[n] = true
		last = max(last, n)
	}
	img := image.NewRGBA(image.Rect(0, 0, board.W, board.H))
	ns := 0
	f := 0
	watchWrites(b, &f)
	tracePC(b, &f)
	for f = 0; f <= last; f++ {
		b.IN0, b.IN1, b.IN2 = 0xff, 0xff, 0xff
		if f >= 600 && f < 606 {
			b.IN0 &^= board.Coin1
		}
		if f >= 700 && f < 706 {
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
		ns += len(b.DrainSamples())
		if want[f] {
			pal := b.Palette()
			for i, v := range b.Frame {
				if b.HideHUD && b.HUD[i] != board.NoPixel {
					v = b.HUD[i]
					img.Set(i%board.W, i/board.W, pal[v])
					continue
				} else if b.HideHUD && os.Getenv("HUD") == "only" {
					img.Set(i%board.W, i/board.W, image.Black)
					continue
				}
				img.Set(i%board.W, i/board.W, pal[v])
			}
			o, _ := os.Create(fmt.Sprintf("%s%05d.png", os.Args[2], f))
			png.Encode(o, img)
			o.Close()
			if os.Getenv("SPR") != "" {
				for _, e := range b.SpriteList() {
					fmt.Println(e)
				}
			}
			dumpRAM(b, fmt.Sprintf("%s%05d.ram", os.Args[2], f))
			c, s := b.VideoState()
			fmt.Println(f, "pc", fmt.Sprintf("%04x", b.PC()), "samples", ns, fmt.Sprintf("ctrl % x scroll % x", c, s[:32]))
		}
	}
}
