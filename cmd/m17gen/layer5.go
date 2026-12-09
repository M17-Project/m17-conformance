package main

import (
	"encoding/binary"
	"fmt"
	"log"
	"maps"
	"math"
	"slices"

	"github.com/M17-Project/m17-conformance/internal/m17"
	"github.com/M17-Project/m17-conformance/internal/vector"
)

// Layer 5: baseband samples, the modulating signal of the 4FSK transmitter
// (spec 2.2.0 §1.1-1.3, §1.5). See investigations/phase-3-baseband.md.

var bbSecs = []string{sec4FSK, secDibit, sec4FSKGen, secTx}

// padSymbols of silence before and after every transmission.
const padSymbols = 10

// bbTx is a Layer 3 transmission reused at Layer 5.
type bbTx struct {
	id       string
	sym      []int
	inputs   map[string]any // tx_encode inputs
	expected map[string]any // tx_decode outputs
	stages   []string
	secs     []string
	ann      map[string]any
}

func bbTransmissions() []bbTx {
	var out []bbTx

	lsf := lsfByID("voice-basic")
	pl := streamPayloads(12)
	sym := m17.StreamTransmission(lsf, pl, 0)
	r, err := m17.DecodeTransmission(sym)
	if err != nil {
		log.Fatal(err)
	}
	out = append(out, bbTx{
		id: "voice", sym: sym,
		inputs: map[string]any{"mode": "stream", "lsf": vector.FromBytes(lsf), "payloads": bytesList(pl)},
		expected: map[string]any{"lsf": vector.FromBytes(r.LSF), "lsf_crc_ok": true,
			"fns": fnList(r.FNs), "payloads": bytesList(r.Payloads), "eos": true},
		stages: []string{"lsf", "lsf_crc_ok", "fns", "payloads", "eos"},
		secs:   []string{secStreamMode, secStream},
		ann:    map[string]any{"layer3_vector": "tx/encode/voice-12-frames"},
	})

	plsf := lsfByID("packet-basic")
	var data []byte
	for _, c := range packetCases() {
		if c.id == "sms-typical" {
			data = c.data
		}
	}
	psym, err := m17.PacketTransmission(plsf, data)
	if err != nil {
		log.Fatal(err)
	}
	out = append(out, bbTx{
		id: "packet", sym: psym,
		inputs: map[string]any{"mode": "packet", "lsf": vector.FromBytes(plsf), "data": vector.FromBytes(data)},
		expected: map[string]any{"lsf": vector.FromBytes(plsf), "lsf_crc_ok": true,
			"packet_complete": true, "packet_crc_ok": true, "packet_data": vector.FromBytes(data)},
		stages: []string{"lsf", "lsf_crc_ok", "packet_complete", "packet_crc_ok", "packet_data"},
		secs:   []string{secPacketMode, secPacket},
		ann:    map[string]any{"layer3_vector": "tx/encode/packet-sms-typical"},
	})

	bsym := m17.BERTTransmission(4)
	br, err := m17.DecodeTransmission(bsym)
	if err != nil {
		log.Fatal(err)
	}
	out = append(out, bbTx{
		id: "bert", sym: bsym,
		inputs:   map[string]any{"mode": "bert", "frames": 4},
		expected: map[string]any{"bert_contents": bitsList(br.BERT)},
		stages:   []string{"bert_contents"},
		secs:     []string{secBERTMode, secBERT},
		ann:      map[string]any{"layer3_vector": "tx/encode/bert-4-frames", "note": prbsInitNote},
	})
	return out
}

func (g *generator) layer5() {
	g.rrcTables()
	txs := bbTransmissions()
	for _, tx := range txs {
		g.bbReceiver(tx)
		g.bbTransmitter(tx)
	}
	for _, tx := range txs[:2] {
		g.bbInterop(tx)
	}
}

var bbRates = []int{48000, 24000}
var bbSpans = []int{8, 16}

// rrcTables publishes the generator's filter taps (REQUIREMENTS.md asks for
// them). Spec 2.2.0 §1.3 bounds the filters' magnitude response, which
// these taps meet (TestRRCResponseMask), but not the tap formula or gain
// (F-017, F-018).
func (g *generator) rrcTables() {
	type table struct {
		SampleRate int       `json:"sample_rate"`
		SpanSyms   int       `json:"span_symbols"`
		Taps       []float64 `json:"taps"`
	}
	doc := struct {
		Description string  `json:"description"`
		Alpha       float64 `json:"alpha"`
		Tables      []table `json:"tables"`
	}{
		Description: "Root-raised-cosine taps used by the generator (spec 2.2.0 §1.3, alpha 0.5), centred, " +
			"normalised so that the sum of squares equals the samples per symbol: the transmitter's filter followed " +
			"by the receiver's, scaled by 1/(samples per symbol), is a raised cosine with peak 1. Rounded to 12 decimals. " +
			"Every table meets the magnitude response limits of spec 2.2.0 §1.3 (within 0.5 dB of the ideal RRC to 2.4 kHz, at least 40 dB down from 4.8 kHz). See FINDINGS.md F-017 and F-018.",
		Alpha: m17.RRCAlpha,
	}
	for _, rate := range bbRates {
		for _, span := range bbSpans {
			taps := m17.NewPulse(rate, span).Taps()
			for i := range taps {
				taps[i] = math.Round(taps[i]*1e12) / 1e12
			}
			doc.Tables = append(doc.Tables, table{rate, span, taps})
		}
	}
	g.files["baseband/rrc-taps.json"] = marshal(doc)
}

// f32 encodes samples as raw little-endian float32.
func f32(y []float64) []byte {
	b := make([]byte, 4*len(y))
	for i, v := range y {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(float32(v)))
	}
	return b
}

// selfCheck decodes the generated samples with the reference receiver and
// returns what it recovered.
func selfCheck(y []float64, rate int, tx bbTx) (m17.TxMeasurement, bool) {
	m := m17.MeasureTx(y, rate, tx.sym)
	if !m.Found {
		return m, false
	}
	return m, slices.Equal(m.Symbols, tx.sym)
}

func bbInputs(file string, rate, n int) map[string]any {
	return map[string]any{"samples_file": file, "sample_rate": rate, "samples": n, "unit": "hz"}
}

func bbAnn(tx bbTx, b m17.Baseband, n int) map[string]any {
	ann := map[string]any{}
	for k, v := range tx.ann {
		ann[k] = v
	}
	ann["format"] = "raw little-endian float32, mono, instantaneous frequency deviation in Hz"
	ann["filter"] = fmt.Sprintf("RRC alpha 0.5, span %d symbols, %d taps (baseband/rrc-taps.json)", b.Pulse.Span, len(b.Pulse.Taps()))
	ann["padding"] = fmt.Sprintf("%d symbol periods of silence before and after", padSymbols)
	ann["first_symbol_centre_s"] = (float64(padSymbols) + b.Phase) / m17.SymbolRate
	ann["symbols"] = len(tx.sym)
	ann["duration_s"] = float64(n) / float64(b.Pulse.SampleRate)
	return ann
}

// bbReceiver: clean transmissions a conforming transmitter may send, at
// either sample rate, filter span and symbol phase. A receiver must decode
// them all.
func (g *generator) bbReceiver(tx bbTx) {
	for _, rate := range bbRates {
		for _, span := range bbSpans {
			for _, ph := range []float64{0, 0.25, 0.5} {
				b := m17.Baseband{Pulse: m17.NewPulse(rate, span), PadSymbols: padSymbols, Phase: ph}
				y := b.Modulate(tx.sym)
				if _, ok := selfCheck(y, rate, tx); !ok {
					log.Fatalf("baseband %s %d/%d/%v: reference receiver does not recover the symbols", tx.id, rate, span, ph)
				}
				id := fmt.Sprintf("baseband/decode/%s-%dk-span%d-p%03d", tx.id, rate/1000, span, int(ph*100))
				file := id + ".f32"
				g.files[file] = f32(y)
				ann := bbAnn(tx, b, len(y))
				ann["symbol_phase"] = ph
				g.add(&vector.Vector{
					ID: id, Layer: 5, Mode: "decode", Op: "baseband_decode",
					SpecSections: append(slices.Clone(bbSecs), tx.secs...),
					Description: fmt.Sprintf("Clean %s transmission as baseband at %d Hz (%g samples per symbol), RRC span %d symbols, "+
						"first symbol %g of a symbol period after a sample. All within what spec 2.2.0 §1.3 allows; a receiver must decode it.",
						tx.id, rate, float64(rate)/m17.SymbolRate, span, ph),
					Tags:               []string{"baseband", tx.id},
					Inputs:             bbInputs(file, rate, len(y)),
					Expected:           tx.expected,
					Stages:             tx.stages,
					Required:           tx.stages,
					DecoderExpectation: "exact",
					Annotations:        ann,
				})
			}
		}
	}
}

type impairment struct {
	id, desc string
	imp      m17.Impairments
}

// signed names a signed value in an id: plus250, minus2000.
func signed(v float64) string {
	if v < 0 {
		return fmt.Sprintf("minus%d", int(-v))
	}
	return fmt.Sprintf("plus%d", int(v))
}

func impairments() []impairment {
	var out []impairment
	for _, f := range []float64{-2000, -1000, -500, -250, 250, 500, 1000, 2000} {
		out = append(out, impairment{"offset-" + signed(f) + "hz",
			fmt.Sprintf("carrier frequency offset of %+g Hz (a constant %+g Hz after the discriminator)", f, f),
			m17.Impairments{FreqOffsetHz: f}})
	}
	for _, p := range []float64{-2000, -500, -100, 100, 500, 2000} {
		out = append(out, impairment{"clock-" + signed(p) + "ppm",
			fmt.Sprintf("transmitter symbol clock %+g ppm (%.4f symbols/s)", p, m17.SymbolRate*(1+p*1e-6)),
			m17.Impairments{ClockPPM: p}})
	}
	for _, d := range []float64{0.8, 0.9, 1.1, 1.2} {
		out = append(out, impairment{fmt.Sprintf("deviation-x%03d", int(math.Round(d*100))),
			fmt.Sprintf("deviation scaled by %g (outer symbols at ±%g Hz)", d, 3*m17.HzPerUnit*d),
			m17.Impairments{DevScale: d}})
	}
	out = append(out, impairment{"inverted", "inverted polarity (+3 is a negative deviation), as some radios' discriminator outputs are. Spec 2.2.0 §1.5 fixes the polarity and says such hardware shall compensate; a receiver cannot detect it from the signal",
		m17.Impairments{Invert: true}})
	for i, s := range []float64{20, 15} {
		out = append(out, impairment{fmt.Sprintf("noise-%ddb", int(s)),
			fmt.Sprintf("white Gaussian noise added to the baseband, Es/N0 %g dB at the matched filter output (a sanity check, not a sensitivity test)", s),
			m17.Impairments{SNRdB: s, Seed: uint64(5000 + i)}})
	}
	return out
}

// bbInterop: differences between real conforming radios that the spec does
// not bound (FINDINGS.md F-019). Judged only as "decoded correctly, or not
// at all"; results are for information. Both sample rates, because receivers
// take one or the other (OpenRTX and MMDVM sample at 24 kHz) and resampling
// in an adapter would add a step that is not the implementation's.
func (g *generator) bbInterop(tx bbTx) {
	for _, rate := range bbRates {
		g.bbInteropRate(tx, rate)
	}
}

// interopExpected adds to a transmission's expected outputs what it does not
// carry, so that no_wrong_data can catch a receiver that delivers it: a
// packet transmission has no stream frames, a stream has no packet.
func interopExpected(tx bbTx) (map[string]any, []string) {
	exp := maps.Clone(tx.expected)
	stages := slices.Clone(tx.stages)
	if _, ok := exp["fns"]; !ok {
		exp["fns"], exp["payloads"] = []int{}, []any{}
		stages = append(stages, "fns", "payloads")
	}
	if _, ok := exp["packet_complete"]; !ok {
		exp["packet_complete"] = false
		stages = append(stages, "packet_complete")
	}
	return exp, stages
}

func (g *generator) bbInteropRate(tx bbTx, rate int) {
	expected, stages := interopExpected(tx)
	for _, im := range impairments() {
		b := m17.Baseband{Pulse: m17.NewPulse(rate, 8), PadSymbols: padSymbols, Imp: im.imp}
		y := b.Modulate(tx.sym)
		m, ok := selfCheck(y, rate, tx)
		id := fmt.Sprintf("baseband/interop/%s-%dk-%s", tx.id, rate/1000, im.id)
		file := id + ".f32"
		g.files[file] = f32(y)
		ann := bbAnn(tx, b, len(y))
		ann["impairment"] = im.desc
		ref := "recovers every symbol"
		if !ok {
			ref = fmt.Sprintf("%d symbol errors", m.SymbolErrors)
		}
		ann["reference_receiver"] = ref + " (data-aided; FINDINGS.md F-019)"
		v := &vector.Vector{
			ID: id, Layer: 5, Mode: "decode", Op: "baseband_decode",
			SpecSections: append(append(slices.Clone(bbSecs), secTolerance), tx.secs...),
			Description: fmt.Sprintf("%s transmission at %d kHz with %s. The spec sets no tolerance for this, so the receiver "+
				"may deliver all of it, part of it or none of it, but everything it delivers must be right "+
				"(no_wrong_data; FINDINGS.md F-021).", tx.id, rate/1000, im.desc),
			Tags:     []string{"baseband", "interop", tx.id},
			Inputs:   bbInputs(file, rate, len(y)),
			Expected: expected,
			Stages:   stages,
			// Nothing is required: missing output is not wrong data.
			Required:           []string{},
			DecoderExpectation: "no_wrong_data",
			Annotations:        ann,
		}
		if im.imp.SNRdB != 0 {
			s := int64(im.imp.Seed)
			v.Seed = &s
		}
		g.add(v)
	}
}

func fptr(v float64) *float64 { return &v }

// Transmitter tolerances. Spec 2.2.0 §1.5: symbol rate ±100 ppm, deviation
// ±5% (so 760 to 840 Hz per unit), fixed polarity. The others are this
// project's (N1ADJ, 2026-12-05). Reported, not judged: hz_per_unit depends on
// the Hz per sample unit the adapter reports, which the harness cannot check
// (FINDINGS.md F-017).
var txTolerances = map[string]vector.Range{
	"symbol_errors":   {Max: fptr(0)},
	"polarity":        {Min: fptr(1)},
	"hz_per_unit":     {Min: fptr(760), Max: fptr(840)},
	"rms_error":       {Max: fptr(0.05)},
	"out_of_band":     {Max: fptr(0.01)},
	"symbol_rate_ppm": {Min: fptr(-100), Max: fptr(100)},
}

// bbTransmitter: the implementation writes its own baseband for a Layer 3
// transmission; the harness measures it with the reference receiver.
func (g *generator) bbTransmitter(tx bbTx) {
	in := map[string]any{"sample_rate": 48000}
	for k, v := range tx.inputs {
		in[k] = v
	}
	g.add(&vector.Vector{
		ID: "baseband/encode/" + tx.id, Layer: 5, Mode: "encode", Op: "baseband_encode",
		SpecSections: append(append(slices.Clone(bbSecs), secTolerance), tx.secs...),
		Description: "The implementation's transmitter baseband for the " + tx.id + " transmission (sample_rate is a preference; " +
			"the adapter reports the rate it used). The harness passes it through the reference receiver (RRC matched filter, " +
			"timing found by correlation with the expected symbols) and reports each measurement against the tolerances: " +
			"symbol rate, deviation and polarity from spec 2.2.0 §1.5, the rest this project's.",
		Tags:     []string{"baseband", "transmitter", tx.id},
		Inputs:   in,
		Expected: map[string]any{"symbols": tx.sym},
		Stages:   []string{"symbols"}, Required: []string{"symbols"},
		Tolerances: txTolerances,
		Annotations: map[string]any{
			"layer3_vector": tx.ann["layer3_vector"],
			"measurements": "symbol_errors: decisions that differ from the expected symbols; polarity: +1 if +3 is a positive deviation; " +
				"hz_per_unit: fitted deviation per symbol unit (spec §1.2: 800 Hz); rms_error: RMS error of the matched-filter samples " +
				"from the fitted levels, as a fraction of the outer level; out_of_band: fraction of power above 3600 Hz, the band edge " +
				"of an alpha 0.5 RRC at 4800 symbols/s; symbol_rate_ppm: fitted symbol rate error.",
		},
	})
}
