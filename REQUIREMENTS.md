# m17-conformance: M17 Conformance Test Vectors — Requirements

Status: draft, with N1ADJ's decisions of 2026-12-03 (section 11)
Date: 2026-12-03

## 1. Purpose

Build a set of reference test vectors and a test harness so that any M17
implementation can check that it encodes and decodes the protocol the same way
as every other implementation.

Several independent implementations now exist or are in progress: OpenRTX,
m17-gateway, the M17 Project's MMDVM forks, libm17, MSPOT, and three efforts on
RadioFoundry, including a clean-room implementation written only from the public
specification. Each is mostly tested against itself. One has already shipped a
transmitter whose signal another radio sometimes fails to decode. These vectors
exist to catch that class of bug before it reaches the air.

## 2. Ground rules

1. **The specification is the only authority.** Derive every constant, table,
   bit order and algorithm from the current released M17 specification
   (https://spec.m17project.org), not the 2.x or 3.0 drafts. Record the spec version and section for each
   one in the code and in the vector metadata.
2. **Don't trust this document's numbers.** Where this document gives a value,
   it is a hint to locate the right spec section. If it disagrees with the
   spec, the spec wins; note the disagreement in `FINDINGS.md`.
3. **Clean room.** Write the generator from the specification. Do not copy code
   from GPL implementations (libm17, OpenRTX, Codec2-mod). The vectors must be
   usable by permissively licensed clean-room projects.
4. **Cross-check, don't copy.** After generating, compare outputs against at
   least one other implementation (libm17 is the natural reference) by running
   it as a separate program. Reading its source to resolve a disagreement is not
   allowed; ask N1ADJ instead.
5. **Disagreements are findings, not bugs to paper over.** When the generator
   and another implementation disagree, do not change either to make them
   match. Record it in `FINDINGS.md`: the vector, both outputs, the spec text,
   and which reading looks right. Spec ambiguities go there too, as candidate
   spec issues.
6. **Licence.** Vector data: CC0. Generator and harness code: MIT.
7. **Projects must feel safe using it.** This is the point of rules 3, 4 and 6.
   Keep a provenance record that shows how every vector was made: which spec
   section it came from, that the generator was written from the spec, and that
   other implementations were only run as separate programs, never read. The
   README carries this as a "Provenance" section.

## 3. Scope

### In scope

- RF-layer encoding and decoding as defined in the specification:
  - Link Setup Frame (LSF), stream frames, packet frames, BERT frames
  - Preambles, sync words, End of Transmission (EOT)
  - Supporting algorithms: CRC, callsign encoding, Golay coding, convolutional
    coding and Viterbi decoding, puncturing, interleaving, randomization
- Packet application payloads the spec defines, starting with SMS (text
  messages).
- Bit-level and symbol-level vectors (required) and baseband sample vectors
  (phase 2).
- A harness that runs an implementation against the vectors and reports
  results.

### Out of scope for now

- Codec 2 vocoder output. Voice payloads are treated as opaque 128-bit blocks.
  (A separate Codec 2 bit-exactness set may follow; see Phase 4.)
- Encryption algorithms. Vectors may set encryption TYPE fields, but no
  encrypted payloads are generated.
- The M17 internet (reflector) protocol. Candidate for a later phase.
- Audio quality, RF performance and sensitivity measurements.

## 4. Vector layers

Each layer builds on the one below. An implementation can claim conformance
layer by layer.

### Layer 1: building blocks (unit vectors)

One vector set per algorithm, each with inputs and expected outputs:

| Block | Minimum cases |
| --- | --- |
| CRC-16 | The spec's published check values (empty input, "A", "123456789", bytes 0x00–0xFF), plus every LSF in the Layer 2 set |
| Callsign encode/decode | Shortest and longest valid callsigns; every character in the alphabet; suffixes such as `/P`; the broadcast address; reserved address ranges; invalid characters (expected: rejected) |
| Golay(24,12) | All-zeros, all-ones, single-bit patterns; decode with 0 to 3 bit errors (corrected) and 4 errors (reported as uncorrectable, or the spec's defined behaviour) |
| Convolutional encoder | Each frame type's input length, including the flush bits |
| Puncturing | Each puncture pattern the spec defines (LSF, stream, packet) |
| Viterbi decoder | Clean input; input with errors at increasing density up to and past the correction limit |
| Interleaver | Identity check: a single set bit at each of the 368 positions |
| Randomizer (decorrelator) | All-zeros input, so the output is the sequence itself |

### Layer 2: frame vectors (bits)

For each frame type, from field values to the 384 transmitted bits (sync word
plus the 368-bit encoded payload), with every intermediate stage recorded so a
failing implementation can find where it diverges:

`fields → packed bits → CRC → encoded → punctured → interleaved → randomized → + sync`

| Frame | Cases |
| --- | --- |
| LSF | Voice stream; packet; voice and data; each defined TYPE combination (data type, encryption type and subtype, CAN values 0 and 15); META all-zero and non-zero; broadcast destination |
| Stream frame | The six LICH chunks of a given LSF, with the LICH counter 0 to 5; frame numbers 0, 1, 0x7FFF and the last-frame flag; payload all-zero, all-ones and a counting pattern |
| Packet frame | Single-frame packet; multi-frame packet up to the maximum length; last-frame flag and byte count; packet CRC |
| BERT | The PRBS sequence frames the spec defines |
| EOT and preambles | Both preamble types; EOT |

### Layer 3: transmissions (symbols)

Complete transmissions as 4FSK symbol sequences (values −3, −1, +1, +3), using the
spec's dibit-to-symbol mapping:

- Voice transmission: preamble, LSF, N stream frames, EOT.
- Packet transmission: preamble, LSF, packet frames, EOT. Include SMS messages of
  1 character, a typical length, the maximum length, and non-ASCII UTF-8.
- Late entry: a voice transmission starting mid-stream, so the receiver has to
  rebuild the LSF from LICH chunks. Expected output: the reassembled LSF and the
  frame where it becomes complete.

### Layer 4: decoder robustness

Inputs a receiver should handle in a defined way. Each vector states the
expected behaviour:

- Bit errors injected after encoding, at known positions and densities, below
  and above what the FEC can correct. Expected: corrected output, or an error
  flag.
- LSF with a bad CRC. Expected: rejected.
- Packet with a bad packet CRC. Expected: rejected, not delivered as text.
- TYPE values the spec marks reserved. Expected: the spec's defined handling,
  or "must not decode as voice" where the spec says so.
- Truncated transmissions (no EOT, missing last frame).

### Layer 5: baseband (phase 2)

Sample files for receivers that start from audio or IQ:

- Symbols shaped with the root-raised-cosine filter the spec defines, at
  48 kHz. Also 24 kHz, because some radio implementations demodulate at that
  rate. Document the filter taps used.
- The same transmissions with impairments: added white noise at stated SNRs,
  frequency offset, symbol-timing offset, deviation scaled ±10% and ±20%, and
  inverted polarity.
- Format: raw little-endian float32, mono, with a JSON sidecar giving sample
  rate, filter, gain and impairments.

### Optional profile: V2.x compatibility proposal

If N1ADJ's backward-compatible TYPE proposal is adopted, add vectors for its two
escape mechanisms: Data Type 00 with an extended payload type, and encryption
subtype 11 with self-typed META. The expected behaviour for a receiver that
only knows V2.0 is that it must fail safe, for example by not playing the
stream as voice. Keep these in a separate, clearly labelled profile until the
proposal is accepted.

## 5. Vector format

- One JSON file per vector, plus binary files for Layer 5.
- Each vector records:
  - `id` (stable, for example `lsf/voice-basic-001`)
  - `spec_version` and `spec_sections`
  - `description`
  - `inputs` (named fields)
  - `expected` (named outputs, including every intermediate stage for Layers 1
    and 2)
  - `decoder_expectation` for Layer 4 (for example `reject`, `flag_error`,
    `corrected`)
  - `cross_checked_with` (list of implementations and versions it matched)
- Bit arrays: lowercase hex strings, most significant bit first, with the bit
  length stated alongside where it isn't a multiple of 8.
- Symbol sequences: arrays of integers.
- Publish a JSON Schema for the format and validate every vector against it in
  CI.
- A top-level `manifest.json` lists every vector with its layer and tags.

## 6. Generator

- Written in Go, building on N1ADJ's M17 library (github.com/jancona/m17)
  where its code is fit for purpose. Where the library and the spec disagree,
  record a finding and follow the spec.
- Deterministic: the same inputs always produce identical vector files.
  Randomized cases (noise, error positions) use fixed, recorded seeds.
- `go generate` (or a `make vectors` target) regenerates the whole set. CI
  checks that the committed vectors match a fresh generation.

## 7. Harness

A command-line tool that checks an implementation against the vectors.

- **Adapter interface.** An implementation provides a small adapter program
  that reads a vector's inputs on stdin as JSON and writes its outputs on
  stdout as JSON. This works for C, C++, Go, Python and firmware tested on a
  host build. Document it with one worked example adapter.
- **Modes:**
  - `encode`: the adapter produces bits or symbols from field inputs; the
    harness compares them with the expected outputs, stage by stage where the
    adapter provides stages.
  - `decode`: the adapter decodes bits, symbols or baseband; the harness
    compares the decoded fields and the decoder behaviour.
- **Selection** by layer, frame type, tag or vector ID.
- **Report:** per-vector pass or fail; for failures, the first stage that
  differs and the first differing bit; a summary per layer. Output as
  human-readable text and as JSON.
- Exit status non-zero on any failure, so projects can run it in CI.

## 8. Deliverables

1. The vector set (Layers 1–4 first) with manifest and schema.
2. The generator.
3. The harness, with a reference adapter for N1ADJ's Go library and one for
   libm17, run as separate programs.
4. `README.md`: what the vectors cover, how to run the harness, how to write an
   adapter, and a "Provenance" section (see rule 7).
5. `FINDINGS.md`: every disagreement and spec ambiguity found.
6. CI: schema validation, regeneration check, and harness runs for the
   reference adapters.

## 9. Acceptance criteria

- Every Layer 1–4 vector traces to a spec version and section.
- The generator reproduces the spec's own published examples exactly (for
  example the CRC check values).
- The Go reference adapter passes every vector, or every failure is explained
  in `FINDINGS.md`.
- The libm17 adapter has been run, and every difference from the vectors is
  recorded in `FINDINGS.md`.
- A new implementation can go from cloning the repository to a first harness
  run by following the README alone.

## 10. Phasing

1. **Phase 1:** Layer 1, Layer 2 (LSF and stream frames), harness with the Go
   adapter.
2. **Phase 2:** Layer 2 packet and BERT frames, Layer 3, Layer 4, libm17
   adapter, first `FINDINGS.md` review with N1ADJ.
3. **Phase 3:** Layer 5 baseband, impairments.
4. **Phase 4 (separate decision):** Codec 2 3200 bit-exactness vectors, the
   reflector protocol, and the V2.x profile if the proposal is adopted.

Stop for review with N1ADJ at the end of each phase.

## 11. Decisions

1. **Repository:** `m17-conformance`. Start at github.com/jancona/m17-conformance,
   and move to the M17-Project organization at the first release. Keep paths, module names and
   links easy to change; avoid hard-coding the owner where you can.
   *Done (2026-12-09): the repo is `M17-Project/m17-conformance` and the Go
   module path is `github.com/M17-Project/m17-conformance`; see
   `investigations/move-to-m17-project.md`.*
2. **Licences:** CC0 for vector data, MIT for generator and harness code.
3. **Target spec:** the current released specification. Work on 2.x is under
   way; its additions go in the optional V2.x profile until released.
4. **libm17 cross-checking:** allowed, under rule 4: run it as a separate
   program, never read its source. Record this in the provenance section.
5. **Reviewers of `FINDINGS.md` before it goes public:** N1ADJ first, then
   likely SP5WWP, IU2KWO, and Ryan (turnrye) from OpenRTX. Do not publish
   findings or open issues on other projects without N1ADJ's approval.

## 12. Open questions

1. Deferred: whether to invite outside implementers (for example the
   RadioFoundry M17 efforts) to run the harness before the first release.
   N1ADJ will decide when Phase 2 is done. Until then, the harness is used
   only with the reference adapters.
