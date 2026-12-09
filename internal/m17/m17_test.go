package m17

import (
	"math/rand"
	"reflect"
	"testing"
)

// Spec 2.2.0 §2.6, Table "CRC Test Vectors".
func TestCRCPublishedValues(t *testing.T) {
	all := make([]byte, 256)
	for i := range all {
		all[i] = byte(i)
	}
	cases := []struct {
		name string
		in   []byte
		want uint16
	}{
		{"empty", nil, 0xFFFF},
		{"A", []byte("A"), 0x206E},
		{"123456789", []byte("123456789"), 0x772B},
		{"0x00..0xFF", all, 0x1C31},
	}
	for _, c := range cases {
		if got := CRC16(c.in); got != c.want {
			t.Errorf("%s: got %04X want %04X", c.name, got, c.want)
		}
	}
}

// §2.6: a CRC over the whole 30-byte LSF, CRC included, equals zero.
func TestCRCOverLSFIsZero(t *testing.T) {
	d, _ := EncodeCallsign("N0CALL")
	s, _ := EncodeCallsign("W1AW")
	l := LSD{Dst: d, Src: s, Type: 0x0005}
	if got := CRC16(l.LSFBytes()); got != 0 {
		t.Errorf("CRC over LSF = %04X, want 0", got)
	}
}

// Appendix §A.2 worked example and §A.3 range endpoints.
func TestCallsignPublishedValues(t *testing.T) {
	cases := map[string]uint64{
		"AB1CD":     0x9FDD51,
		"A":         0x1,
		".........": 0xEE6B27FFFFFF,
		"ABC":       0, // filled below
	}
	abc, _ := EncodeCallsign("ABC")
	cases["ABC"] = abc
	for cs, want := range cases {
		got, err := EncodeCallsign(cs)
		if err != nil || got != want {
			t.Errorf("%q: got %X, %v want %X", cs, got, err, want)
		}
	}
	// Trailing spaces do not change the value (§A.2).
	for _, cs := range []string{"ABC ", "ABC      "} {
		if got, _ := EncodeCallsign(cs); got != abc {
			t.Errorf("%q: got %X want %X", cs, got, abc)
		}
	}
	if got, ok := DecodeCallsign(0x9FDD51); !ok || got != "AB1CD" {
		t.Errorf("decode 0x9FDD51 = %q, %v", got, ok)
	}
}

// Spec 2.2.0 Appendix §A.2 rules and the §A.3 "Address Space" table, whose
// hash row runs from "#A" (0xEE6B28000001) to "#........" (0xF46108FFFFFF).
func TestCallsignRules220(t *testing.T) {
	ok := map[string]uint64{
		"#A": 0xEE6B28000001, "#........": 0xF46108FFFFFF, "#a": 0xEE6B28000001,
		"@ALL": AddrBroadcast, "@all": AddrBroadcast, "n0call": 0x00004B13D106,
	}
	for cs, want := range ok {
		if got, err := EncodeCallsign(cs); err != nil || got != want {
			t.Errorf("%q: got %X, %v want %X", cs, got, err, want)
		}
	}
	bad := map[string]error{
		"": ErrCallsignBlank, " ": ErrCallsignBlank, "#": ErrCallsignBlank, "# ": ErrCallsignBlank,
		"N0CALL!": ErrCallsignInvalid, "@ALLX": ErrCallsignInvalid, "##A": ErrCallsignInvalid,
		"ABCDEFGHIJ": ErrCallsignTooLong, "#ABCDEFGHI": ErrCallsignTooLong,
	}
	for cs, want := range bad {
		if got, err := EncodeCallsign(cs); err != want {
			t.Errorf("%q: got %X, %v want %v", cs, got, err, want)
		}
	}
	dec := map[uint64]string{0xEE6B28000001: "#A", 0xF46108FFFFFF: "#........", 0xEE6B28001311: "#ABC"}
	for a, want := range dec {
		if got, ok := DecodeCallsign(a); !ok || got != want {
			t.Errorf("decode %X = %q, %v want %q", a, got, ok, want)
		}
	}
	cats := map[uint64]string{
		0: "reserved", 0xEE6B28000000: "reserved", 0xEE6B28000001: "extended",
		0xF46109000000: "extended", 0xFFFFFFFFFFFE: "extended", 0xFFFFFFFFFFFF: "broadcast",
	}
	for a, want := range cats {
		if got := AddressCategory(a); got != want {
			t.Errorf("category %X = %s want %s", a, got, want)
		}
	}
	for _, a := range []uint64{0xEE6B28000000, 0xF46109000000, AddrBroadcast} {
		if s, ok := DecodeCallsign(a); ok {
			t.Errorf("decode %X = %q, want no text", a, s)
		}
	}
}

// Golay G matrix as printed in Appendix §D (the P part, 12 rows of 12).
var printedP = [12]string{
	"110001110101", "011000111011", "111101101000", "011110110100",
	"001111011010", "110110011001", "011011001101", "001101100111",
	"110111000110", "101010010111", "100100111110", "100011101011",
}

// The printed H = [P^T | I] (Appendix §D).
var printedHPT = [12]string{
	"101001001111", "111101101000", "011110110100", "001111011010",
	"000111101101", "101010111001", "111100010011", "110111000110",
	"011011100011", "100100111110", "010010011111", "110001110101",
}

func TestGolayPrintedHIsTransposeOfP(t *testing.T) {
	for r := 0; r < 12; r++ {
		for c := 0; c < 12; c++ {
			if printedHPT[r][c] != printedP[c][r] {
				t.Errorf("H[%d][%d]=%c but P[%d][%d]=%c", r, c, printedHPT[r][c], c, r, printedP[c][r])
			}
		}
	}
}

// The polynomial-built encoder must agree with the printed G = [I | P].
// Row 1 of G is taken to be the most significant data bit (bit 23).
func TestGolayMatchesPrintedMatrix(t *testing.T) {
	for row := 0; row < 12; row++ {
		data := uint16(1) << uint(11-row)
		var p uint32
		for _, c := range printedP[row] {
			p = p<<1 | uint32(c-'0')
		}
		want := uint32(data)<<12 | p
		if got := GolayEncode(data); got != want {
			t.Errorf("row %d: got %06X want %06X", row+1, got, want)
		}
	}
}

func TestGolayCorrectsThreeDetectsFour(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for trial := 0; trial < 2000; trial++ {
		data := uint16(r.Intn(4096))
		cw := GolayEncode(data)
		perm := r.Perm(24)
		for nerr := 0; nerr <= 4; nerr++ {
			rx := cw
			for _, p := range perm[:nerr] {
				rx ^= 1 << uint(p)
			}
			got, n, ok := GolayDecode(rx)
			if nerr <= 3 && (!ok || got != data || n != nerr) {
				t.Fatalf("data %03X, %d errors: got %03X n=%d ok=%v", data, nerr, got, n, ok)
			}
			if nerr == 4 && ok {
				t.Fatalf("data %03X, 4 errors decoded as %03X", data, got)
			}
		}
	}
}

// Appendix §F: sample rows of the printed interleaver table.
func TestInterleaverPrintedTable(t *testing.T) {
	cases := [][2]int{{0, 0}, {1, 137}, {2, 90}, {3, 227}, {47, 367}, {93, 229}, {185, 321}, {277, 45}, {367, 47}, {366, 278}, {183, 231}}
	for _, c := range cases {
		if got := QPP(c[0]); got != c[1] {
			t.Errorf("pi(%d) = %d want %d", c[0], got, c[1])
		}
	}
	seen := make(map[int]bool)
	for i := 0; i < FrameBits; i++ {
		seen[QPP(i)] = true
	}
	if len(seen) != FrameBits {
		t.Errorf("pi is not a permutation")
	}
}

func TestInterleaverIsInvolution(t *testing.T) {
	for i := 0; i < FrameBits; i++ {
		if QPP(QPP(i)) != i {
			t.Fatalf("pi(pi(%d)) != %d", i, i)
		}
	}
}

func TestPunctureLengths(t *testing.T) {
	cases := []struct {
		n, want int
		p       []byte
	}{{488, 368, P1}, {296, 272, P2}, {420, 368, P3}, {402, 369, P2}}
	for _, c := range cases {
		if got := len(Puncture(make([]byte, c.n), c.p)); got != c.want {
			t.Errorf("%d bits: got %d want %d", c.n, got, c.want)
		}
	}
	if len(P1) != 61 {
		t.Errorf("P1 length %d", len(P1))
	}
}

// §1.2 example: byte 0xB4 is sent as -1, -3, +3, +1.
func TestDibitExample(t *testing.T) {
	got := BitsToSymbols(BytesToBits([]byte{0xB4}))
	if !reflect.DeepEqual(got, []int{-1, -3, +3, +1}) {
		t.Errorf("got %v", got)
	}
}

// §2.4 Table "Frame Specific Sync Bursts" and §1.4.5 EoT symbols.
func TestSyncBurstSymbols(t *testing.T) {
	cases := map[uint16][]int{
		SyncLSF:    {+3, +3, +3, +3, -3, -3, +3, -3},
		SyncBERT:   {-3, +3, -3, -3, +3, +3, +3, +3},
		SyncStream: {-3, -3, -3, -3, +3, +3, -3, +3},
		SyncPacket: {+3, -3, +3, +3, -3, -3, -3, -3},
		EOTPattern: {+3, +3, +3, +3, +3, +3, -3, +3},
	}
	for w, want := range cases {
		if got := BitsToSymbols(UintToBits(uint64(w), 16)); !reflect.DeepEqual(got, want) {
			t.Errorf("%04X: got %v want %v", w, got, want)
		}
	}
	for _, sync := range []uint16{SyncLSF, SyncBERT} {
		p := Preamble(sync)
		first := BitsToSymbols(UintToBits(uint64(sync), 16))[0]
		if p[len(p)-1] != -first {
			t.Errorf("%04X: preamble ends %d, sync starts %d", sync, p[len(p)-1], first)
		}
	}
}

func TestRandomizerInvolution(t *testing.T) {
	in := BytesToBits([]byte("the quick brown fox jumps over the lazy dog......"))[:FrameBits]
	if !reflect.DeepEqual(Randomize(Randomize(in)), in) {
		t.Error("randomize twice != identity")
	}
}

func TestViterbiRoundTrip(t *testing.T) {
	r := rand.New(rand.NewSource(2))
	for trial := 0; trial < 200; trial++ {
		info := make([]byte, 240)
		for i := range info {
			info[i] = byte(r.Intn(2))
		}
		t3 := Puncture(ConvEncode(info), P1)
		// a few well separated errors
		for k := 0; k < 4; k++ {
			t3[20+k*90+r.Intn(20)] ^= 1
		}
		got, _ := ViterbiDecode(Depuncture(t3, P1, 488))
		if !reflect.DeepEqual(got, info) {
			t.Fatalf("trial %d: decode mismatch", trial)
		}
	}
}

func TestLSFRoundTrip(t *testing.T) {
	d, _ := EncodeCallsign("N0CALL")
	s, _ := EncodeCallsign("W1AW")
	l := LSD{Dst: d, Src: s, Type: Type{Stream: true, DataType: 2}.Pack()}
	lsf := l.LSFBytes()
	enc := EncodeLSF(lsf)
	if len(enc.Frame) != 384 || len(enc.Type2) != 488 || len(enc.Type3) != 368 {
		t.Fatalf("lengths %d %d %d", len(enc.Frame), len(enc.Type2), len(enc.Type3))
	}
	dec := DecodeLSF(enc.Frame)
	if !dec.CRCOK || !reflect.DeepEqual(dec.LSF, lsf) || dec.Distance != 0 {
		t.Errorf("decode failed: crc %v dist %d", dec.CRCOK, dec.Distance)
	}
}

func TestStreamRoundTrip(t *testing.T) {
	d, _ := EncodeCallsign("N0CALL")
	s, _ := EncodeCallsign("W1AW")
	lsf := LSD{Dst: d, Src: s, Type: 0x0005}.LSFBytes()
	payload := make([]byte, 16)
	for i := range payload {
		payload[i] = byte(i)
	}
	for cnt := 0; cnt < 6; cnt++ {
		enc := EncodeStreamFrame(lsf, cnt, 0x8000|uint16(cnt), payload)
		if len(enc.Frame) != 384 || len(enc.Type3) != 272 || len(enc.LICHEncoded) != 96 {
			t.Fatalf("lengths")
		}
		dec := DecodeStreamFrame(enc.Frame)
		if dec.LICHCnt != cnt || !reflect.DeepEqual(dec.LICHChunk, lsf[5*cnt:5*cnt+5]) ||
			dec.FN != 0x8000|uint16(cnt) || !reflect.DeepEqual(dec.Payload, payload) {
			t.Errorf("cnt %d: decode mismatch", cnt)
		}
	}
}

func TestTypePackRoundTrip(t *testing.T) {
	ty := Type{Stream: true, DataType: 2, EncType: 1, EncSubtype: 2, CAN: 15, Signed: true}
	if UnpackType(ty.Pack()) != ty {
		t.Error("round trip")
	}
	// Voice stream, CAN 0, no encryption: 0b...0101 = 0x0005.
	if v := (Type{Stream: true, DataType: 2}).Pack(); v != 0x0005 {
		t.Errorf("voice TYPE = %04X", v)
	}
	if v := (Type{CAN: 15}).Pack(); v != 0x0780 {
		t.Errorf("CAN 15 = %04X", v)
	}
}

func TestViterbiClosestPaths(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	info := make([]byte, 240)
	for i := range info {
		info[i] = byte(r.Intn(2))
	}
	t2 := ConvEncode(info)
	// Error-free: exactly one path at distance 0.
	if n := ViterbiClosestPaths(Depuncture(Puncture(t2, P1), P1, 488)); n != 1 {
		t.Errorf("clean input: %d closest paths, want 1", n)
	}
	// Erase everything: every one of the 2^240 inputs is at distance 0,
	// so the count saturates.
	all := make([]byte, 488)
	for i := range all {
		all[i] = Erased
	}
	if n := ViterbiClosestPaths(all); n < 1<<20 {
		t.Errorf("all erased: %d closest paths, want a saturated count", n)
	}
}

// Brute force on short inputs: count every input whose codeword is at the
// minimum distance, and compare with the trellis count.
func TestViterbiClosestPathsBruteForce(t *testing.T) {
	r := rand.New(rand.NewSource(4))
	const n = 10
	ties := 0
	for trial := 0; trial < 300; trial++ {
		info := make([]byte, n)
		for i := range info {
			info[i] = byte(r.Intn(2))
		}
		rx := ConvEncode(info)
		for k := 0; k < 1+r.Intn(5); k++ {
			rx[r.Intn(len(rx))] ^= 1
		}
		if r.Intn(2) == 0 {
			rx = Depuncture(Puncture(rx, P2), P2, len(rx))
		}
		best, count := 1<<30, 0
		for v := 0; v < 1<<n; v++ {
			cw := ConvEncode(UintToBits(uint64(v), n))
			d := 0
			for i := range cw {
				if rx[i] != Erased && rx[i] != cw[i] {
					d++
				}
			}
			switch {
			case d < best:
				best, count = d, 1
			case d == best:
				count++
			}
		}
		got := ViterbiClosestPaths(rx)
		_, dist := ViterbiDecode(rx)
		if got != count || dist != best {
			t.Fatalf("trial %d: trellis %d paths at %d, brute force %d at %d", trial, got, dist, count, best)
		}
		if count > 1 {
			ties++
		}
	}
	if ties == 0 {
		t.Error("no ties exercised; the test is too weak")
	}
	t.Logf("%d of 300 trials had more than one closest path", ties)
}
