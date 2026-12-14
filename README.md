# Jackal+ - widescreen native port

Konami's 1986 Jackal as a native Go + Ebitengine program, re-laid-out for 16:9 with the read-outs in the side bars,
side-panel statistics, achievements, saved high scores and the PCB's DIP switches on screen.

![Jackal+ in widescreen, with the stats panels](docs/screenshot.png)

## How it works (honest version)

This is **not** a routine-by-routine rewrite. It is a native Go port of Konami's GX631 board, following MAME's
`jackal` driver:

- two 6809Es at 1.536 MHz sharing 8K of RAM;
- the two 005885 graphics chips run in parallel: their 4-bit tilemaps merge into one 8-bit layer, plus both chips'
  sprites;
- the 007327 palette;
- a YM2151 FM synthesizer, a Go port of the OPM parts of MAME's ymfm.

The original ROMs run unmodified on top of it. The ROMs are never included and are loaded at runtime.

## Files you need

**jackal.zip** - your own copy of the MAME `jackal` set (World, 8-way joystick). Put it next to the program, in a
`roms` folder, the working directory or your home folder, or drag it onto the exe. Files are matched by CRC.

## Controls

| Key | Action |
| --- | --- |
| Arrows / WASD | Drive (8-way) |
| Z / Space / Left Ctrl | Machine gun |
| X / Left Alt / Left Shift | Grenades / missiles |
| 5 / 6 | Coin |
| 1 / 2 | Start |
| L | Widescreen / original upright |
| P | Panels on / off |
| Tab | DIP switches |
| F1 | Service |
| F3 | Reset |
| F11 | Full screen |
| Esc | Quit |

**Gamepad:**

| Button | Action |
| --- | --- |
| D-pad / left stick | Drive |
| A | Machine gun |
| B | Grenades / missiles |
| Select | Coin |
| Start | 1 player |
| X or Y | 2 players |
| Right bumper | Change view |
| Left bumper | Panels |
| Left stick click | DIP switches |
| Right stick click | Reset |
| Hold Select + Start | Quit |

## Widescreen and the Plus panels

The upright picture (224x240) sits whole in the middle of a 428x240 canvas. The game draws its read-outs with
sprites: the scores and the prisoner and jeep counts. In the widescreen view those move into the side bars, and the
play field keeps every pixel. Pop-ups in the play field, such as "1000" and "HELP!", stay where they are.

The panels show:

- **This game:** enemies destroyed, the points they were worth, the best single kill, prisoners picked up, the most
  on board at once, bonuses, jeeps lost.
- **This jeep:** kills, prisoners on board and jeeps left.
- **All time:** games, best score, enemies, best in a game, best kill, prisoners, most on board, bonuses, jeeps
  lost. Saved in `stats.json`.

The counts come from the game's own score queue and the routines that feed it.

## Achievements

Ten MonroeWorld achievements:

- destroy an enemy, 50 in a game and 150 in a game;
- pick up a prisoner, carry 8 at once, and pick up 30 in a game;
- earn an award of 1,000 or more;
- 10,000 points without losing a jeep;
- 30,000 and 100,000 points.

They count with 3 lives and Normal or easier difficulty. Progress is shared with MonroeWorld's Arcade++.

## High scores

The high score table is kept between sessions (MAME's hiscore.dat entry), in the same place Arcade++ keeps it.

## Building

```
go build ./cmd/jackal
```

Windows builds need no C compiler. Linux needs `libgl1-mesa-dev xorg-dev libasound2-dev`.

Development tools:

- `cmd/explore` - headless play, frames, RAM dumps, write and call logs.
- `cmd/upshot` - PNGs; `WIDE=1` for the widescreen layout.
- `cmd/dis` - a 6809 disassembly of the main program.
