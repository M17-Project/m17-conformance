# Phase 3: Layer 5 baseband, reading and plan

Spec 2.1.1 (pinned `9ae2874d`), Physical Layer chapter, read 2026-12-04.
Nothing else in the spec mentions sampling, filtering, receivers or noise.

## What the spec fixes

| Item | Value | Section |
| --- | --- | --- |
| Symbol rate | 4800 symbols/s (9600 bit/s) | §1.1 |
| Modulation | 4FSK, deviation index h = 1/3, 9 kHz channel | §1.1 |
| Symbol to deviation | +3 → +2.4 kHz, +1 → +0.8 kHz, −1 → −0.8 kHz, −3 → −2.4 kHz | §1.2 table |
| Pulse shaping | RRC, alpha = 0.5, at the transmitter before FM and again at the receiver after FM demodulation | §1.3 |
| Sample rate | 10 samples per symbol (48 kHz) *recommended* | §1.3 |
| Filter span | *should* be at least 8 symbols (81 taps at 48 kHz) | §1.3 |
| Framing | preamble, sync burst, payload, EoT (already in Layer 3) | §1.4 |

## What it leaves open (findings)

- **F-017:** the filter gain, and whether the deviation table applies at the
  transmitter (where RRC alone gives intersymbol interference) or after the
  receiver's matched filter.
- **F-018:** the tap formula, truncation and windowing; 48 kHz is only
  recommended; 24 kHz is not mentioned. Baseband encode output therefore
  can't be judged sample for sample.
- **F-019:** no receiver requirements at all: sensitivity, frequency or clock
  tolerance, polarity.

## Goal (N1ADJ, 2026-12-05)

Layer 5 tests conformance for interoperability, not implementation quality.
Two questions only: does a receiver decode every signal a conforming
transmitter may send, and does a transmitter send a signal every conforming
receiver can decode? Noise performance is quality (the spec sets none,
F-019), so it is not a focus.

## Plan

### 1. Signal format

- Files hold the modulating signal: what goes into the FM modulator at a
  transmitter, and what comes out of the discriminator at a receiver. Real
  float32 little-endian, mono, one `.f32` file per vector plus the JSON
  vector as its sidecar.
- Unit: instantaneous frequency deviation in **Hz**, the unit of the §1.2
  table. Under the F-017 reading (b), the receiver's matched RRC returns
  ±800 Hz and ±2400 Hz at symbol centres.
- Each file has 10 symbol periods of silence (0 Hz) before and after the
  transmission, so filter transients are complete.

### 2. Reference filter (generator)

Standard RRC impulse response, alpha 0.5, odd length, no window, scaled so
the sum of squares equals the samples per symbol, so TX RRC then RX RRC
(scaled by 1/sps) is a raised cosine with peak 1 at any sample rate.
(Implemented: unit energy alone would make the Hz scale depend on the
sample rate.)
Taps published as vectors (`baseband/rrc/*`) and unit-tested: symmetry,
energy, and the raised cosine's zero crossings at other symbol instants
within a stated tolerance (the truncation error).

### 3. Receiver vectors (`baseband_decode`, judged)

Clean transmissions that a conforming transmitter may send. Expected outputs
are the Layer 3 `tx_decode` ones (LSF, FNs, payloads; packet data; BERT
contents), `decoder_expectation: exact`.

| Variant | Values | Why it is conforming |
| --- | --- | --- |
| Sample rate | 48 kHz (10 sps), 24 kHz (5 sps) | §1.3 only recommends 48 kHz |
| Filter span | 8 symbols; 16 symbols | §1.3 "at least 8" |
| Symbol phase | first symbol at 0, 0.25, 0.5 of a symbol after a sample | always arbitrary in practice |

On the Layer 3 voice (12 frames), packet (SMS) and BERT transmissions.
About 3 × 2 × 2 × 3 = 36 vectors, a few MB.

### 4. Interoperability vectors (`baseband_decode`, reported)

Differences between real conforming radios that the spec does not bound.
`decoder_expectation: no_wrong_data` (anything may be lost, nothing delivered
may be wrong; first `corrected_or_reject`, changed by N1ADJ's decision on
F-021) and tagged `interop`; the harness reports a table of pass/reject/wrong per
impairment and level. These become evidence for the F-017/F-019 spec issues.

| Impairment | Levels |
| --- | --- |
| Frequency offset (a DC offset after the discriminator) | ±250, ±500, ±1000, ±2000 Hz |
| Symbol clock error | ±100, ±500, ±2000 ppm |
| Deviation scale | ×0.8, ×0.9, ×1.1, ×1.2 |
| Inverted polarity | one per transmission |
| Noise (audio domain, Gaussian, Es/N0 at the matched filter) | 20 dB, 15 dB only (about 0.001% and 1% symbol errors), as a sanity check that decoders do not need a perfect signal. 12 dB (5% symbol errors) was dropped as a quality test |

At 48 and 24 kHz, voice and packet transmissions: 84 vectors. (First 48 kHz
only; 24 kHz added for the OpenRTX adapter, whose demodulator takes 24 kHz.)

### 5. Transmitter checks (`baseband_encode`, reported with a stated tolerance)

The adapter writes its implementation's baseband (Hz, its own sample rate,
stated in the output) for a Layer 3 `tx_encode` input. The harness passes it
through the reference receiver (RRC matched filter, symbol timing found by
correlation with the known symbols, sampled at symbol centres) and checks:

| Check | Tolerance (stated, not from the spec) |
| --- | --- |
| Symbols: every decision equals the Layer 3 expected symbol | exact |
| Polarity: +3 is a positive deviation | exact |
| Deviation scale: fitted Hz per symbol unit | 800 Hz ±10% (720-880) |
| Symbol accuracy: RMS error of the samples from the fitted levels | ≤ 5% of the outer level |
| Shaping: power above 3.6 kHz (the RRC band edge, (1+alpha)·2400) | ≤ 1% of the total |
| Symbol rate: fitted rate | 4800 ±100 ppm |

Results are `info`, never `fail`, until the spec gives tolerances; the report
lists each measured value against its tolerance. The tolerances are recorded
in the vector so they can change without changing the method.

### 6. Harness and adapters

- `baseband_decode` inputs: `samples_file` (path relative to `vectors/`),
  `sample_rate`, `unit: "hz"`. Outputs: as `tx_decode`.
- `baseband_encode` inputs: as `tx_encode`, plus `output_file` (a path the
  harness chooses). Outputs: `sample_rate`.
- New judge for transmitter checks in the harness (MIT). The reference
  receiver lives in `internal/m17` and is unit-tested on the generator's own
  output, which must measure exactly 800 Hz, 0 symbol errors and RMS error
  near 0.
- go-m17: its modem code modulates and demodulates samples; adapter work
  after the generator is committed, as before. libm17: the header exports
  RRC tap tables and float-symbol decoders but no sync or timing recovery;
  it may support `baseband_encode` (its `gen_*` output through its RRC
  taps) and skip decoding.

### 7. Dropped

- RF-domain noise (FM modulation, IF filter, discriminator in the generator):
  measures quality, and adds test-bench assumptions the spec does not make.
- A sweep of noise levels.
- IQ files. Can be added later without changing the format.

### 8. Spec issues to raise (after review)

F-017 (what the deviation table measures, filter gain) and F-019 (frequency,
clock and deviation tolerances; polarity) are the interoperability gaps;
section 4 and 5 results will support them.
