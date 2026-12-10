# m17-conformance

Reference test vectors and a test harness for the M17 digital radio protocol.
Any M17 implementation can use them to check that it encodes and decodes the
RF layer the same way as every other implementation.

- **Spec:** M17 2.2.0 (`spec/PIN`), https://spec.m17project.org. Vectors
  follow the current pin only; the last vectors for 2.1.1 are at the tag
  `spec-2.1.1`.
- **Status:** 986 vectors in five layers: building blocks, frames (LSF,
  stream, packet, BERT), whole transmissions, decoder robustness, and
  baseband samples. They are cross-checked against go-m17, libm17, OpenRTX,
  pyM17, m17rt and MMDVMHost (below). Not covered yet: the reflector
  protocol and the proposed V2.x additions.
- **Licences:** vector data CC0 (`vectors/LICENSE`); code MIT (`LICENSE`).
- **Maintainer:** started by N1ADJ (Jim Ancona) in 2026 and maintained by him
  in the M17 Project. Issues and pull requests are welcome here; see
  [CONTRIBUTING.md](CONTRIBUTING.md) first.

## What the vectors cover

| Layer | Op | Mode | Vectors | What |
| --- | --- | --- | --- | --- |
| 1 | `crc16` | encode | 25 | Spec check values, every Layer 2 LSD, LSF residue |
| 1 | `callsign_encode` | encode | 20 | Spec examples, alphabet coverage, suffixes, spaces |
| 1 | `callsign_decode` | decode | 23 | Round trips and the address-space categories (extended addresses are recorded, not judged) |
| 1 | `golay24_encode` | encode | 16 | Zeros, ones, every single data bit, patterns |
| 1 | `golay24_decode` | decode | 42 | 0 to 3 errors (corrected), 4 errors (flagged) |
| 1 | `conv_encode` | encode | 16 | LSF, stream, packet and BERT input lengths |
| 1 | `puncture` | encode | 12 | P1, P2, P3 (and P2 on BERT length) |
| 1 | `viterbi_decode` | decode | 24 | Clean, isolated errors, random errors past the limit |
| 1 | `interleave` / `deinterleave` | both | 370 | A single set bit at each of the 368 positions, plus random |
| 1 | `randomize` / `derandomize` | both | 4 | All-zero input gives the sequence itself |
| 1 | `bits_to_symbols` / `symbols_to_bits` | both | 14 | Spec example, sync bursts, EoT pattern |
| 1 | `data_type_specifier` | encode | 9 | One- to four-byte encodings at each length boundary, up to 2^21−1 |
| 1 | `prbs9` | encode | 1 | Two periods (1022 bits) from the initial state (see F-013) |
| 2 | `lsf_encode` / `lsf_decode` | both | 40 | 20 LSFs: voice, data, voice+data, packet, CAN, META types, encryption types, signed, broadcast |
| 2 | `stream_encode` / `stream_decode` | both | 38 | Two superframes, FN boundaries, end-of-stream flag, payload patterns |
| 2 | `preamble`, `eot` | encode | 3 | Both preambles, the EoT marker |
| 2 | `sms_encode` | encode | 5 | SMS Application Packet Data: one character, typical, UTF-8, two frames, maximum length |
| 2 | `packet_encode` / `packet_decode` | both | 22 | Packet data to frame contents and back: SMS cases, raw data of 23 to 823 bytes at frame-count boundaries, a four-byte specifier |
| 2 | `packet_frame_encode` / `packet_frame_decode` | both | 44 | Single packet frames from those packets: first, middle and last frames, counters 0, 1, 31, EOF with various byte counts |
| 2 | `bert_encode`, `bert_frame_encode` / `bert_frame_decode` | both | 11 | PRBS9 frame contents, BERT frames |
| 3 | `tx_encode` / `tx_decode` | both | 21 | Whole transmissions as symbols: voice, packet (SMS and raw), BERT; late entry from LICH 0, 2 and 5 |
| 4 | `lsf_decode` | decode | 22 | LSF with isolated and burst bit errors, and bad CRCs |
| 4 | `stream_decode` | decode | 7 | Stream frames with errors in the LICH and payload; uncorrectable LICH must be flagged |
| 4 | `packet_frame_decode` | decode | 8 | Packet frames with bit errors |
| 4 | `tx_decode` | decode | 15 | Bad packet CRC, missing or extra frames, no EoT, cut-off transmissions, reserved TYPE values |
| 4 | `bert_receive` | decode | 5 | BERT receiver: sync, joining mid-sequence, error counts |
| 5 | `baseband_decode` | decode | 36 | Clean baseband from conforming transmitters: 48 and 24 kHz, RRC span 8 and 16, three symbol phases; voice, packet, BERT |
| 5 | `baseband_decode` | decode | 84 | Interoperability (tag `interop`), at 48 and 24 kHz: frequency offset, clock error, deviation scale, inverted polarity, light noise. `no_wrong_data`: anything may be lost, nothing delivered may be wrong; the spec sets no tolerances (F-019, F-021) |
| 5 | `baseband_encode` | encode | 3 | The implementation's transmitter baseband, measured against stated tolerances; reported, not judged |

Layer 2 encode vectors record every stage, so a failing implementation can see
where it first diverges:

```
LSF:    fields → crc → type1 → type2 (conv) → type3 (P1) → type4 (interleave) → randomized → frame (+ sync) → symbols
Stream: lich → lich_encoded (Golay) ┐
        type1 (FN + payload) → type2 → type3 (P2) ┴→ combined → type4 → randomized → frame → symbols
```

The Type 1 to Type 4 names are the spec's bit types (2.2). Packet and BERT
frames follow the same path with P3 and P2 puncturing.

Layer 4 vectors where the spec does not say what a receiver should do are
marked `unspecified`: every implementation's output is recorded, none is
judged. `FINDINGS.md` lists the open questions; closed and fixed ones are in
`FINDINGS-closed.md`.

## Quick start

Requires Go 1.26 or later (the go-m17 adapter's library needs it; the generator and harness need only 1.24).

```bash
git clone https://github.com/M17-Project/m17-conformance.git
```

```bash
cd m17-conformance && make harness
```

```bash
./bin/m17harness run -adapter ./bin/adapter-go-m17
```

That runs every vector against the reference adapter for
`github.com/jancona/m17` and prints the failures and a summary by layer.
To test your own implementation, write an adapter (below) and pass it with
`-adapter`.

## Running the harness

```
m17harness run -adapter PATH [selection] [-v] [-json FILE] [-record FILE] [-j N] [-timeout D] [-- adapter args]
m17harness list [selection]
```

Selection (all optional, combined with AND):

| Flag | Example | Meaning |
| --- | --- | --- |
| `-layer` | `-layer 1,2` | Layers |
| `-mode` | `-mode decode` | `encode` or `decode` |
| `-op` | `-op lsf_encode,crc16` | Operations |
| `-tag` | `-tag published` | Vectors with any of these tags |
| `-id` | `-id 'lsf/*'` | ID globs; a trailing `*` matches across `/` |
| `-vectors` | `-vectors path/to/vectors` | Vector directory (default `vectors`) |

Each result is one of:

- **pass**: every output the adapter gave matches, and every required output
  was given.
- **fail**: an output differs, or a required output is missing. The report
  names the first stage that differs and the first differing bit or element.
- **skip**: the adapter replied `unsupported`.
- **error**: the adapter crashed, timed out, or replied with an error.
- **info**: the vector's decoder behaviour is `unspecified`; outputs are
  recorded in the JSON report but not judged.

The exit status is 1 if anything failed or errored, so the harness can run in
CI. `-json` writes the full report, including the first mismatch for each
failure. `-record` writes the list of passing vector IDs to a cross-check
file (see `crosscheck/`).

This project's CI runs go-m17 and libm17 with `ci/no-regressions.sh`, which
fails only if a vector recorded as passing in `crosscheck/<name>.json` fails
now. Vectors an implementation already fails are findings, not CI failures.

## Writing an adapter

An adapter is a small program, in any language, that connects the harness to
your implementation. The harness starts it once per vector, writes one JSON
request to its stdin, and reads one JSON response from its stdout.

Request:

```json
{"protocol": 1, "id": "crc16/published-ascii-a", "op": "crc16", "mode": "encode",
 "inputs": {"data": {"hex": "41", "bits": 8}}}
```

Response, one of:

```json
{"outputs": {"crc": {"hex": "206e", "bits": 16}}}
{"unsupported": "why this op is not available"}
{"error": "what went wrong"}
```

Run with `-info`, the adapter prints
`{"implementation": "name", "version": "x.y.z"}`. The harness uses this in
reports and cross-check records.

Rules:

- Return outputs only from your implementation. If it has no function for an
  op, reply `unsupported` rather than reimplementing the step in the adapter;
  otherwise a pass says nothing about your code.
- Return as many stages as you can. Only the vector's `required` outputs must
  be present; the others are compared when given and help locate failures.
- Extra output keys are ignored. An implementation that refuses its input
  says so with `"rejected": "reason"`, which shows up in the JSON report.
  Vectors whose input the spec says must be refused (for example a callsign
  with a character outside the alphabet) expect `"rejected": true` and pass on
  any non-empty reason.

### Values

- **Bit sequences** are `{"hex": "...", "bits": N}`: lowercase hex, most
  significant bit first, zero-padded on the right to whole bytes, with `bits`
  the number of meaningful bits. The harness compares bit by bit and accepts
  uppercase hex.
- **Symbols** are arrays of integers: −3, −1, +1, +3.
- Strings, integers and booleans are plain JSON.

### Ops

| Op | Inputs | Outputs (stages, in order; **required** in bold) |
| --- | --- | --- |
| `crc16` | `data` bits | **`crc`** (16 bits) |
| `callsign_encode` | `callsign` string | **`address`** (48 bits), or **`rejected`** for input the spec says to refuse |
| `callsign_decode` | `address` (48 bits) | **`category`** (`reserved`, `standard`, `extended`, `broadcast`), **`callsign`** (Standard and hash addresses only, no trailing spaces; a hash address as `#` and its characters) |
| `golay24_encode` | `data` (12 bits) | **`codeword`** (24 bits: data, 11 check bits, parity) |
| `golay24_decode` | `codeword` (24 bits) | `data` (12 bits), `uncorrectable` (bool); which are required depends on the vector |
| `conv_encode` | `type1` bits | **`type2`**: the encoder appends the 4 flush bits itself |
| `puncture` | `type2` bits, `pattern` (`P1`, `P2`, `P3`) | **`type3`** |
| `viterbi_decode` | `type3` bits, `pattern`, `type1_bits` (int) | **`type1`**: depuncture, decode, drop the flush bits |
| `interleave` | `bits` (368) | **`interleaved`** |
| `deinterleave` | `bits` (368) | **`deinterleaved`** |
| `randomize` | `bits` (368) | **`randomized`** |
| `derandomize` | `bits` (368) | **`derandomized`** |
| `bits_to_symbols` | `bits` | **`symbols`** |
| `symbols_to_bits` | `symbols` | **`bits`** |
| `preamble` | `next_sync` (`lsf` or `bert`) | **`symbols`** (192) |
| `eot` | none | `bits` (384), **`symbols`** (192) |
| `lsf_encode` | `dst`, `src` (48 bits each), `type` (16), `meta` (112) | `crc`, `type1` (240), `type2` (488), `type3` (368), `type4`, `randomized`, **`frame`** (384, sync first), `symbols` (192) |
| `lsf_decode` | `frame` (384 bits, sync first) | `type4` (derandomized), `type3` (deinterleaved), `type1` (240), **`dst`**, **`src`**, **`type`**, **`meta`**, `crc`, **`crc_ok`** (bool) |
| `stream_encode` | `lsf` (240 bits), `lich_cnt` (0-5), `fn` (16 bits), `payload` (128 bits) | `lich` (48), `lich_encoded` (96), `type1` (144), `type2` (296), `type3` (272), `combined` (368), `type4`, `randomized`, **`frame`**, `symbols` |
| `stream_decode` | `frame` (384 bits) | `lich_ok` (bool: every LICH Golay word decoded; required by `flag_error` vectors), `type4`, `combined`, `lich` (48), **`lich_cnt`**, **`lich_chunk`** (40), `type1` (144), **`fn`** (16), **`payload`** (128) |
| `data_type_specifier` | `value` (int) | **`bytes`** |
| `data_type_specifier_decode` | `bytes` (a specifier, perhaps followed by payload) | **`value`** (int), `length` (bytes in the specifier), or **`rejected`** for a byte sequence that does not follow the layout |
| `prbs9` | `count` (int) | **`bits`**, starting from the initial state |
| `sms_encode` | `text` string | **`data`**: Application Packet Data (specifier, text, NUL) without the CRC |
| `packet_encode` | `data` (Application Packet Data) | `crc` (16), `contents` (list of 206-bit frame contents), **`frames`** (list of 384-bit frames) |
| `packet_decode` | `frames` (list of 384-bit frames) | **`complete`** (EOF frame seen), **`crc_ok`**, **`data`** (without the CRC) |
| `packet_frame_encode` | `chunk` (200 bits), `eof` (bool), `counter` (int) | `type1` (206), `type2` (420), `type3` (368), `type4`, `randomized`, **`frame`**, `symbols` |
| `packet_frame_decode` | `frame` (384 bits) | `type4`, `type3`, `type1`, **`chunk`**, **`eof`**, **`counter`** |
| `bert_encode` | `frames` (int) | `contents` (list of 197-bit contents), **`frames`** |
| `bert_frame_encode` | `type1` (197 bits) | `type2` (402), `type3` (368), `type4`, `randomized`, **`frame`**, `symbols` |
| `bert_frame_decode` | `frame` (384 bits) | `type4`, `type3`, **`type1`** (197) |
| `bert_receive` | `bits` (received bit stream) | **`synced`**, **`errors`** |
| `tx_encode` | `mode` (`stream`, `packet`, `bert`); `lsf` and `payloads` (stream), `lsf` and `data` (packet), or `frames` (BERT) | **`symbols`**: preamble to EoT |
| `tx_decode` | `symbols` | `lsf`, `lsf_crc_ok`, `lsf_complete_frame` (late entry), `fns`, `payloads`, `eos`, `packet_complete`, `packet_crc_ok`, `packet_data`, `bert_contents`; which are required depends on the vector |
| `baseband_decode` | `samples_file` (absolute path; the harness resolves it), `sample_rate`, `samples` (count), `unit` (`hz`) | as `tx_decode` |
| `baseband_encode` | as `tx_encode`, plus `sample_rate` (a preference) and `output_file` (a path chosen by the harness) | **`sample_rate`** actually used. Write the baseband to `output_file` |

#### Baseband (Layer 5)

Sample files are raw little-endian float32, mono: the modulating signal of
the FM transmitter, which is also the receiver's discriminator output, in
**Hz of instantaneous deviation** (spec §1.2: symbol +1 is +800 Hz, +3 is
+2400 Hz). Each file has 10 symbol periods of silence before and after.
The generator's RRC filter (alpha 0.5) is normalised so that a matched RRC
returns ±800 and ±2400 Hz at symbol centres; its taps are in
`vectors/baseband/rrc-taps.json` (FINDINGS.md F-017, F-018).

For `baseband_encode`, the harness passes the adapter's file through a
reference receiver: RRC matched filter, symbol timing and rate found by
correlation with the expected symbols, and a least-squares fit. It reports
`symbol_errors`, `polarity`, `hz_per_unit`, `offset_hz`, `rms_error`,
`out_of_band` (power above 3.6 kHz) and `symbol_rate_ppm` against the
vector's `tolerances`. The spec gives no tolerances, so these are this
project's and the result is always `info`.

An implementation that states no deviation for its output can report its
samples in its own unit: the adapter returns `"unit": "s16"` (say) with
`sample_rate`. The harness then reports the level and offset in that unit
(`s16_per_unit`, `offset_s16`) and does not compare level, offset or
polarity with the Hz tolerances, since they depend on hardware the
implementation does not describe.

The go-m17 adapter runs Layer 5 through the library's baseband API (v0.10.5
on), in Hz at the vectors' rates; [`adapters/go-m17/baseband.go`](adapters/go-m17/baseband.go)
shows how a Hz-native implementation is wired up.

[`adapters/go-m17/main.go`](adapters/go-m17/main.go) is a complete worked
example. It is a separate Go module so that the generator never depends on the
library it tests.

### libm17

[`adapters/libm17`](adapters/libm17) links libm17 with cgo, so it is
GPL-2.0-or-later (its own `LICENSE`); nothing else in this repository links
it. It builds libm17 from a commit of a local clone, never the clone's working
tree:

```bash
make libm17 LIBM17_SRC=/path/to/libm17 LIBM17_REV=HEAD
```

```bash
make run-libm17
```

### OpenRTX

[`adapters/openrtx`](adapters/openrtx) links OpenRTX's M17 code with cgo, so
it is GPL-3.0-or-later (its own `LICENSE`). `make openrtx` unpacks a commit
of a local clone (default the pinned `95f7c420`) into `bin/openrtx/` and
compiles the M17 sources, `core/crc.c` and `core/dsp.cpp` with
`-DPLATFORM_LINUX`, as the interface survey describes. A small C++ shim
(`shim.cpp`) wraps the classes; it was written from the M17 headers only.

```bash
make openrtx OPENRTX_SRC=/path/to/OpenRTX
```

```bash
make run-openrtx
```

- **Receive:** `Demodulator` takes s16 at 24 kHz, so 48 kHz receive vectors
  are skipped. The headers give no input level. The adapter converts Hz to
  s16 at 4 units per Hz by default (`-scale`), and every clean 24 kHz
  vector decodes from 0.05 to 9 units per Hz; above about 9.5 the samples
  clip. `-invert` sets `invertPhase`.
- **Transmit:** `Modulator` writes native-endian s16 at 48 kHz to the fixed
  file `/tmp/m17_output.raw` on this build. The adapter holds a lock file
  while it uses it, since the harness runs vectors in parallel, and reports
  the samples as `"unit": "s16"`.
- Ops OpenRTX has no entry point for are skipped (FINDINGS.md, "Not
  findings"); results are in F-301 to F-305.

### pyM17

[`adapters/pym17`](adapters/pym17) imports pyM17, so it is AGPL-3.0-or-later
(its own `LICENSE`). `make adapter-pym17` installs a commit of a local clone
(default the pinned `3c00348a`, 0.3.1) into a venv under `bin/pym17/` and writes
`bin/adapter-pym17`, which runs the adapter with that venv's Python.

```bash
make run-pym17 PYM17_SRC=/path/to/pyM17
```

- pyM17 was ported from libm17 (its README), so agreement between them is
  not independent.
- **Transmit:** `phy.modulate` at 48 or 24 kHz, reported as `"unit":
  "symbol"`. **Receive** is skipped: pyM17 leaves symbol timing recovery to
  the caller.
- Results are in FINDINGS-closed.md: F-401 (fixed in 0.3.1) and F-402 (fixed in 0.3.3).

### m17rt

[`adapters/m17rt`](adapters/m17rt) is a Rust crate (MIT) using the `m17core`
crate of m17rt at the commit pinned in its `Cargo.toml`.

```bash
make run-m17rt
```

- Only CRC, callsigns and 48 kHz baseband are reachable: m17core's coding
  steps are internal to its modem, which works on samples.
- **Receive:** `SoftDemodulator`, then `SoftTnc` for whole packets. Input is
  scaled to i16 at 3739/800 units per Hz by default (`-scale`), the level of
  m17rt's own transmitter.
- **Transmit:** `SoftTnc` and `SoftModulator` with a simulated sound card,
  reported as `"unit": "s16"`.
- Results are in FINDINGS.md F-501.

### MMDVMHost

[`adapters/mmdvmhost`](adapters/mmdvmhost) links MMDVMHost's M17 classes, so
it is GPL-2.0-only (its own `LICENSE`). MMDVMHost is a Linux program, so the
adapter is built and run in a Linux VM: `make adapter-mmdvmhost` unpacks a
commit of a local clone (default the pinned `c6d0a9f7`) into
`bin/mmdvmhost/`, compiles it in the VM over ssh, and writes
`bin/adapter-mmdvmhost`, which runs the VM binary over ssh. It expects a UTM
VM (`VM_NAME`, default `bookworm`) that shares `~/projects` at the same path
under the home directory, with g++, libmosquitto and nlohmann/json, and Go
under `~/sdk/go1.27.4`.

```bash
make run-mmdvmhost MMDVMHOST_SRC=/path/to/MMDVMHost
```

- **Layer 1:** CRC, callsigns, Golay and the three punctured Viterbi
  decoders.
- **Layer 2 encoding:** LSF, stream and packet frames, through
  `CM17Control`. The adapter plays the part of M17Gateway on localhost: it
  sends MMDVMHost a network stream or packet, in the M17 Internet Interface
  draft's datagram format (`M17-Project/M17_inet`), and judges the frames
  queued for the modem.
- **Receiving is skipped:** `CM17Control` reports what it receives only as
  whole streams and packets on the network, which the frame-level vectors do
  not give it, and symbols are the modem's job.
- Results are in FINDINGS.md F-601 to F-606.

## Vector format

One JSON file per vector, at `vectors/<id>.json`, listed in
`vectors/manifest.json`. `schema/vector.schema.json` and
`schema/manifest.schema.json` define the format, and `make check` validates
every file against them.

| Field | Meaning |
| --- | --- |
| `id` | Stable identifier, also the file path, e.g. `lsf/encode/voice-basic` |
| `layer`, `mode`, `op` | Layer (1-5), `encode` or `decode`, operation |
| `spec_version`, `spec_sections` | Spec version and the sections (with titles) the vector depends on |
| `description`, `tags` | For people and for selection |
| `inputs` | Sent to the adapter unchanged |
| `expected` | Outputs to compare |
| `stages` | `expected` keys in processing order |
| `required` | Keys the adapter must return |
| `decoder_expectation` | Decode vectors: `exact`, `corrected`, `flag_error`, `reject`, `corrected_or_reject` (either recover the data or reject it, but never return wrong data as good), `no_wrong_data` (deliver all, part or none of it, but everything delivered must be right; in a voice stream a repeat of the frame before counts as concealment: interop vectors, F-021, F-305) or `unspecified` |
| `alternatives` | Optional list of other acceptable results; the vector passes if every key of one alternative matches |
| `tolerances` | For measured results (`baseband_encode`): accepted `min`/`max` per measurement |
| `seed` | Seed for any randomized part (error positions, random data, noise) |
| `annotations` | Human-readable notes: callsigns, TYPE fields, error positions. Adapters must not use them |
| `cross_checked_with` | Implementations and versions whose output matched |

## Regenerating

```bash
make vectors
```

```bash
make check
```

Baseband sample files and the RRC table are listed in the manifest's
`data_files` with their sizes and SHA-256. Samples are rounded to 1/1024 Hz
so the files are byte-identical on every platform (checked on arm64 and
amd64).

`make vectors` regenerates `vectors/` from `cmd/m17gen`. Output is
deterministic: random data and error positions use fixed seeds, recorded in
each vector. `make check` runs `go vet`, the unit tests (which check the
generator against every value the spec publishes), schema validation, and a
check that the committed vectors equal a fresh generation.

To refresh a cross-check record after a reference adapter changes:

```bash
./bin/m17harness run -adapter ./bin/adapter-go-m17 -record crosscheck/go-m17.json
```

Then run `make vectors` so the vectors' `cross_checked_with` fields are
updated.

## Provenance

Projects with any licence must be able to use these vectors safely. So:

1. **Written from the spec only.** The generator (`internal/m17`,
   `cmd/m17gen`) was written from the text, tables and equations of M17 spec
   2.1.1 (commit `9ae2874d`) and updated for 2.2.0 (commit `02ea095d`). Every constant and algorithm carries a comment
   naming its spec section, and every vector lists the sections it depends on.
2. **No GPL code.** The spec's own code listings are GPLv2; none was copied or
   transliterated. No code from libm17, OpenRTX, Codec 2 or any other
   implementation was read or used in the generator.
3. **Checked against the spec first.** Unit tests check the generator against
   every value the spec publishes, and the generator refuses to run if it
   disagrees with one. All of them passed before any other implementation was
   consulted.
4. **Other implementations only as separate programs.** Cross-checks run each
   implementation through its adapter, a separate executable talking JSON. The
   adapter for `github.com/jancona/m17` (Apache-2.0) was written after the
   generator was committed, and no expected value was changed afterwards.
   For the libm17 adapter only its README and public header were read; for
   the OpenRTX adapter, only its M17 headers and `core/crc.h`; for pyM17 and
   m17rt, only their READMEs and generated API docs; for MMDVMHost, its
   README and M17 headers.
5. **Disagreements are recorded, not hidden.** Where an implementation and the
   generator disagree, neither is changed to match; the difference goes to
   `FINDINGS.md`.

`PROVENANCE.md` has the full log: sources, what was read and when, commit
hashes, and every cross-check run.

## Repository layout

```
spec/PIN            the spec version and commit the vectors follow
internal/m17/       clean-room M17 RF layer (MIT)
internal/vector/    vector format, schema tests
cmd/m17gen/         the generator
cmd/m17harness/     the harness
adapters/go-m17/    adapter for github.com/jancona/m17 (own Go module)
adapters/libm17/    adapter for libm17 (GPL-2.0-or-later, cgo)
adapters/openrtx/   adapter for OpenRTX's M17 code (GPL-3.0-or-later, cgo)
adapters/pym17/     adapter for pyM17 (AGPL-3.0-or-later, Python)
adapters/m17rt/     adapter for m17rt's m17core (MIT, Rust)
adapters/mmdvmhost/ adapter for MMDVMHost (GPL-2.0-only, cgo, runs in a VM)
crosscheck/         recorded cross-check results, read by the generator
schema/             JSON Schemas
vectors/            the vectors (CC0) and manifest.json
FINDINGS.md         disagreements and spec ambiguities
FINDINGS-closed.md  findings that were closed or fixed
PROVENANCE.md       provenance log
CONTRIBUTING.md     clean-room rules for contributors
```
