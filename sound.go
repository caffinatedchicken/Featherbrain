package main

import (
	"bytes"
	"encoding/binary"
	"math"
)

const rate = 22050

// All sounds are made here, so no sound files are needed.
// vol goes from 0 to 100. The loudest point at 100 is as loud as a sound can be.
func makeSound(kind string, vol int) []byte {
	raw := map[string]func() []float64{"pling": pling, "bawk": bawk}[kind]
	if raw == nil {
		raw = bung
	}
	return wav(raw(), vol)
}

// bung: two dull knocks on an old wooden door.
func bung() []float64 {
	raw := make([]float64, rate*11/10)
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
	}
	return raw
}

// pling: one small bell.
func pling() []float64 {
	raw := make([]float64, rate*12/10)
	for i := range raw {
		t := float64(i) / rate
		for _, p := range [][3]float64{{1047, 0.6, 4}, {2094, 0.25, 7}, {2890, 0.1, 12}, {5650, 0.05, 25}} {
			raw[i] += 0.6 * p[1] * math.Sin(2*math.Pi*p[0]*t) * math.Exp(-p[2]*t) * math.Min(1, t*900)
		}
	}
	return raw
}

// bawk: bok, bok, b-GAWK. A buzzing throat behind a beak that opens and closes.
func bawk() []float64 {
	raw := make([]float64, rate*11/10)
	for _, s := range []struct {
		at, dur, f0, f1, f2, vol float64
	}{{0, 0.09, 330, 400, 300, 0.6}, {0.2, 0.09, 330, 410, 300, 0.7}, {0.42, 0.42, 340, 640, 390, 1}} {
		phase := 0.0
		for i := 0; i < int(s.dur*rate); i++ {
			t := float64(i) / rate
			u := t / s.dur
			f := s.f0 + (s.f1-s.f0)*math.Min(1, u/0.35)
			if u > 0.35 {
				f = s.f1 + (s.f2-s.f1)*(u-0.35)/0.65
			}
			f *= 1 + 0.025*math.Sin(2*math.Pi*34*t) // the rasp
			phase += 2 * math.Pi * f / rate
			open := math.Sin(math.Pi * math.Min(1, u*1.1))
			v := 0.0
			for h := 1.0; h*f < 6000; h++ {
				a := math.Exp(-math.Pow((h*f-(750+650*open))/420, 2)) + 0.45*math.Exp(-math.Pow((h*f-(2100+500*open))/520, 2)) + 0.1/h
				v += a * math.Sin(h*phase)
			}
			raw[int(s.at*rate)+i] += s.vol * math.Tanh(v*0.8) * math.Min(1, t*160) * math.Min(1, (s.dur-t)*28)
		}
	}
	return raw
}

func wav(raw []float64, vol int) []byte {
	top := 1e-9
	for _, v := range raw {
		top = math.Max(top, math.Abs(v))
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
