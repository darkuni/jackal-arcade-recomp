package main

import (
	"fmt"
	"os"
)

// dumpRAM writes the main CPU's RAM ($0000-$3FFF) for research.
func dumpRAM(b interface{ Peek(uint16) byte }, name string) {
	buf := make([]byte, 0x10000)
	for a := 0x20; a < 0x4000; a++ {
		buf[a] = b.Peek(uint16(a))
	}
	os.WriteFile(name, buf, 0o644)
	_ = fmt.Sprint
}
