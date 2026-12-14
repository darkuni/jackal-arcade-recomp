// Package assets loads the Jackal ROM set (MAME "jackal", World 8-way
// joystick) from a zip file or a folder. Nothing of Konami's is bundled
// with the program.
package assets

import (
	"archive/zip"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ROMs holds every region the board needs.
type ROMs struct {
	Main  []byte // 0x14000: $C000-$FFFF fixed, then two 32K banks for $4000-$BFFF
	Slave []byte // 0x8000 graphics / sound CPU program, $8000-$FFFF
	GFX   []byte // 0x80000 the two 005885s' tiles and sprites (16-bit interleaved)
	PROM  []byte // 0x200 sprite colour lookup tables
}

type part struct {
	name   string
	region *[]byte
	offset int
	size   int
	crc    uint32
	alt    []string
	stride int // 2: ROM_LOAD16_BYTE, every other byte
}

// MissingError lists the ROM files that could not be found.
type MissingError struct{ Missing []string }

func (e *MissingError) Error() string {
	return "missing ROM files: " + strings.Join(e.Missing, ", ")
}

func (r *ROMs) parts() []part {
	return []part{
		{"631_v03.16d", &r.Main, 0x00000, 0x04000, 0x3e0dfb83, []string{"j-v03.rom"}, 1},
		{"631_v02.15d", &r.Main, 0x04000, 0x10000, 0x0b7e0584, []string{"j-v02.rom"}, 1},
		{"631_t01.11d", &r.Slave, 0x0000, 0x8000, 0xb189af6a, []string{"631t01.bin"}, 1},
		{"631t04.7h", &r.GFX, 0x00000, 0x20000, 0x457f42f0, []string{"631t04.bin"}, 2},
		{"631t05.8h", &r.GFX, 0x00001, 0x20000, 0x732b3fc1, []string{"631t05.bin"}, 2},
		{"631t06.12h", &r.GFX, 0x40000, 0x20000, 0x2d10e56e, []string{"631t06.bin"}, 2},
		{"631t07.13h", &r.GFX, 0x40001, 0x20000, 0x4961c397, []string{"631t07.bin"}, 2},
		{"631r08.9h", &r.PROM, 0x000, 0x100, 0x7553a172, []string{"631r08.bpr"}, 1},
		{"631r09.14h", &r.PROM, 0x100, 0x100, 0xa74dd86c, []string{"631r09.bpr"}, 1},
	}
}

// Load reads the ROM set from one or more zip files or folders. Files are
// matched by CRC first (so renamed dumps work) and by name second.
func Load(paths ...string) (*ROMs, error) {
	files := map[string][]byte{}
	for _, p := range paths {
		st, err := os.Stat(p)
		if err != nil {
			continue
		}
		if st.IsDir() {
			ents, _ := os.ReadDir(p)
			for _, e := range ents {
				if e.IsDir() {
					continue
				}
				if d, err := os.ReadFile(filepath.Join(p, e.Name())); err == nil && len(d) <= 0x20000 {
					files[strings.ToLower(e.Name())] = d
				}
			}
			continue
		}
		zr, err := zip.OpenReader(p)
		if err != nil {
			continue
		}
		for _, f := range zr.File {
			if f.UncompressedSize64 > 0x20000 {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				continue
			}
			d, err := io.ReadAll(rc)
			rc.Close()
			if err == nil {
				files[strings.ToLower(filepath.Base(f.Name))] = d
			}
		}
		zr.Close()
	}
	byCRC := map[uint32][]byte{}
	for _, d := range files {
		byCRC[crc32.ChecksumIEEE(d)] = d
	}
	r := &ROMs{
		Main: make([]byte, 0x14000), Slave: make([]byte, 0x8000),
		GFX: make([]byte, 0x80000), PROM: make([]byte, 0x200),
	}
	var missing []string
	for _, p := range r.parts() {
		d, ok := byCRC[p.crc]
		if !ok {
			for _, n := range append([]string{p.name}, p.alt...) {
				if x, ok2 := files[n]; ok2 && len(x) == p.size {
					d, ok = x, true
					break
				}
			}
		}
		if !ok || len(d) != p.size {
			missing = append(missing, p.name)
			continue
		}
		if p.stride == 2 {
			for i, v := range d {
				(*p.region)[p.offset+2*i] = v
			}
			continue
		}
		copy((*p.region)[p.offset:], d)
	}
	if len(missing) > 0 {
		return nil, &MissingError{missing}
	}
	return r, nil
}
