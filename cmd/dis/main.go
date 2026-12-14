// Command dis disassembles the main program: dis <roms> start end [bank]
package main

import (
	"fmt"
	"log"
	"os"
	"strconv"

	"github.com/darkuni/jackal-arcade-recomp/internal/assets"
	"github.com/darkuni/jackal-arcade-recomp/internal/m6809"
)

func main() {
	r, err := assets.Load(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	s, _ := strconv.ParseUint(os.Args[2], 16, 16)
	e, _ := strconv.ParseUint(os.Args[3], 16, 16)
	bank := 0
	if len(os.Args) > 4 {
		bank, _ = strconv.Atoi(os.Args[4])
	}
	rd := func(a uint16) byte {
		switch {
		case a >= 0xc000:
			return r.Main[a-0xc000]
		case a >= 0x4000:
			return r.Main[0x4000+bank*0x8000+int(a-0x4000)]
		}
		return 0
	}
	for pc := uint16(s); pc < uint16(e); {
		t, n := m6809.Disasm(rd, pc)
		fmt.Printf("%04x  %s\n", pc, t)
		pc += uint16(n)
	}
}
