package main

import (
	"fmt"
	"strings"
)

// Minimal pure-Go QR Code encoder (Version 3-L / 4-L Byte mode, up to 78 bytes)
// Produces a crisp scannable SVG with zero external dependencies.

type qrBitBuf struct {
	bits []bool
}

func (b *qrBitBuf) put(val uint32, n int) {
	for i := n - 1; i >= 0; i-- {
		b.bits = append(b.bits, ((val>>i)&1) != 0)
	}
}

func gfMul(a, b byte) byte {
	var p byte
	for i := 0; i < 8; i++ {
		if (b & 1) != 0 {
			p ^= a
		}
		hi := (a & 0x80) != 0
		a <<= 1
		if hi {
			a ^= 0x1d
		}
		b >>= 1
	}
	return p
}

func rsRemainder(data []byte, ecLen int) []byte {
	gen := []byte{1}
	for i := 0; i < ecLen; i++ {
		var root byte = 1
		for j := 0; j < i; j++ {
			root = gfMul(root, 2)
		}
		next := make([]byte, len(gen)+1)
		for j := range gen {
			next[j] ^= gen[j]
			next[j+1] ^= gfMul(gen[j], root)
		}
		gen = next
	}
	rem := make([]byte, ecLen)
	for _, b := range data {
		factor := b ^ rem[0]
		copy(rem, rem[1:])
		rem[ecLen-1] = 0
		for j := 0; j < ecLen; j++ {
			rem[j] ^= gfMul(gen[j+1], factor)
		}
	}
	return rem
}

// GenerateQRSVG returns a standards-compliant Version 4-L (33x33) QR code SVG for URLs up to 78 bytes.
func GenerateQRSVG(text string) string {
	if len(text) > 78 {
		text = text[:78]
	}
	// Version 4-L: size=33, total codewords=100, data codewords=80, ec codewords=20 (1 block)
	const size = 33
	const dataCW = 80
	const ecCW = 20

	var bb qrBitBuf
	bb.put(0x4, 4) // Byte mode
	bb.put(uint32(len(text)), 8)
	for i := 0; i < len(text); i++ {
		bb.put(uint32(text[i]), 8)
	}
	// Terminator + byte pad
	for i := 0; i < 4 && len(bb.bits) < dataCW*8; i++ {
		bb.put(0, 1)
	}
	for len(bb.bits)%8 != 0 {
		bb.put(0, 1)
	}
	padBytes := []byte{0xec, 0x11}
	for idx := 0; len(bb.bits) < dataCW*8; idx++ {
		bb.put(uint32(padBytes[idx%2]), 8)
	}

	data := make([]byte, dataCW)
	for i := 0; i < dataCW; i++ {
		var v byte
		for j := 0; j < 8; j++ {
			v <<= 1
			if bb.bits[i*8+j] {
				v |= 1
			}
		}
		data[i] = v
	}
	ec := rsRemainder(data, ecCW)
	all := append(data, ec...)

	// Grid: 0=empty, 1=white(func), 2=black(func)
	grid := make([][]byte, size)
	isFunc := make([][]bool, size)
	for i := range grid {
		grid[i] = make([]byte, size)
		isFunc[i] = make([]bool, size)
	}
	setFunc := func(x, y int, dark bool) {
		if x < 0 || y < 0 || x >= size || y >= size {
			return
		}
		isFunc[y][x] = true
		if dark {
			grid[y][x] = 1
		} else {
			grid[y][x] = 0
		}
	}
	drawFinder := func(ox, oy int) {
		for dy := -1; dy <= 7; dy++ {
			for dx := -1; dx <= 7; dx++ {
				x, y := ox+dx, oy+dy
				if x < 0 || y < 0 || x >= size || y >= size {
					continue
				}
				dark := dx >= 0 && dx <= 6 && dy >= 0 && dy <= 6 &&
					(dx == 0 || dx == 6 || dy == 0 || dy == 6 || (dx >= 2 && dx <= 4 && dy >= 2 && dy <= 4))
				setFunc(x, y, dark)
			}
		}
	}
	drawFinder(0, 0)
	drawFinder(size-7, 0)
	drawFinder(0, size-7)

	// Alignment pattern for Version 4 at (26, 26)
	for dy := -2; dy <= 2; dy++ {
		for dx := -2; dx <= 2; dx++ {
			dark := dx == -2 || dx == 2 || dy == -2 || dy == 2 || (dx == 0 && dy == 0)
			setFunc(26+dx, 26+dy, dark)
		}
	}
	// Timing patterns
	for i := 8; i < size-8; i++ {
		setFunc(i, 6, i%2 == 0)
		setFunc(6, i, i%2 == 0)
	}
	// Dark module
	setFunc(8, size-8, true)

	// Format info for ECC L (01) + Mask 0 (000) -> 15-bit format word 0x77c4 (bit 14 = MSB, bit 0 = LSB)
	const fmtBits = 0x77c4
	fbit := func(pos int) bool { return ((fmtBits >> pos) & 1) != 0 }
	// Top-left around finder: row 8 left->right (bits 14..7), col 8 bottom->top (bits 6..0)
	for i := 0; i < 6; i++ {
		setFunc(i, 8, fbit(14-i))
	}
	setFunc(7, 8, fbit(8))
	setFunc(8, 8, fbit(7))
	setFunc(8, 7, fbit(6))
	for i := 0; i < 6; i++ {
		setFunc(8, 5-i, fbit(5-i))
	}
	// Bottom-left col 8 bottom->top (bits 14..8) and top-right row 8 left->right (bits 7..0)
	for i := 0; i < 7; i++ {
		setFunc(8, size-1-i, fbit(14-i))
	}
	for i := 0; i < 8; i++ {
		setFunc(size-8+i, 8, fbit(7-i))
	}

	// Place data bits (zigzag) with Mask 0: (x+y)%2 == 0
	bitIdx := 0
	up := true
	for right := size - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		for step := 0; step < size; step++ {
			y := step
			if up {
				y = size - 1 - step
			}
			for dx := 0; dx < 2; dx++ {
				x := right - dx
				if isFunc[y][x] {
					continue
				}
				var dark bool
				if bitIdx < len(all)*8 {
					dark = ((all[bitIdx/8] >> (7 - (bitIdx % 8))) & 1) != 0
					bitIdx++
				}
				if (x+y)%2 == 0 {
					dark = !dark
				}
				if dark {
					grid[y][x] = 1
				}
			}
		}
		up = !up
	}

	var sb strings.Builder
	const quiet = 4
	vb := size + quiet*2
	fmt.Fprintf(&sb, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges">`, vb, vb)
	fmt.Fprintf(&sb, `<rect width="%d" height="%d" fill="#ffffff"/>`, vb, vb)
	sb.WriteString(`<path fill="#090d16" d="`)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			if grid[y][x] == 1 {
				fmt.Fprintf(&sb, "M%d,%dh1v1h-1z", x+quiet, y+quiet)
			}
		}
	}
	sb.WriteString(`"/></svg>`)
	return sb.String()
}
