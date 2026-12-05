# Phase 3: Layer 5 baseband, reading and proposals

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

## Proposals (need N1ADJ's decisions)

1. **Signal domain.** Files hold the FM *discriminator output* (what a radio's
   9600-baud data port gives), real float32 LE mono, as REQUIREMENTS.md says.
   Units: symbol units after the TX RRC (±1/±3 at the ideal sample points
   once the receiver's RRC is applied), with 800 Hz per unit stated in the
   sidecar. *Alternative:* also generate complex IQ files (FM modulated),
   which is where noise is physically added; see 3.
2. **Filter.** Standard RRC impulse response, alpha 0.5, span 8 symbols,
   odd length (81 taps at 48 kHz, 41 at 24 kHz), no window, unit energy
   (F-017 reading (b)). Taps written to `vectors/baseband/rrc-48k.json` and
   `rrc-24k.json` and checked by unit tests (symmetry, energy, raised-cosine
   zero crossings within a stated tolerance).
3. **Noise / SNR.** Two options:
   - (a) Gaussian noise added to the discriminator output, SNR stated as
     Es/N0 in the matched-filter domain. Simple and exactly defined, but not
     what a radio sees: real FM demodulator noise is not Gaussian and has a
     threshold.
   - (b) FM-modulate to complex baseband, add complex Gaussian noise at a
     stated C/N in a stated bandwidth (e.g. 9 kHz), then discriminate.
     Physically realistic; the discriminator becomes part of the generator,
     so it has to be written and documented too.
   I recommend (b) for the noise vectors and (a) not at all, but (a) is less
   work.
4. **Impairments** (values to confirm):
   - Noise: C/N (or Es/N0) in steps, e.g. 30, 20, 15, 12, 10, 8 dB.
   - Frequency offset: after the discriminator this is a DC offset. ±100,
     ±250, ±500, ±1000 Hz (2.5 ppm at 440 MHz is about 1.1 kHz).
   - Symbol timing: the first sample at a fraction of a symbol (0.1, 0.25,
     0.5), and a symbol clock error of ±100 and ±500 ppm.
   - Deviation: ×0.8, ×0.9, ×1.1, ×1.2.
   - Inverted polarity.
   - Each on the Layer 3 voice, packet and BERT transmissions, with fixed
     noise seeds and padding (silence) before and after.
5. **Judging (F-019).** Clean baseband at either rate: `exact`, the same
   expected outputs as the Layer 3 `tx_decode` vectors. Impaired:
   `corrected_or_reject`; the harness also reports a pass rate per
   impairment and level, for information.
6. **Transport.** Samples are binary, so the harness passes the adapter the
   file path (`inputs.samples_file`, relative to `vectors/`) and the sidecar
   fields (`sample_rate`, `gain`, ...) inline. New op `baseband_decode`.
7. **Size.** 48 kHz float32 is 192 kB per second. With around 3 transmissions
   × 2 rates × 25 impairment levels × about 0.6 s, the set is about 15-20 MB.
   Fine for git, or keep large files out with a size budget.

## Adapters

- go-m17: has modem code that demodulates from samples (read for the adapter
  only after the generator is committed).
- libm17: the public header exports RRC tap tables (`rrc_taps_10_poly`,
  `rrc_taps_5_poly`) and float-symbol decoders, but no sync search or timing
  recovery as far as the header shows. Probably skips most baseband vectors.
