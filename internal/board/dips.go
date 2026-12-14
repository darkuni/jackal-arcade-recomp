package board

import "github.com/darkuni/jackal-arcade-recomp/internal/dipui"

func coinSettings() []dipui.Setting {
	return []dipui.Setting{
		{Value: 0x02, Name: "4C 1C"}, {Value: 0x05, Name: "3C 1C"}, {Value: 0x08, Name: "2C 1C"},
		{Value: 0x04, Name: "3C 2C"}, {Value: 0x01, Name: "4C 3C"}, {Value: 0x0f, Name: "1C 1C"},
		{Value: 0x03, Name: "3C 4C"}, {Value: 0x07, Name: "2C 3C"}, {Value: 0x0e, Name: "1C 2C"},
		{Value: 0x06, Name: "2C 5C"}, {Value: 0x0d, Name: "1C 3C"}, {Value: 0x0c, Name: "1C 4C"},
		{Value: 0x0b, Name: "1C 5C"}, {Value: 0x0a, Name: "1C 6C"}, {Value: 0x09, Name: "1C 7C"},
		{Value: 0x00, Name: "FREE PLAY"},
	}
}

func coinB() []dipui.Setting {
	s := coinSettings()
	out := make([]dipui.Setting, len(s))
	for i, v := range s {
		out[i] = dipui.Setting{Value: v.Value << 4, Name: v.Name}
		if v.Value == 0 {
			out[i].Name = "NO COIN B"
		}
	}
	return out
}

// DIPSpec is Jackal's three switch banks (MAME jackal). Bank 3's switches
// read through the system and player 1 ports.
var DIPSpec = &dipui.Spec{
	Title: "JACKAL DIP SWITCHES",
	Banks: []dipui.Bank{
		{Name: "SW1", Port: "DSW1", Default: DefaultDSW1, Switch: dipui.Straight},
		{Name: "SW2", Port: "DSW2", Default: DefaultDSW2, Switch: dipui.Straight},
		{Name: "SW3", Port: "IN0/IN1", Default: DefaultDSW3, Switch: [8]int{0, 0, 0, 0, 4, 1, 2, 3}},
	},
	Fields: []dipui.Field{
		{Bank: 0, Mask: 0x0f, Name: "COIN A", Settings: coinSettings()},
		{Bank: 0, Mask: 0xf0, Name: "COIN B", Settings: coinB()},
		{Bank: 1, Mask: 0x03, Name: "LIVES", Settings: []dipui.Setting{{Value: 0x03, Name: "2"}, {Value: 0x02, Name: "3"}, {Value: 0x01, Name: "4"}, {Value: 0x00, Name: "7"}}},
		{Bank: 1, Mask: 0x18, Name: "BONUS LIFE", Settings: []dipui.Setting{{Value: 0x18, Name: "30K 150K"}, {Value: 0x10, Name: "50K 200K"}, {Value: 0x08, Name: "30K"}, {Value: 0x00, Name: "50K"}}},
		{Bank: 1, Mask: 0x60, Name: "DIFFICULTY", Settings: []dipui.Setting{{Value: 0x60, Name: "EASY"}, {Value: 0x40, Name: "NORMAL"}, {Value: 0x20, Name: "DIFFICULT"}, {Value: 0x00, Name: "VERY DIFFICULT"}}},
		{Bank: 1, Mask: 0x80, Name: "DEMO SOUNDS", Settings: []dipui.Setting{{Value: 0x80, Name: "OFF"}, {Value: 0x00, Name: "ON"}}},
		{Bank: 2, Mask: 0x20, Name: "FLIP SCREEN", Settings: []dipui.Setting{{Value: 0x20, Name: "OFF"}, {Value: 0x00, Name: "ON"}}},
		{Bank: 2, Mask: 0x80, Name: "SOUND MODE", Settings: []dipui.Setting{{Value: 0x00, Name: "STEREO"}, {Value: 0x80, Name: "MONO"}}},
	},
	Notes: []string{
		"SETTINGS FROM MAME'S JACKAL DRIVER. SW3 IS READ THROUGH THE",
		"SYSTEM AND PLAYER 1 PORTS. THE GAME READS THEM AT RESET:",
		"F3 OR RIGHT STICK CLICK RESETS ANY TIME.",
	},
}
