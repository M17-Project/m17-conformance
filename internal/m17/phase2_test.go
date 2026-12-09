package m17

import (
	"bytes"
	"encoding/hex"
	"math/rand"
	"testing"
	"unicode/utf8"
)

// The M17 PRBS9 is a maximal-length sequence (period 511) and, per spec
// Appendix §G.1, equals the traditional LFSR's output shifted by nine bits:
// M17_PRBS[n] = PRBS9[n+9]. The traditional LFSR (figure "Traditional LFSR")
// outputs cell 9 before shifting the same feedback into cell 1.
func TestPRBS9(t *testing.T) {
	g := NewPRBS9()
	seen := map[uint16]bool{}
	for i := 0; i < 511; i++ {
		if seen[g.State] {
			t.Fatalf("state repeats after %d steps", i)
		}
		seen[g.State] = true
		g.Next()
	}
	if g.State != 1 {
		t.Fatalf("period is not 511")
	}
	m := NewPRBS9().Bits(600)
	st := uint16(1)
	var trad []byte
	for i := 0; i < 609; i++ {
		trad = append(trad, byte(st>>8&1))
		fb := st>>4&1 ^ st>>8&1
		st = (st<<1 | fb) & 0x1FF
	}
	for n := range m {
		if m[n] != trad[n+9] {
			t.Fatalf("M17_PRBS[%d] != PRBS9[%d]", n, n+9)
		}
	}
	ones := 0
	for _, b := range NewPRBS9().Bits(511) {
		ones += int(b)
	}
	if ones != 256 {
		t.Fatalf("%d ones in a period, want 256", ones)
	}
}

// Spec 2.2.0 Appendix §G.1 publishes the first 32 output bits from the
// recommended initial state: 0x08C272AC.
func TestPRBS9PublishedStart(t *testing.T) {
	var got uint32
	for _, b := range NewPRBS9().Bits(32) {
		got = got<<1 | uint32(b)
	}
	if got != 0x08C272AC {
		t.Fatalf("first 32 bits %08X, want 08C272AC", got)
	}
}

// Spec 2.2.0 Appendix §G.2.3: a sliding 128-bit window; resync when the
// count reaches 25.
func TestBERTResyncWindow(t *testing.T) {
	stream := func(errAt []int) []byte {
		bits := NewPRBS9().Bits(1000)
		for _, i := range errAt {
			bits[i] ^= 1
		}
		return bits
	}
	spread := func(from, n, step int) []int {
		var r []int
		for i := 0; i < n; i++ {
			r = append(r, from+i*step)
		}
		return r
	}
	cases := []struct {
		name   string
		errAt  []int
		resync bool
	}{
		{"24 in one window", spread(300, 24, 5), false},
		{"25 in one window", spread(300, 25, 5), true},
		// 30 errors 4 apart from bit 340: never 25 in a block of 128 counted
		// bits starting at sync, but 25 within 128 consecutive bits.
		{"sliding only", spread(340, 30, 4), true},
		{"25 spread over 200 bits", spread(300, 25, 8), false},
	}
	for _, c := range cases {
		r := BERTReceive(stream(c.errAt))
		if !r.Synced || (r.Resyncs > 0) != c.resync {
			t.Errorf("%s: synced %v, resyncs %d, want resync %v", c.name, r.Synced, r.Resyncs, c.resync)
		}
	}
}

func TestDataTypeSpecifier(t *testing.T) {
	for _, v := range []uint32{0, 5, 127, 128, 0x7FF, 0x800, 0xD7FF, 0xE000, 0xFFFF, 0x10000, 0x10FFFF} {
		got, err := EncodeDataTypeSpecifier(v)
		if err != nil {
			t.Fatal(err)
		}
		want := utf8.AppendRune(nil, rune(v))
		if !bytes.Equal(got, want) {
			t.Errorf("%#x: got %x, want %x", v, got, want)
		}
	}
	if b, _ := EncodeDataTypeSpecifier(1<<21 - 1); !bytes.Equal(b, []byte{0xF7, 0xBF, 0xBF, 0xBF}) {
		t.Errorf("2^21-1: got %x", b)
	}
	if _, err := EncodeDataTypeSpecifier(1 << 21); err == nil {
		t.Error("2^21 accepted")
	}
}

// Spec 2.2.0 §3.3.2, Table "Data Type Specifier Encoding Examples", both
// ways, and the invalid forms the section names.
func TestDataTypeSpecifierPublished(t *testing.T) {
	table := map[uint32]string{
		0x7F: "7f", 0x80: "c280", 0x7FF: "dfbf", 0x800: "e0a080",
		0xFFFF: "efbfbf", 0x10000: "f0908080", 0x1FFFFF: "f7bfbfbf",
		0xD800: "eda080", 0x110000: "f4908080", // values UTF-8 excludes
	}
	for v, h := range table {
		want, _ := hex.DecodeString(h)
		if got, _ := EncodeDataTypeSpecifier(v); !bytes.Equal(got, want) {
			t.Errorf("encode %#x: got %x want %s", v, got, h)
		}
		if got, n, err := DecodeDataTypeSpecifier(append(want, 0x41)); err != nil || got != v || n != len(want) {
			t.Errorf("decode %s: got %#x, %d, %v", h, got, n, err)
		}
	}
	bad := map[string]error{
		"": ErrSpecifierEmpty, "80": ErrSpecifierLead, "f8888080": ErrSpecifierLead, "ff": ErrSpecifierLead,
		"c2": ErrSpecifierTruncated, "e0a0": ErrSpecifierTruncated, "c241": ErrSpecifierCont, "e0a041": ErrSpecifierCont,
		"c080": ErrSpecifierOverlong, "c1bf": ErrSpecifierOverlong, "e09fbf": ErrSpecifierOverlong, "f08fbfbf": ErrSpecifierOverlong,
	}
	for h, want := range bad {
		b, _ := hex.DecodeString(h)
		if _, _, err := DecodeDataTypeSpecifier(b); err != want {
			t.Errorf("decode %q: %v, want %v", h, err, want)
		}
	}
}

func TestPacketContents(t *testing.T) {
	cases := []struct {
		n, frames, lastCount int
	}{
		{1, 1, 3}, {23, 1, 25}, {24, 2, 1}, {25, 2, 2}, {48, 2, 25}, {49, 3, 1}, {823, 33, 25},
	}
	for _, c := range cases {
		data := make([]byte, c.n)
		for i := range data {
			data[i] = byte(i*7 + 1)
		}
		fr, err := PacketContents(data)
		if err != nil {
			t.Fatal(err)
		}
		if len(fr) != c.frames {
			t.Fatalf("n=%d: %d frames, want %d", c.n, len(fr), c.frames)
		}
		var dec []DecodedPacketFrame
		for i, f := range fr {
			if len(f) != 206 {
				t.Fatalf("frame is %d bits", len(f))
			}
			s := EncodePacketFrame(f)
			if len(s.Type2) != 420 || len(s.Type3) != 368 || len(s.Frame) != 384 {
				t.Fatalf("stage lengths %d %d %d", len(s.Type2), len(s.Type3), len(s.Frame))
			}
			d := DecodePacketFrame(s.Frame)
			if !bytes.Equal(d.Type1, f) || d.Distance != 0 || !d.SyncValid {
				t.Fatalf("n=%d frame %d does not round-trip", c.n, i)
			}
			last := i == len(fr)-1
			if d.EOF != last {
				t.Fatalf("EOF wrong")
			}
			if last && d.Counter != c.lastCount || !last && d.Counter != i {
				t.Fatalf("n=%d frame %d counter %d", c.n, i, d.Counter)
			}
			dec = append(dec, d)
		}
		got, ok, err := ReassemblePacket(dec)
		if err != nil || !ok || !bytes.Equal(got, data) {
			t.Fatalf("n=%d: reassembly failed: %v %v", c.n, ok, err)
		}
	}
	if _, err := PacketContents(make([]byte, 824)); err == nil {
		t.Error("824 bytes accepted")
	}
}

func TestBERTFrame(t *testing.T) {
	g := NewPRBS9()
	for i := 0; i < 5; i++ {
		b := g.Bits(BERTBits)
		s := EncodeBERTFrame(b)
		if len(s.Type2) != 402 || len(s.Type3) != 368 {
			t.Fatal("stage lengths")
		}
		d := DecodeBERTFrame(s.Frame)
		if !bytes.Equal(d.Type1, b) || d.Distance != 0 {
			t.Fatalf("frame %d does not round-trip", i)
		}
	}
}

func TestBERTReceive(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	g := NewPRBS9()
	g.Bits(123) // receiver joins mid-sequence
	rx := g.Bits(2000)
	res := BERTReceive(rx)
	// The receiver's LFSR starts empty, so the first good run can start only
	// after 9 bits have been shifted in: sync by bit 9+18 at the latest.
	if !res.Synced || res.Errors != 0 || res.SyncBit < 17 || res.SyncBit > 26 || res.BitsCounted != 2000-1-res.SyncBit {
		t.Fatalf("clean: %+v", res)
	}
	errs := map[int]bool{}
	for len(errs) < 20 {
		errs[100+r.Intn(1800)] = true
	}
	for i := range errs {
		rx[i] ^= 1
	}
	res = BERTReceive(rx)
	if res.Errors != 20 || res.Resyncs != 0 {
		t.Fatalf("20 errors: %+v", res)
	}
}

func TestTransmissions(t *testing.T) {
	lsd := LSD{Dst: 0xFFFFFFFFFFFF, Src: 0x00004B13D106, Type: Type{Stream: true, DataType: 2}.Pack()}
	lsf := lsd.LSFBytes()
	var pl [][]byte
	for i := 0; i < 12; i++ {
		pl = append(pl, bytes.Repeat([]byte{byte(i)}, 16))
	}
	sym := StreamTransmission(lsf, pl, 0)
	if len(sym) != 192*(3+len(pl)) {
		t.Fatalf("%d symbols", len(sym))
	}
	r, err := DecodeTransmission(sym)
	if err != nil || !r.Preamble || !r.EOT || !r.LSFCRCOK || !bytes.Equal(r.LSF, lsf) || !r.EOS || len(r.Payloads) != 12 {
		t.Fatalf("stream: %v %+v", err, r)
	}
	// Late entry from stream frame 3 onwards.
	late := sym[192*(2+3):]
	r, err = DecodeTransmission(late)
	if err != nil || !r.LSFFromLICH || !bytes.Equal(r.LSF, lsf) || r.LSFCompleteFrame != 5 {
		t.Fatalf("late entry: %v %+v", err, r)
	}
	plsf := LSD{Dst: 1, Src: 2, Type: Type{CAN: 3}.Pack()}.LSFBytes()
	data, _ := SMSPacketData("Hello, M17 — ünïcode")
	sym, err = PacketTransmission(plsf, data)
	if err != nil {
		t.Fatal(err)
	}
	r, err = DecodeTransmission(sym)
	if err != nil || !r.PacketComplete || !r.PacketCRCOK || !bytes.Equal(r.PacketData, data) {
		t.Fatalf("packet: %v %+v", err, r)
	}
	sym = BERTTransmission(3)
	r, err = DecodeTransmission(sym)
	if err != nil || len(r.BERT) != 3 || !bytes.Equal(r.BERT[0], NewPRBS9().Bits(197)) {
		t.Fatalf("bert: %v", err)
	}
	if Preamble(SyncBERT)[0] != -3 || sym[0] != -3 {
		t.Fatal("BERT preamble")
	}
}
