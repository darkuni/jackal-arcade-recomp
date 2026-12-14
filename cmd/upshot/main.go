// Command upshot runs Jackal headless and saves pictures (coin at 600,
// start at 700, then random driving and firing). WIDE=1 saves the
// widescreen layout with the panels.
//
//	upshot <roms> <outprefix> frame ...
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
	"github.com/darkuni/jackal-arcade-recomp/internal/stats"
	"github.com/darkuni/jackal-arcade-recomp/internal/video"
)

func main() {
	roms, err := assets.Load(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	b := board.New(roms)
	wide := os.Getenv("WIDE") != ""
	b.HideHUD = wide
	tr := stats.New()
	tr.Attach(b)
	land := image.NewRGBA(image.Rect(0, 0, video.LandW, video.LandH))
	up := image.NewRGBA(image.Rect(0, 0, video.ScreenW, video.ScreenH))
	hud := image.NewRGBA(image.Rect(0, 0, video.ScreenW, video.ScreenH))
	want := map[int]bool{}
	last := 0
	for _, a := range os.Args[3:] {
		n, _ := strconv.Atoi(a)
		want[n] = true
		last = max(last, n)
	}
	for f := 0; f <= last; f++ {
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
		tr.Frame()
		if want[f] {
			pal := b.Palette()
			video.Upright(up, b.Frame[:], pal)
			o, _ := os.Create(fmt.Sprintf("%s%05d.png", os.Args[2], f))
			if wide {
				video.Upright(hud, b.HUD[:], pal)
				video.Landscape(land, up, hud)
				stats.DrawPanels(land, tr)
				png.Encode(o, land)
			} else {
				png.Encode(o, up)
			}
			o.Close()
		}
	}
}
