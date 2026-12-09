package m17

import (
	"math"
	"math/cmplx"
)

// Baseband: the modulating signal of the 4FSK transmitter, which is also
// what the receiver's frequency discriminator recovers. Samples are the
// instantaneous frequency deviation in Hz.
//
// Spec 2.2.0 §1.1 "4-level Frequency-shift Keying Modulation": 4800
// symbols/s, h = 1/3. §1.2 Table "Dibit Symbol Mapping to 4FSK Deviation":
// +1 → +0.8 kHz, +3 → +2.4 kHz. §1.3 "4FSK Generation": impulses through a
// root-raised-cosine filter, alpha = 0.5, before FM at the transmitter and
// again after FM demodulation at the receiver; 10 samples per symbol
// recommended; span at least 8 symbols.
//
// Spec 2.2.0 §1.3: "The deviations in Table [Dibit Symbol Mapping] are those
// at the symbol centers after an ideal receive RRC filter." It does not give
// the filter gain (FINDINGS.md F-017). Here the pulse g is
// normalised so that, at s samples per symbol, sum(g_i^2) = s: the
// transmitter's RRC followed by the receiver's RRC, scaled by 1/s, is a
// raised cosine with peak 1, so the matched filter returns ±800 Hz and
// ±2400 Hz at symbol centres, independent of the sample rate.
const (
	SymbolRate = 4800  // spec 2.2.0 §1.1
	HzPerUnit  = 800.0 // spec 2.2.0 §1.2: symbol +1 is +0.8 kHz
	RRCAlpha   = 0.5   // spec 2.2.0 §1.3
)

// rrc is the standard root-raised-cosine impulse response at t symbol
// periods, unnormalised (the form whose square-root spectrum is the raised
// cosine with roll-off a). Spec 2.2.0 §1.3 bounds the filter's magnitude
// response but gives no formula (F-018).
func rrc(t, a float64) float64 {
	switch {
	case t == 0:
		return 1 - a + 4*a/math.Pi
	case math.Abs(math.Abs(4*a*t)-1) < 1e-12:
		return a / math.Sqrt2 * ((1+2/math.Pi)*math.Sin(math.Pi/(4*a)) + (1-2/math.Pi)*math.Cos(math.Pi/(4*a)))
	}
	return (math.Sin(math.Pi*t*(1-a)) + 4*a*t*math.Cos(math.Pi*t*(1+a))) /
		(math.Pi * t * (1 - (4*a*t)*(4*a*t)))
}

// edgeTol decides taps at the truncation edge: within it, the tap is in.
const edgeTol = 1e-9

// Pulse is a truncated RRC pulse for one sample rate and span.
type Pulse struct {
	SampleRate int // samples per second; a multiple of SymbolRate is not required
	Span       int // symbols; the pulse is zero beyond ±Span/2
	scale      float64
}

// NewPulse returns the pulse normalised as described above.
func NewPulse(sampleRate, span int) Pulse {
	p := Pulse{SampleRate: sampleRate, Span: span, scale: 1}
	var e float64
	for _, v := range p.Taps() {
		e += v * v
	}
	p.scale = math.Sqrt(p.SPS() / e)
	return p
}

// SPS is the number of samples per symbol.
func (p Pulse) SPS() float64 { return float64(p.SampleRate) / SymbolRate }

// At returns the pulse at t symbol periods from its centre.
func (p Pulse) At(t float64) float64 {
	if math.Abs(t) > float64(p.Span)/2+edgeTol {
		return 0
	}
	return p.scale * rrc(t, RRCAlpha)
}

// Taps returns the pulse sampled on the sample grid, centred: Span·SPS+1
// taps when SPS is a whole number (81 at 48 kHz with span 8).
func (p Pulse) Taps() []float64 {
	half := int(math.Floor(float64(p.Span) / 2 * p.SPS()))
	out := make([]float64, 2*half+1)
	for i := range out {
		out[i] = p.At(float64(i-half) / p.SPS())
	}
	return out
}

// Impairments change the transmitted baseband the way differences between
// real radios do. The zero value is an ideal transmitter.
type Impairments struct {
	ClockPPM     float64 // transmitter symbol clock error: rate is 4800·(1+ppm·1e-6)
	DevScale     float64 // deviation scale; 0 means 1
	Invert       bool    // inverted polarity (+3 becomes a negative deviation)
	FreqOffsetHz float64 // carrier offset, a constant after the discriminator
	SNRdB        float64 // if non-zero: Gaussian noise for this Es/N0 at the matched filter output
	Seed         uint64  // noise seed
}

// Baseband describes one generated signal.
type Baseband struct {
	Pulse      Pulse
	PadSymbols int     // silence before and after, in symbol periods
	Phase      float64 // first symbol centre this many symbol periods after PadSymbols
	Imp        Impairments
}

// Quantum is the resolution of generated samples (Hz). Rounding to it keeps
// the files identical across platforms whose floating point differs in the
// last bit (fused multiply-add, library functions).
const Quantum = 1.0 / 1024

// Modulate returns the baseband samples (Hz) for a symbol sequence.
func (b Baseband) Modulate(sym []int) []float64 {
	dev := b.Imp.DevScale
	if dev == 0 {
		dev = 1
	}
	if b.Imp.Invert {
		dev = -dev
	}
	fs := float64(b.Pulse.SampleRate)
	T := 1.0 / SymbolRate
	Tx := T / (1 + b.Imp.ClockPPM*1e-6) // transmitter's symbol period
	n := int(math.Ceil(float64(len(sym)+2*b.PadSymbols) * T * fs))
	start := (float64(b.PadSymbols) + b.Phase) * T
	half := float64(b.Pulse.Span) / 2
	var noise *gauss
	sigma := 0.0
	if b.Imp.SNRdB != 0 {
		// Matched-filter output noise variance is sigma²/SPS; mean symbol
		// power is 5 units² (equiprobable ±1, ±3).
		snr := math.Pow(10, b.Imp.SNRdB/10)
		sigma = HzPerUnit * math.Sqrt(5*b.Pulse.SPS()/snr)
		noise = newGauss(b.Imp.Seed)
	}
	out := make([]float64, n)
	for i := range out {
		t := float64(i) / fs
		u := (t - start) / Tx // in transmitter symbol periods from symbol 0
		// The edge tolerance matches Pulse.At, so a tap exactly at ±Span/2
		// is included whatever the last bit of u.
		lo := max(0, int(math.Ceil(u-half-edgeTol)))
		hi := min(len(sym)-1, int(math.Floor(u+half+edgeTol)))
		var y float64
		for k := lo; k <= hi; k++ {
			y += float64(sym[k]) * b.Pulse.At(u-float64(k))
		}
		v := dev*HzPerUnit*y + b.Imp.FreqOffsetHz
		if noise != nil {
			v += sigma * noise.next()
		}
		out[i] = math.Round(v/Quantum) * Quantum
		if out[i] == 0 {
			out[i] = 0 // no negative zero: the bytes must not depend on rounding direction
		}
	}
	return out
}

// gauss is a deterministic normal generator: SplitMix64 uniforms and the
// Box-Muller transform. Written out so the sequence never depends on the Go
// release.
type gauss struct {
	s     uint64
	spare float64
	have  bool
}

func newGauss(seed uint64) *gauss { return &gauss{s: seed} }

func (g *gauss) uniform() float64 {
	g.s += 0x9E3779B97F4A7C15
	z := g.s
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	z ^= z >> 31
	return (float64(z>>11) + 0.5) / (1 << 53) // in (0, 1)
}

func (g *gauss) next() float64 {
	if g.have {
		g.have = false
		return g.spare
	}
	r := math.Sqrt(-2 * math.Log(g.uniform()))
	th := 2 * math.Pi * g.uniform()
	g.spare, g.have = r*math.Sin(th), true
	return r * math.Cos(th)
}

// TxMeasurement is what the reference receiver measures on a transmitter's
// baseband, given the symbols it should carry.
type TxMeasurement struct {
	Found         bool    // the expected symbols were located
	Polarity      int     // +1 if +3 is a positive deviation, -1 if inverted
	HzPerUnit     float64 // fitted deviation per symbol unit (800 nominal)
	OffsetHz      float64 // fitted constant offset (carrier offset)
	RMSError      float64 // RMS error of symbol samples from the fitted levels, as a fraction of the outer level
	SymbolErrors  int     // symbols whose decision differs from the expected
	SymbolRatePPM float64 // fitted symbol rate error
	OutOfBand     float64 // fraction of signal power above (1+alpha)·2400 Hz
	FirstSymbol   float64 // time of the first symbol centre, seconds
	Symbols       []int   // decisions
}

// MatchedAt is the receiver's RRC matched filter evaluated at time t
// (seconds), in Hz: a symbol centre gives HzPerUnit times the symbol.
func MatchedAt(y []float64, p Pulse, t float64) float64 {
	fs := float64(p.SampleRate)
	sps := p.SPS()
	half := float64(p.Span) / 2 * sps
	c := t * fs
	lo := max(0, int(math.Ceil(c-half-edgeTol*sps)))
	hi := min(len(y)-1, int(math.Floor(c+half+edgeTol*sps)))
	var z float64
	for n := lo; n <= hi; n++ {
		z += y[n] * p.At((float64(n)-c)/sps)
	}
	return z / sps
}

// MeasureTx runs the reference receiver: an RRC matched filter (span 8 at
// the signal's sample rate), symbol timing and rate found by correlation
// with the expected symbols, a least-squares fit of deviation and offset,
// and a spectrum check of the shaping. The receiver knows the symbols, so it
// measures the transmitter rather than testing reception.
func MeasureTx(y []float64, sampleRate int, want []int) TxMeasurement {
	var m TxMeasurement
	p := NewPulse(sampleRate, 8)
	T := 1.0 / SymbolRate
	dur := float64(len(y)) / float64(sampleRate)
	n := len(want)
	if n == 0 || dur < float64(n)*T*0.99 {
		return m
	}
	corr := func(t0, per float64, from, to int) float64 {
		var c float64
		for k := from; k < to; k++ {
			c += float64(want[k]) * MatchedAt(y, p, t0+float64(k)*per)
		}
		return c
	}
	// Coarse search on a stretch of 96 symbols that is not periodic (the
	// preamble alternates, so it would match two symbols off): the first
	// block whose autocorrelation at lags 1-8 is small.
	const blk = 96
	w := 0
	for ; w+blk <= n; w += blk / 2 {
		if !periodic(want[w : w+blk]) {
			break
		}
	}
	if w+blk > n {
		w = 0
	}
	head := min(n-w, blk)
	best, bestT := 0.0, 0.0
	for t := 0.0; t <= dur; t += T / 8 {
		if c := math.Abs(corr(t-float64(w)*T, T, w, w+head)); c > best {
			best, bestT = c, t
		}
	}
	if best == 0 {
		return m
	}
	t0, per := bestT-float64(w)*T, T
	// Track the timing block by block, starting from that stretch and
	// working forward, then back: for each block, the offset from the
	// current prediction that maximises the correlation; then a straight-line
	// fit of the block times so far against symbol index updates the start
	// time and the symbol period. Following block by block keeps the search
	// window small however far a clock error drifts.
	var starts []int
	for b := w; b < n; b += blk {
		starts = append(starts, b)
	}
	for b := w - blk; b > -blk; b -= blk {
		starts = append(starts, max(0, b))
	}
	type point struct{ x, t float64 }
	for pass := 0; pass < 2; pass++ {
		var pts []point
		for _, b := range starts {
			e := min(n, b+blk)
			if e-b < blk/4 && len(starts) > 1 {
				continue
			}
			f := func(d float64) float64 { return math.Abs(corr(t0+d, per, b, e)) }
			bd, bv := 0.0, -1.0
			for d := -per / 4; d <= per/4+1e-12; d += per / 64 {
				if v := f(d); v > bv {
					bd, bv = d, v
				}
			}
			h := per / 64
			l, r := f(bd-h), f(bd+h)
			if den := l - 2*bv + r; den < 0 {
				bd += h * (l - r) / (2 * den)
			}
			x := float64(b+e-1) / 2
			pts = append(pts, point{x, t0 + bd + x*per})
			if len(pts) >= 2 {
				var sx, sy, sxx, sxy float64
				for _, q := range pts {
					sx += q.x
					sy += q.t
					sxx += q.x * q.x
					sxy += q.x * q.t
				}
				c := float64(len(pts))
				per = (c*sxy - sx*sy) / (c*sxx - sx*sx)
				t0 = (sy - per*sx) / c
			} else {
				t0 += bd
			}
		}
	}
	m.Found = true
	m.FirstSymbol = t0
	m.SymbolRatePPM = (T/per - 1) * 1e6
	z := make([]float64, n)
	for k := range z {
		z[k] = MatchedAt(y, p, t0+float64(k)*per)
	}
	// Least squares z = G·s + D.
	var ss, s1, zs, z1 float64
	for k, s := range want {
		fs := float64(s)
		ss += fs * fs
		s1 += fs
		zs += z[k] * fs
		z1 += z[k]
	}
	N := float64(n)
	G := (N*zs - s1*z1) / (N*ss - s1*s1)
	D := (z1 - G*s1) / N
	m.Polarity = 1
	if G < 0 {
		m.Polarity = -1
	}
	m.HzPerUnit = math.Abs(G)
	m.OffsetHz = D
	var se float64
	m.Symbols = make([]int, n)
	for k, s := range want {
		e := z[k] - G*float64(s) - D
		se += e * e
		m.Symbols[k] = slice((z[k] - D) / G)
		if m.Symbols[k] != s {
			m.SymbolErrors++
		}
	}
	m.RMSError = math.Sqrt(se/N) / (3 * math.Abs(G))
	m.OutOfBand = powerAbove(y, sampleRate, (1+RRCAlpha)*SymbolRate/2)
	return m
}

// periodic reports whether a symbol run correlates strongly with itself
// shifted by 1 to 8 symbols.
func periodic(s []int) bool {
	var e float64
	for _, v := range s {
		e += float64(v * v)
	}
	for lag := 1; lag <= 8; lag++ {
		var c float64
		for i := 0; i+lag < len(s); i++ {
			c += float64(s[i] * s[i+lag])
		}
		if math.Abs(c) > 0.5*e {
			return true
		}
	}
	return false
}

func slice(v float64) int {
	switch {
	case v >= 2:
		return 3
	case v >= 0:
		return 1
	case v >= -2:
		return -1
	}
	return -3
}

// powerAbove returns the fraction of the signal's power (after removing its
// mean) at frequencies above f Hz.
func powerAbove(y []float64, sampleRate int, f float64) float64 {
	n := 1
	for n < len(y) {
		n <<= 1
	}
	var mean float64
	for _, v := range y {
		mean += v
	}
	mean /= float64(len(y))
	x := make([]complex128, n)
	for i, v := range y {
		x[i] = complex(v-mean, 0)
	}
	fft(x)
	var tot, hi float64
	for k := 1; k < n/2; k++ {
		p := real(x[k])*real(x[k]) + imag(x[k])*imag(x[k])
		tot += p
		if float64(k)*float64(sampleRate)/float64(n) > f {
			hi += p
		}
	}
	if tot == 0 {
		return 0
	}
	return hi / tot
}

// fft is an in-place radix-2 FFT; len(x) must be a power of two.
func fft(x []complex128) {
	n := len(x)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			x[i], x[j] = x[j], x[i]
		}
	}
	for size := 2; size <= n; size <<= 1 {
		w := cmplx.Exp(complex(0, -2*math.Pi/float64(size)))
		for start := 0; start < n; start += size {
			wk := complex(1, 0)
			for k := 0; k < size/2; k++ {
				a, b := x[start+k], x[start+k+size/2]*wk
				x[start+k], x[start+k+size/2] = a+b, a-b
				wk *= w
			}
		}
	}
}
