package main

import (
	"bytes"
	"encoding/binary"
	"math"
)

// klonk is two dull knocks on an old wooden door, made here so no sound file is needed.
// vol goes from 0 to 100. The loudest point at 100 is as loud as a sound can be.
func makeKlonk(vol int) []byte {
	const rate = 22050
	raw := make([]float64, rate*11/10)
	top := 0.0
	for i := range raw {
		v := 0.0
		for _, k := range []struct{ at, vol float64 }{{0, 1}, {0.24, 0.75}} {
			t := float64(i)/rate - k.at
			if t < 0 {
				continue
			}
			for _, p := range [][3]float64{{147, 0.5, 8}, {233, 0.3, 12}, {392, 0.16, 20}, {871, 0.12, 40}} {
				v += k.vol * p[1] * math.Sin(2*math.Pi*p[0]*t) * math.Exp(-p[2]*t) * math.Min(1, t*700)
			}
		}
		raw[i] = math.Tanh(v * 1.8) // fuller, so small speakers can carry it
		top = math.Max(top, math.Abs(raw[i]))
	}
	gain := math.Pow(float64(max(0, min(vol, 100)))/100, 1.6) * 0.97 / top
	pcm := make([]int16, len(raw))
	for i, v := range raw {
		pcm[i] = int16(v * gain * 32767)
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
