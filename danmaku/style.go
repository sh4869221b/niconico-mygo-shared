// Package danmaku prepares, places and paints video comment overlays.
// Apps supply the filtered cues, viewport, font setting and media clock.
package danmaku

import (
	"strconv"
	"strings"
)

// Font sizes are logical pixels at a video height of 360 logical pixels.
const (
	MinFontSize     = 12
	DefaultFontSize = 26
	MaxFontSize     = 72
)

func ValidFontSize(s int) bool { return s >= MinFontSize && s <= MaxFontSize }

func EffectiveFontSize(s int) int {
	if !ValidFontSize(s) {
		return DefaultFontSize
	}
	return s
}

// Position selects the motion and alignment of an overlay.
type Position uint8

const (
	Scroll Position = iota
	Top
	Bottom
	ScrollLeadMS   int64 = 1000
	ScrollLifetime int64 = 4000
	FixedLifetime  int64 = 3000
)

// Style stores the first recognized command of each kind.
type Style struct {
	Position Position
	Size     float32 // relative to a 360-DIP video
	RGB      uint32
}

var commentColors = map[string]uint32{
	"white": 0xffffff, "red": 0xff0000, "pink": 0xff8080, "orange": 0xffcc00,
	"yellow": 0xffff00, "green": 0x00ff00, "cyan": 0x00ffff, "blue": 0x0000ff,
	"purple": 0xc000ff, "black": 0x000000,
	"white2": 0xcccc99, "niconicowhite": 0xcccc99, "red2": 0xcc0033, "truered": 0xcc0033,
	"pink2": 0xff33cc, "orange2": 0xff6600, "passionorange": 0xff6600,
	"yellow2": 0x999900, "madyellow": 0x999900, "green2": 0x00cc66, "elementalgreen": 0x00cc66,
	"cyan2": 0x00cccc, "blue2": 0x3399ff, "marineblue": 0x3399ff,
	"purple2": 0x6633cc, "nobleviolet": 0x6633cc, "black2": 0x666666,
}

// ParseStyle recognizes named colors, #RRGGBB and placement and size commands.
func ParseStyle(commands []string) Style {
	s := Style{Size: DefaultFontSize, RGB: 0xffffff}
	var position, size, color bool
	for _, raw := range commands {
		if position && size && color {
			break
		}
		cmd := strings.ToLower(strings.TrimSpace(raw))
		if !position {
			switch cmd {
			case "ue":
				s.Position, position = Top, true
				continue
			case "shita":
				s.Position, position = Bottom, true
				continue
			case "naka":
				position = true
				continue
			}
		}
		if !size {
			switch cmd {
			case "big":
				s.Size, size = 38, true
				continue
			case "small":
				s.Size, size = 15, true
				continue
			case "medium":
				size = true
				continue
			}
		}
		if !color {
			if c, ok := commentColors[cmd]; ok {
				s.RGB, color = c, true
			} else if len(cmd) == 7 && cmd[0] == '#' {
				if c, err := strconv.ParseUint(cmd[1:], 16, 24); err == nil {
					s.RGB, color = uint32(c), true
				}
			}
		}
	}
	return s
}
