package m17

import (
	"math"
	"strconv"
	"testing"
)

func TestRRCTaps(t *testing.T) {
	for _, c := range []struct{ rate, span, n int }{{48000, 8, 81}, {24000, 8, 41}, {48000, 16, 161}, {24000, 16, 81}} {
		p := NewPulse(c.rate, c.span)
		taps := p.Taps()
		if len(taps) != c.n {
			t.Errorf("%d/%d: %d taps, want %d", c.rate, c.span, len(taps), c.n)
		}
		var e float64
		for i, v := range taps {
			e += v * v
			if math.Abs(v-taps[len(taps)-1-i]) > 1e-12 {
				t.Errorf("%d/%d: not symmetric at %d", c.rate, c.span, i)
			}
		}
		if math.Abs(e-p.SPS()) > 1e-9 {
			t.Errorf("%d/%d: energy %v, want %v", c.rate, c.span, e, p.SPS())
		}
		// TX RRC then RX RRC, scaled by 1/SPS, is a raised cosine: 1 at its
		// centre and (up to the truncation error) 0 at other symbol instants.
		sps := int(p.SPS())
		for k := 0; k <= c.span; k++ {
			var rc float64
			for i := 0; i+k*sps < len(taps); i++ {
				rc += taps[i] * taps[i+k*sps]
			}
			rc /= p.SPS()
			want := 0.0
			if k == 0 {
				want = 1
			}
			if math.Abs(rc-want) > 0.01 {
				t.Errorf("%d/%d: raised cosine at %d symbols = %.4f, want %v", c.rate, c.span, k, rc, want)
			}
		}
	}
}

// TestRRCSpecialPoint: the formula's removable singularity at t = 1/(4 alpha)
// (half a symbol) matches the limit from either side.
func TestRRCSpecialPoint(t *testing.T) {
	at := rrc(0.5, RRCAlpha)
	for _, d := range []float64{1e-6, -1e-6} {
		if math.Abs(rrc(0.5+d, RRCAlpha)-at) > 1e-5 {
			t.Errorf("rrc near 0.5: %v vs %v", rrc(0.5+d, RRCAlpha), at)
		}
	}
}

func testSymbols(n int) []int {
	g := newGauss(7)
	out := make([]int, n)
	for i := range out {
		out[i] = []int{-3, -1, 1, 3}[int(g.uniform()*4)]
	}
	return out
}

func TestMeasureTx(t *testing.T) {
	sym := testSymbols(1200)
	for _, c := range []struct {
		name  string
		b     Baseband
		check func(m TxMeasurement) string
	}{
		{"clean 48k", Baseband{Pulse: NewPulse(48000, 8), PadSymbols: 10}, nil},
		{"clean 24k phase", Baseband{Pulse: NewPulse(24000, 8), PadSymbols: 10, Phase: 0.37}, nil},
		{"span 16", Baseband{Pulse: NewPulse(48000, 16), PadSymbols: 10}, nil},
		{"clock +500", Baseband{Pulse: NewPulse(48000, 8), PadSymbols: 10, Imp: Impairments{ClockPPM: 500}},
			func(m TxMeasurement) string { return near("ppm", m.SymbolRatePPM, 500, 5) }},
		{"clock -2000", Baseband{Pulse: NewPulse(48000, 8), PadSymbols: 10, Imp: Impairments{ClockPPM: -2000}},
			func(m TxMeasurement) string { return near("ppm", m.SymbolRatePPM, -2000, 5) }},
		{"deviation 1.1", Baseband{Pulse: NewPulse(48000, 8), PadSymbols: 10, Imp: Impairments{DevScale: 1.1}},
			func(m TxMeasurement) string { return near("Hz/unit", m.HzPerUnit, 880, 2) }},
		{"inverted", Baseband{Pulse: NewPulse(48000, 8), PadSymbols: 10, Imp: Impairments{Invert: true}},
			func(m TxMeasurement) string {
				if m.Polarity != -1 {
					return "polarity not detected"
				}
				return ""
			}},
		{"offset 500 Hz", Baseband{Pulse: NewPulse(48000, 8), PadSymbols: 10, Imp: Impairments{FreqOffsetHz: 500}},
			func(m TxMeasurement) string { return near("offset", m.OffsetHz, 500, 1) }},
	} {
		y := c.b.Modulate(sym)
		m := MeasureTx(y, c.b.Pulse.SampleRate, sym)
		if !m.Found || m.SymbolErrors != 0 {
			t.Errorf("%s: found %v, %d symbol errors", c.name, m.Found, m.SymbolErrors)
			continue
		}
		if c.check == nil {
			if m.Polarity != 1 {
				t.Errorf("%s: polarity %d", c.name, m.Polarity)
			}
			if s := near("Hz/unit", m.HzPerUnit, 800, 2); s != "" {
				t.Errorf("%s: %s", c.name, s)
			}
			if s := near("ppm", m.SymbolRatePPM, 0, 5); s != "" {
				t.Errorf("%s: %s", c.name, s)
			}
			want := (10 + c.b.Phase) / SymbolRate
			if s := near("first symbol (µs)", m.FirstSymbol*1e6, want*1e6, 1); s != "" {
				t.Errorf("%s: %s", c.name, s)
			}
		} else if s := c.check(m); s != "" {
			t.Errorf("%s: %s", c.name, s)
		}
		if m.RMSError > 0.01 {
			t.Errorf("%s: RMS error %.4f", c.name, m.RMSError)
		}
		if m.OutOfBand > 0.01 {
			t.Errorf("%s: out of band %.4f", c.name, m.OutOfBand)
		}
		t.Logf("%s: %+v", c.name, struct {
			Pol                          int
			Hz, Off, RMS, PPM, OOB, T0us float64
		}{m.Polarity, m.HzPerUnit, m.OffsetHz, m.RMSError, m.SymbolRatePPM, m.OutOfBand, m.FirstSymbol * 1e6})
	}
}

// TestMeasureTxUnshaped: rectangular (unfiltered) symbols are caught by the
// shaping check.
func TestMeasureTxUnshaped(t *testing.T) {
	sym := testSymbols(1200)
	sps := 10
	y := make([]float64, (len(sym)+20)*sps)
	for k, s := range sym {
		for i := 0; i < sps; i++ {
			y[(k+10)*sps+i] = HzPerUnit * float64(s)
		}
	}
	m := MeasureTx(y, 48000, sym)
	t.Logf("unshaped: errors %d, Hz/unit %.1f, RMS %.3f, out of band %.3f", m.SymbolErrors, m.HzPerUnit, m.RMSError, m.OutOfBand)
	if m.OutOfBand < 0.05 {
		t.Errorf("unshaped signal: out of band %.4f, want well above 1%%", m.OutOfBand)
	}
}

func TestNoiseLevel(t *testing.T) {
	sym := testSymbols(2000)
	b := Baseband{Pulse: NewPulse(48000, 8), PadSymbols: 10, Imp: Impairments{SNRdB: 20, Seed: 3}}
	m := MeasureTx(b.Modulate(sym), 48000, sym)
	// Es/N0 20 dB: noise RMS at the matched filter is sqrt(5/100) units,
	// relative to the outer level 3: 0.0745.
	if s := near("RMS", m.RMSError, math.Sqrt(5.0/100)/3, 0.005); s != "" {
		t.Error(s)
	}
}

func near(name string, got, want, tol float64) string {
	if math.Abs(got-want) > tol {
		return name + ": got " + ftoa(got) + ", want " + ftoa(want)
	}
	return ""
}

func ftoa(v float64) string { return strconv.FormatFloat(v, 'f', 4, 64) }

// Spec 2.2.0 §1.3: "The magnitude response of the transmit and receive RRC
// filters, normalized to its value at 0 Hz, shall deviate by no more than
// 0.5 dB from the ideal RRC response (alpha = 0.5, 4800 symbols/s) at any
// frequency from 0 to 2.4 kHz. From 4.8 kHz up to the Nyquist frequency,
// the response shall be at least 40 dB below its value at 0 Hz." Checked
// for every pulse the generator uses.
func TestRRCResponseMask(t *testing.T) {
	// The ideal RRC magnitude, relative to 0 Hz: the square root of the
	// raised-cosine spectrum.
	ideal := func(f float64) float64 {
		T := 1.0 / SymbolRate
		lo, hi := (1-RRCAlpha)/(2*T), (1+RRCAlpha)/(2*T)
		switch {
		case f <= lo:
			return 1
		case f >= hi:
			return 0
		}
		return math.Sqrt(0.5 * (1 + math.Cos(math.Pi*T/RRCAlpha*(f-lo))))
	}
	for _, rate := range []int{48000, 24000} {
		for _, span := range []int{8, 16} {
			taps := NewPulse(rate, span).Taps()
			resp := func(f float64) float64 {
				var re, im float64
				for n, h := range taps {
					w := 2 * math.Pi * f * float64(n) / float64(rate)
					re += h * math.Cos(w)
					im -= h * math.Sin(w)
				}
				return math.Hypot(re, im)
			}
			h0 := resp(0)
			worstPass, worstStop := 0.0, -1000.0
			for f := 0.0; f <= 2400; f += 10 {
				dev := math.Abs(20 * math.Log10(resp(f)/h0/ideal(f)))
				worstPass = math.Max(worstPass, dev)
			}
			for f := 4800.0; f <= float64(rate)/2; f += 10 {
				worstStop = math.Max(worstStop, 20*math.Log10(resp(f)/h0))
			}
			t.Logf("%d Hz, span %d (%d taps): passband %.3f dB, stopband %.1f dB", rate, span, len(taps), worstPass, worstStop)
			if worstPass > 0.5 || worstStop > -40 {
				t.Errorf("%d Hz, span %d: passband %.3f dB (max 0.5), stopband %.1f dB (max -40)", rate, span, worstPass, worstStop)
			}
		}
	}
}
