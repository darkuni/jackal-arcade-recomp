// Package video turns the board's 240x224 frame into the pictures the player
// sees: the original upright (portrait) screen or the widescreen layout.
package video

import (
	"image"
	"image/color"
)

// Upright picture: the board's frame turned 90 degrees clockwise (MAME
// ROT90), 224 wide and 240 tall.
const (
	ScreenW = 224
	ScreenH = 240
	boardW  = 240
	boardH  = 224
)

// NoPixel marks an empty read-out pixel (board.NoPixel).
const NoPixel = 0xffff

// Upright converts a board frame (palette entries) into the upright
// picture. Pixels of NoPixel come out black.
func Upright(dst *image.RGBA, frame []uint16, pal *[512]color.RGBA) {
	for uy := 0; uy < ScreenH; uy++ {
		do := uy * dst.Stride
		for ux := 0; ux < ScreenW; ux++ {
			// upright (ux, uy) is board (x = uy, y = boardH-1-ux)
			v := frame[(boardH-1-ux)*boardW+uy]
			c := color.RGBA{0, 0, 0, 255}
			if v != NoPixel {
				c = pal[v&511]
			}
			dst.Pix[do], dst.Pix[do+1], dst.Pix[do+2], dst.Pix[do+3] = c.R, c.G, c.B, 255
			do += 4
		}
	}
}

// Widescreen layout: the whole 224x240 upright picture, without its
// read-outs, sits in the middle of a 428x240 (16:9) canvas; the read-outs
// move into the two 102 pixel side bars.
const (
	LandW  = 428
	LandH  = 240
	SideW  = 102
	FieldY = 0
	RightX = SideW + ScreenW

	LeftStatsY  = 48 // where the stats panels start
	RightStatsY = 62
)

type Rect struct{ X, Y, W, H int }

// Read-outs of the upright picture (drawn as sprites by the game).
var (
	HudP1     = Rect{0, 0, 64, 16}    // 1UP and its score
	HudHi     = Rect{68, 0, 88, 16}   // HI and the high score
	HudP2     = Rect{160, 0, 64, 16}  // 2UP and its score
	HudPOW1   = Rect{8, 16, 24, 16}   // player 1's prisoners on board
	HudJeeps1 = Rect{8, 216, 24, 16}  // player 1's jeeps left
	HudPOW2   = Rect{192, 16, 24, 16} // player 2's
	HudJeeps2 = Rect{192, 216, 24, 16}
)

// Blit copies src rectangle r to (dx, dy) in dst.
func Blit(dst, src *image.RGBA, r Rect, dx, dy int) {
	for y := 0; y < r.H; y++ {
		so := src.PixOffset(r.X, r.Y+y)
		do := dst.PixOffset(dx, dy+y)
		copy(dst.Pix[do:do+r.W*4], src.Pix[so:so+r.W*4])
	}
}

// Fill paints a rectangle.
func Fill(dst *image.RGBA, r Rect, c color.RGBA) {
	for y := r.Y; y < r.Y+r.H; y++ {
		o := dst.PixOffset(r.X, y)
		for x := 0; x < r.W; x++ {
			dst.Pix[o+4*x], dst.Pix[o+4*x+1], dst.Pix[o+4*x+2], dst.Pix[o+4*x+3] = c.R, c.G, c.B, c.A
		}
	}
}

var (
	black   = color.RGBA{0, 0, 0, 255}
	divider = color.RGBA{60, 50, 30, 255}
)

// Landscape builds the widescreen picture: up is the upright picture
// without the read-outs, hud the read-outs alone on black.
func Landscape(dst, up, hud *image.RGBA) {
	Fill(dst, Rect{0, 0, LandW, LandH}, black)
	Blit(dst, up, Rect{0, 0, ScreenW, ScreenH}, SideW, FieldY)
	Blit(dst, hud, HudP1, (SideW-HudP1.W)/2, 4)
	Blit(dst, hud, HudPOW1, 14, 26)
	Blit(dst, hud, HudJeeps1, SideW-14-HudJeeps1.W, 26)
	Blit(dst, hud, HudHi, RightX+1+(SideW-1-HudHi.W)/2, 4)
	Blit(dst, hud, HudP2, RightX+1+(SideW-1-HudP2.W)/2, 22)
	Blit(dst, hud, HudPOW2, RightX+15, 40)
	Blit(dst, hud, HudJeeps2, LandW-14-HudJeeps2.W, 40)
	for y := 0; y < LandH; y++ {
		dst.SetRGBA(SideW-1, y, divider)
		dst.SetRGBA(RightX, y, divider)
	}
}
