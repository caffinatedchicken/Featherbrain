package main

import (
	"bytes"
	"encoding/binary"
	"math"
)

// klonk is two dull knocks on an old wooden door, made here so no sound file is needed.
var klonk = makeKlonk()

func makeKlonk() []byte {
	const rate = 22050
	pcm := make([]int16, rate*11/10)
	for i := range pcm {
		v := 0.0
		for _, k := range []struct{ at, vol float64 }{{0, 1}, {0.24, 0.75}} {
			t := float64(i)/rate - k.at
			if t < 0 {
				continue
			}
			for _, p := range [][3]float64{{147, 0.5, 8}, {233, 0.3, 12}, {392, 0.16, 20}, {871, 0.08, 45}} {
				v += k.vol * p[1] * math.Sin(2*math.Pi*p[0]*t) * math.Exp(-p[2]*t) * math.Min(1, t*700)
			}
		}
		pcm[i] = int16(v * 0.6 * 32767)
	}
	var b bytes.Buffer
	n := uint32(len(pcm) * 2)
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, 36+n)
	b.WriteString("WAVEfmt ")
	binary.Write(&b, binary.LittleEndian, struct {
		Size       uint32
		Fmt, Ch    uint16
		Rate, Byte uint32
		Align, Bit uint16
	}{16, 1, 1, rate, rate * 2, 2, 16})
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, n)
	binary.Write(&b, binary.LittleEndian, pcm)
	return b.Bytes()
}
