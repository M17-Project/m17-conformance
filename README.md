# m17-conformance

Reference test vectors and a test harness for the M17 digital radio protocol.
Any M17 implementation can use them to check that it encodes and decodes the
RF layer the same way as every other implementation.

- **Spec:** M17 2.1.1 (`spec/PIN`), https://spec.m17project.org
- **Status:** Phase 1 (Layer 1 building blocks; Layer 2 LSF, stream frames,
  preambles and EoT). Packet and BERT frames, whole transmissions, decoder
  robustness and baseband samples follow in later phases.
- **Licences:** vector data CC0 (`vectors/LICENSE`); code MIT (`LICENSE`).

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
| 2 | `lsf_encode` / `lsf_decode` | both | 40 | 20 LSFs: voice, data, voice+data, packet, CAN, META types, encryption types, signed, broadcast |
| 2 | `stream_encode` / `stream_decode` | both | 38 | Two superframes, FN boundaries, end-of-stream flag, payload patterns |
| 2 | `preamble`, `eot` | encode | 3 | Both preambles, the EoT marker |

Layer 2 encode vectors record every stage, so a failing implementation can see
where it first diverges:

```
LSF:    fields → crc → type1 → type2 (conv) → type3 (P1) → type4 (interleave) → randomized → frame (+ sync) → symbols
Stream: lich → lich_encoded (Golay) ┐
        type1 (FN + payload) → type2 → type3 (P2) ┴→ combined → type4 → randomized → frame → symbols
```

The Type 1 to Type 4 names are the spec's bit types (2.2).

## Quick start

Requires Go 1.26 or later (the go-m17 adapter's library needs it; the generator and harness need only 1.24).

```bash
git clone https://github.com/jancona/m17-conformance.git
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
- Extra output keys are ignored. A decoder that rejects its input can say so in
  an extra key (for example `"rejected": "reason"`), which shows up in the
  JSON report.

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
| `callsign_encode` | `callsign` string | **`address`** (48 bits) |
| `callsign_decode` | `address` (48 bits) | **`category`** (`reserved`, `standard`, `extended`, `broadcast`), **`callsign`** (standard addresses only, no trailing spaces) |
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
| `stream_decode` | `frame` (384 bits) | `type4`, `combined`, `lich` (48), **`lich_cnt`**, **`lich_chunk`** (40), `type1` (144), **`fn`** (16), **`payload`** (128) |

[`adapters/go-m17/main.go`](adapters/go-m17/main.go) is a complete worked
example. It is a separate Go module so that the generator never depends on the
library it tests.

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
| `decoder_expectation` | Decode vectors: `exact`, `corrected`, `flag_error`, `reject` or `unspecified` |
| `seed` | Seed for any randomized part (error positions, random data) |
| `annotations` | Human-readable notes: callsigns, TYPE fields, error positions. Adapters must not use them |
| `cross_checked_with` | Implementations and versions whose output matched |

## Regenerating

```bash
make vectors
```

```bash
make check
```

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
   2.1.1 (commit `9ae2874d`). Every constant and algorithm carries a comment
   naming its spec section, and every vector lists the sections it depends on.
2. **No GPL code.** The spec's own code listings are GPLv2; none was copied or
   transliterated. No code from libm17, OpenRTX, Codec 2 or any other
   implementation was read or used.
3. **Checked against the spec first.** Unit tests check the generator against
   every value the spec publishes, and the generator refuses to run if it
   disagrees with one. All of them passed before any other implementation was
   consulted.
4. **Other implementations only as separate programs.** Cross-checks run each
   implementation through its adapter, a separate executable talking JSON. The
   adapter for `github.com/jancona/m17` (Apache-2.0) was written after the
   generator was committed, and the generator was not changed afterwards.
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
crosscheck/         recorded cross-check results, read by the generator
schema/             JSON Schemas
vectors/            the vectors (CC0) and manifest.json
FINDINGS.md         disagreements and spec ambiguities
PROVENANCE.md       provenance log
```
