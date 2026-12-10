# Provenance log

How every vector in this repository was made. The README's "Provenance"
section summarises this file. Append to it whenever a new source is used or
another implementation is run.

## Sources

| Source | Licence | Used for | How |
| --- | --- | --- | --- |
| M17 specification 2.1.1, `M17-Project/M17_spec` commit `9ae2874d8bd44e2d32fae85f7650a23f6bcee5d3` (`spec/PIN`) | GFDL 1.3 (text), GPLv2 (code listings) | Every constant, table and algorithm in `internal/m17` and every expected value | Read as text. Prose, tables and equations only; see "Code listings" below |
| M17 specification 2.2.0, `M17-Project/M17_spec` commit `02ea095dfb87112cf12aa0a24d6f20b8b8430719` (`spec/PIN` from 2026-12-09) | GFDL 1.3 (text), GPLv2 (code listings) | The 2.2.0 changes to constants, algorithms and expected values | As for 2.1.1. The changes came from M17_spec PR 185, written by N1ADJ with Claude from this project's findings and reviewed by SP5WWP; the generator follows the merged text, not the drafts |
| `REQUIREMENTS.md` | Project document | What to cover | Its numbers were treated as hints, never as values |
| `github.com/jancona/m17` v0.10.3 (commit `8059410`), then v0.10.4 (`ce1aa7b`) | Apache-2.0 | Reference adapter `adapters/go-m17` only | Source read to write the adapter, **after** the generator was committed; run as a separate program |
| libm17 (`M17-Project/libm17`) commit `5b3ea2f` (local clone), then upstream `master` `49c3010` (fetched into the clone 2026-12-03), `6da6f3d` and `c749bb4` (1.4.5, 2026-12-09) | GPL-2.0-or-later | `adapters/libm17` only (GPL, own module) | `README.md` and the public header `m17.h` read for signatures; no `.c` file, internal header, test or example opened. Built from the commit with `git archive` (`make libm17`), linked only by the adapter |
| pyM17 (`M17-Project/pyM17`) commit `3d9e47e4` (pyM17 0.3.0), cloned 2026-12-05, then `3c00348a` (0.3.1, fetched 2026-12-06) and `d9ac339f` (0.3.3, fetched 2026-12-09); for 0.3.3 the `pydoc` of `m17.packet` was re-read | AGPL-3.0 | `adapters/pym17` only (AGPL, own `LICENSE`) | `README.md` and `python -m pydoc` output for the public modules (signatures, docstrings, constants) read; no `.py` file, test, example or tool opened. Installed from `git archive` of the commit into a venv (`make adapter-pym17`); run only by the adapter |
| MMDVMHost (`M17-Project/MMDVMHost`) commit `c6d0a9f7`, in N1ADJ's clone `~/projects/m17-MMDVM-workspace/MMDVMHost` (updated by N1ADJ 2026-12-07) | GPLv2 (some files version 2 only) | `adapters/mmdvmhost` only (GPL-2.0-only, own `LICENSE`) | With `git show c6d0a9f7:<path>`: `README.md`, `M17CRC.h`, `Golay24128.h`, `M17Utils.h`, `M17Convolution.h`, `Defines.h`, `M17Defines.h`, `M17Control.h`, `M17Network.h` and `M17LSF.h` read. No `.cpp` file, other header or file of the working tree opened. Unpacked with `git archive` into `bin/mmdvmhost/`, compiled unread in the bookworm VM (`adapters/mmdvmhost/build.sh`); run only by the adapter |
| m17rt (`thombles/m17rt`) commit `3fde2966`, cloned 2026-12-05 | MIT | `adapters/m17rt` only | `README.TXT`, `m17core/README.md`, `m17app/README.md`, the workspace `Cargo.toml` and the `cargo doc` pages of `m17core` (signatures and doc comments; the generated source pages not opened) read; no `.rs` file opened. Fetched by Cargo at that `rev` |

No other implementation (M17_Implementations, Codec2, m17-fme, mvoice,
mrefd, MMDVM forks) has been opened, read, searched or run. OpenRTX: see
Phase 3.
No web search or web page was used.

## Code listings in the spec

The spec's code listings are GPLv2. While surveying the spec, a `grep` for
listing environments printed the first three to five lines of each listing
(function signatures, the `PRBS9` class header and its tap constants). Beyond
that:

- The address encoder and decoder examples (A.4, A.5) were not read. Address
  encoding was written from A.1-A.3.
- The MATLAB Golay snippet (Appendix D) was not read. The Golay encoder was
  written from the generator polynomial and checked against the printed G and
  H matrices.
- Appendix G's three `PRBS9` listings were not read. PRBS9 and the BERT
  receiver were written from the G.1 and G.2 prose and the "M17 LFSR" figure
  (cells, taps, output). The prose leaves two points open (F-013, F-014).

No listing text was copied or transliterated into this repository.

## Timeline (2026-12-03)

| Commit | What |
| --- | --- |
| `6b0826f` | Requirements and working rules (`CLAUDE.md`). |
| `7d3f310` | `internal/m17` written from the spec alone. Unit tests check it against every value the spec publishes: CRC test vectors (2.6), the `AB1CD` address (A.2), the printed Golay G and H matrices (D), sample rows of the interleaver table (F), the `0xB4` dibit example (1.2), the sync burst symbol table (2.4). All passed first time. |
| `0734085` | Vector format, schema and generator. The generator stops if it disagrees with any spec-published value, including the encoded addresses of `N0CALL` and `W1AW` in the signature test vector (3.2.4). |
| — | **Only now** was the source of `github.com/jancona/m17` read, to write its adapter: `codec.go`, `encoding.go`, `crc.go`, `lsf.go`, parts of `golay.go`, `packet.go`, `stream.go`, `decoder.go` and `modem/modem.go`. |
| `d5e657b` | Harness and go-m17 adapter. `git diff 0734085..d5e657b -- internal/m17 cmd/m17gen internal/vector schema` is empty: nothing in the generator changed after the library was read. |

## Phase 2 (2026-12-03)

| Commit | What |
| --- | --- |
| `47ec86a` | Packet, BERT and transmission algorithms in `internal/m17` from §1.4, §2.8-2.10, §3.3 and Appendix G prose. Unit tests: PRBS9 period 511 and the recurrence; the data type specifier against Go's UTF-8 encoder for valid runes; packet framing at 1, 25, 26 and 823+2 bytes. |
| `1d96bb3` | Layer 2 packet/BERT, Layer 3 and Layer 4 vectors. Written before the go-m17 packet and decoder code was read for the adapter. |
| — | **Only now** was more of `github.com/jancona/m17` read for the adapter (v0.10.4 module cache): `codec.go`, `golay.go`, `packet.go`, `encoding.go`, `lsf.go`, `decoder.go`, `probe.go`, `modem/*.go`, and `server/discord_module.go` (to see how apps build SMS). It showed three library behaviours that no vector tests (F-105, F-106; F-104 explains a failure). |
| `832fc03` | go-m17 adapter extended. `git diff 1d96bb3..832fc03 -- internal cmd/m17gen schema` is empty. |
| — | libm17 `README.md` and `m17.h` read (commit `5b3ea2f`). The local clone's working tree had an uncommitted change to a `.c` file; it was not opened, and the build used the commit only. Data layouts not stated in the header (soft-bit order, the Viterbi output's leading byte, the packet frame's metadata byte) were found by round-trip probes of the built library, written in a scratch directory outside this repository. The libm17 source unpacked for the build was moved out of `bin/` and is not in the repository. |
| (this commit) | libm17 adapter and cross-check. **One generator change after running libm17:** `robust/stream-errors` vectors with a correctable LICH no longer *require* `lich_ok` (it is still compared when reported). Reason: the same rule as `golay/decode`, where corrected data is required and the flag is not; the earlier vectors required it by oversight. No expected value changed, and the `flag_error` case still requires `lich_ok: false`. Approved by N1ADJ 2026-12-04, who also approved a licence notice linking to the GPL text rather than the full text in `adapters/libm17/LICENSE`. |

- **libm17 `49c3010` (2026-12-03).** With N1ADJ's approval, `git fetch` in
  the local libm17 clone brought `origin/master` to `49c3010` (1.4.3). The
  clone's working tree and local branch were left alone. Read: `git diff` of
  the public header `m17.h` between the two commits, and the latest commit's
  subject line. The callsign functions now take `char *`, so the adapter
  calls them through two C shims that cast via `void *` and build against
  either header. No generator or vector change. N1ADJ then updated the
  clone's local `master` to `49c3010`, so `make libm17` builds it by default.
- **libm17 sentinels (2026-12-04).** With N1ADJ's approval the adapter maps
  `golay24_sdecode` results above `0xFFF` to `uncorrectable` and `lich_cnt`
  above 5 to `lich_ok: false`. These values were found by probing the built
  library from outside (F-204); neither is in the header. A scratch C program
  then ran every 0-4 error pattern on every data word through the public API
  (F-206). No generator or vector change.
- **libm17 `6da6f3d` (2026-12-05).** SP5WWP released fixes for F-204 and
  F-206; N1ADJ pulled them into the local clone. Read: the commit's subject
  line and `git diff 49c3010 6da6f3d -- README.md m17.h` (the README did not
  change). The adapter now uses the header's named error constants, with
  fallbacks so it still builds against older headers. The exhaustive Golay
  check was re-run. CI pin moved to `6da6f3d`. No generator or vector change.

## Phase 3 (2026-12-04 to 2026-12-05)

| Commit | What |
| --- | --- |
| `8b9ae08` | Physical layer chapter (§1.1-1.4) read; F-017-F-019. Nothing else in the spec covers sampling or receivers. |
| (this commit) | Layer 5 generator: `internal/m17/baseband.go` (RRC pulse from the textbook formula, modulator, impairments, data-aided reference receiver) written from §1.1-1.3 and standard DSP, with no implementation consulted. Tests check the filter's raised-cosine response, the receiver's measurements on known transmitters, and the noise level. No adapter has been extended for baseband yet: per the rules, go-m17's modem code is read only after this commit. |
| — | go-m17 v0.10.4 `modem` package read for the adapter (`modem.go`, `transform.go`, `sx1255_dsp.go`, `dummy_modem.go`, the `NewCC1200` constructor, the head of `cmd/modem-emulator/emulator.go`). No public baseband entry point (F-107); adapter unchanged. |

- **API survey (2026-12-05).** To find which implementations have a
  testable baseband interface, N1ADJ is having a separate session, outside
  this repository, survey OpenRTX and the M17-Project MMDVM forks
  (`investigations/survey-baseband-apis.md`). Its report is limited to
  public entry points, signatures, sample formats, build notes and
  licences, and N1ADJ reviews it before it is used here. Nothing from those
  implementations has been read in this repository.
- **API survey report read (2026-12-05).** N1ADJ passed on the report
  (`~/projects/m17-api-survey.md`, outside this repository). It lists entry
  points, signatures, headers, sample formats, build notes and licences for
  OpenRTX `95f7c420`, MMDVM `b2cf283b`, MMDVM_HS `e54aee48`, MMDVMHost
  `ef3c6b40` and M17Client `68432cfc`. It contains no code, constants or
  algorithm descriptions; one possible OpenRTX issue was flagged without
  detail and was not followed up here. No generator or vector change.
  N1ADJ later said (2026-12-05) that it is a modulator bug relevant only to
  OpenRTX's Linux emulator, then passed on the survey session's write-up.
  That write-up describes OpenRTX code outside the headers: `Modulator`'s
  `start()`/`stop()`/`terminate()`, `rtx.cpp`, `audio_codec.c` and the
  audio path and stream ID allocation. It is about platform plumbing, not
  M17 processing. It changed no generator code, vector or adapter
  behaviour; the adapter gained only a comment. Summary in FINDINGS.md,
  the OpenRTX section.
- **OpenRTX headers read (2026-12-05).** Under the CLAUDE.md exception
  N1ADJ added that day, for the adapter only, at `95f7c420` with
  `git show <commit>:<path>`:
  - read in full: `openrtx/include/protocols/M17/` `Datatypes.hpp`,
    `Constants.hpp`, `Demodulator.hpp`, `Modulator.hpp`, `FrameDecoder.hpp`,
    `FrameEncoder.hpp`, `LinkSetupFrame.hpp`, `StreamFrame.hpp`,
    `PacketFrame.hpp`, `PacketFramer.hpp`, `PacketDeframer.hpp`,
    `SmsPacket.hpp`, `Callsign.hpp`, and `openrtx/include/core/crc.h`;
  - declaration lines only, by `grep`: `Utils.hpp`, `Golay.hpp`,
    `Viterbi.hpp`, `Interleaver.hpp`, `Decorrelator.hpp`,
    `CodePuncturing.hpp`, `ConvolutionalEncoder.hpp`, `Prbs.hpp`, plus the
    doc comments of `setSymbol` and `softBit` in `Utils.hpp`. These headers
    hold template code, and the declaration grep also showed a few body
    lines (Viterbi cost tables, PRBS taps, interleaver constants). None was
    used: the generator was finished before, and the adapter calls the
    templates rather than copying them.

  No `.cpp`/`.c`, test or platform file was read. `make openrtx` compiles the
  M17 sources (except `MessageSource.cpp`), `core/crc.c` and `core/dsp.cpp`
  unread, as the survey lists them. The headers they include from outside
  the M17 directory (`core/dsp.h`, `core/audio_path.h`, `core/audio_stream.h`,
  `core/gps.h`) were compiled but not read. So the seven audio functions
  the survey names are stubbed by name only (`adapters/openrtx/stubs.c`).
- **Generator change for OpenRTX (2026-12-05).** The interop vectors were
  48 kHz only, so none could reach OpenRTX's 24 kHz demodulator. They are
  now made at 24 kHz as well, and their ids gain the rate (for example
  `baseband/interop/voice-48k-inverted`). This adds a sample rate the spec
  allows. No expected value changed, and nothing was changed to match an
  OpenRTX output.

## Cross-checks run

| Implementation | Version | How run | Result | Record |
| --- | --- | --- | --- | --- |
| `github.com/jancona/m17` | v0.10.3 | `adapters/go-m17` (separate executable, JSON over stdin/stdout) | 604 pass, 24 fail, 12 skip, 9 info of 649 | First run; disagreements in `FINDINGS.md` |
| `github.com/jancona/m17` | v0.10.3 | same | 603 pass, 21 fail, 12 skip, 11 info of 647 | After N1ADJ's decisions on F-001, F-004, F-007 (generator changes made on spec grounds and recorded in `FINDINGS.md`, not to make the library pass). Superseded |
| `github.com/jancona/m17` | v0.10.4 | same | 613 pass, 11 fail (all F-101), 12 skip, 11 info of 647 | F-102 and F-103 fixes released. Superseded by Phase 2 |
| `github.com/jancona/m17` | v0.10.4 | same, adapter extended to packets and transmissions | 729 pass, 13 fail (F-101 ×11, F-104 ×2), 58 skip, 17 info of 817 | Phase 2. Superseded |
| libm17 | `1.0.9+5b3ea2f` | `adapters/libm17` (cgo, static `libm17.a`, separate executable) | 637 pass, 15 fail, 42 error, 112 skip, 11 info of 817 | F-201..F-204. Superseded |
| libm17 | `1.4.3+49c3010` | same | 681 pass, 13 fail (F-204), 0 error, 112 skip, 11 info of 817 | F-201..F-203 and F-205 fixed upstream. Superseded |
| libm17 | `1.4.3+49c3010` | same, adapter maps the F-204 sentinels | 692 pass, 2 fail (F-206), 0 error, 112 skip, 11 info of 817 | Superseded |
| libm17 | `1.4.4+6da6f3d` | same, adapter uses the documented constants | 694 pass, 0 fail, 0 error, 112 skip, 11 info of 817 | Superseded |
| OpenRTX | `95f7c420` | `adapters/openrtx` (cgo, M17 sources built from `git archive`, separate executable); baseband input at 4 s16 per Hz | 298 pass, 3 fail (F-305), 0 error, 629 skip, 10 info of 940 | Phase 3. Superseded |
| `github.com/jancona/m17` | v0.10.5 | `adapters/go-m17`, now with Layer 5 through the library's baseband API (`replace` for its alsa fork, F-108) | 826 pass, 24 fail (F-101 ×11, F-104 ×2, F-021/F-110 ×11), 0 error, 71 skip, 19 info of 940 | Phase 3. Superseded |
| `github.com/jancona/m17` | v0.10.5 | same, after F-021 (`no_wrong_data` for interop vectors) | 837 pass, 13 fail (F-101 ×11, F-104 ×2), 0 error, 71 skip, 19 info of 940 | Superseded |
| OpenRTX | `95f7c420` | same, after F-021 | 297 pass, 4 fail (F-305), 0 error, 629 skip, 10 info of 940 | Superseded |
| libm17 | `1.4.4+6da6f3d` | same, after F-021 (no Layer 5) | 694 pass, 0 fail, 0 error, 235 skip, 11 info of 940 | Superseded |
| pyM17 | `0.3.0+3d9e47e` | `adapters/pym17` (Python, separate executable via `bin/adapter-pym17`) | 385 pass, 8 fail (F-401 ×2, F-402 ×6), 0 error, 528 skip, 19 info of 940 | Superseded |
| pyM17 | `0.3.1+3c00348` | same | 387 pass, 6 fail (F-402), 0 error, 528 skip, 19 info of 940 | F-401 fixed upstream. Superseded |
| m17rt | `m17core@3fde2966` | `adapters/m17rt` (Rust, separate executable); baseband input at 3739/800 s16 per Hz | 120 pass, 0 fail, 0 error, 816 skip, 4 info of 940 | Superseded |
| MMDVMHost | `c6d0a9f7` | `adapters/mmdvmhost` (cgo, built and run in the bookworm VM over ssh); Layer 1 units only | 134 pass, 4 fail (F-601 ×3, F-602), 0 error, 791 skip, 11 info of 940 | Superseded |
| MMDVMHost | `c6d0a9f7` | same, plus Layer 2 encoding through `CM17Control` and `CM17Network` | 182 pass, 6 fail (F-601 ×3, F-602, F-603 ×2), 0 error, 741 skip, 11 info of 940 | Superseded |
| `github.com/jancona/m17` | v0.10.6 | `adapters/go-m17`, no `replace` (F-108); packet data split with the library's `DecodePacketType` | 850 pass, 0 fail, 0 error, 71 skip, 19 info of 940 | F-101, F-104, F-106, F-108, F-109, F-110 fixed. Superseded |
| `github.com/jancona/m17` | v0.10.6 | same; spec 2.2.0 vectors | 869 pass, 6 fail (F-111 ×5, F-112), 0 error, 95 skip, 16 info of 986 | `crosscheck/go-m17.json` |
| libm17 | `1.4.5+c749bb4` | same; spec 2.2.0 vectors | 716 pass, 0 fail, 0 error, 259 skip, 11 info of 986 | `crosscheck/libm17.json` |
| pyM17 | `0.3.3+d9ac339` | same, plus `data_type_specifier_decode`; spec 2.2.0 vectors | 439 pass, 0 fail, 0 error, 531 skip, 16 info of 986 | F-402 fixed upstream. `crosscheck/pym17.json` |
| m17rt | `m17core@3fde2966` | same; spec 2.2.0 vectors | 122 pass, 20 fail (F-502), 0 error, 840 skip, 4 info of 986 | `crosscheck/m17rt.json` |
| OpenRTX | `571f2d84` (0.5.0) | same; spec 2.2.0 vectors | 298 pass, 28 fail (F-305 ×4, F-306 ×23, F-307), 0 error, 653 skip, 7 info of 986 | `crosscheck/openrtx.json` |
| MMDVMHost | `c6d0a9f7` | same; spec 2.2.0 vectors | 187 pass, 23 fail (F-601 ×3, F-602, F-603 ×2, F-607 ×17), 0 error, 765 skip, 11 info of 986 | `crosscheck/mmdvmhost.json` |

## Later changes

- **F-103 (2026-12-03).** A separate session working in the
  `github.com/jancona/m17` repository found and fixed a Viterbi start-state
  bug (branch `viterbi-ml-fix`, `e776ace`). It was told not to read libm17,
  OpenRTX or other implementations. Its report, about the code's distance
  properties, led to one generator change: "corrected" Viterbi vectors now
  require a unique closest path, counted by `ViterbiClosestPaths` and checked
  against brute force in unit tests. No vector's expected value or label
  changed. The harness was run against the unreleased fix for information
  only; it is not in `crosscheck/`.

- **F-102 (2026-12-03).** A separate session working in the
  `github.com/jancona/m17` repository fixed a Golay pre-check bug (branch
  `golay-decode-fix`, `cb1f041`), under the same rule not to read other
  implementations. No generator or vector change followed. The harness was run
  against the unreleased fix, and against it combined with the F-103 fix in a
  scratch copy, for information only.

- **v0.10.4 (2026-12-03).** N1ADJ merged both fixes and tagged v0.10.4
  (`ce1aa7b`). The Golay PR gained a second commit (`bcda374`: syndrome hard
  decoder, Chase-II soft decoder, LICH handling). To recheck it, its
  `golay.go` diff and the exported Golay signatures were read, and a scratch
  program (not in this repository) ran the released module exhaustively
  against a reference encoder written from Appendix D; results in
  `FINDINGS-closed.md` F-102. The adapter moved to v0.10.4 with no code change, the
  harness was re-recorded, and `make vectors` changed only
  `cross_checked_with`. No expected value or label changed.

- **go-m17 baseband API (2026-12-05).** For F-107, a separate session in the
  go-m17 repository exported the library's existing baseband receiver and
  transmitter (branch `baseband-api`, released by N1ADJ as v0.10.5). Its
  brief: expose, don't change the DSP; don't read this repository's
  `internal/` or `cmd/` or the vectors' expected values (README only); don't
  read libm17, OpenRTX or other implementations. In this session, the branch
  was checked only for its exported signatures, doc comments and file list,
  and that it builds and its tests pass. Its implementation was not read. The
  adapter's new `baseband.go` uses only the exported API. No generator or
  vector change.

- **pyM17 and m17rt (2026-12-05).** N1ADJ asked for adapters for both and
  set what may be read (CLAUDE.md): README and `pydoc` output for pyM17,
  README and `cargo doc` output for m17rt, at the pinned commits. The
  `cargo doc` pages were read as text extracted from the item pages; the
  `src/` pages rustdoc also generates were not opened. Cargo keeps its own
  checkout of m17rt under `~/.cargo/git`; it was not opened. The repositories'
  licences were taken from GitHub's metadata. The spec's KISS appendix moved
  to a separate document in spec 1.4.0, which this project does not pin, so
  the m17rt adapter uses its TNC only for whole packets, whose layout the
  `KissFrame::new_full_packet` doc comment gives. No generator or vector
  change: `make vectors` changed only `cross_checked_with`.

- **go-m17 v0.10.6 (2026-12-07).** Four separate sessions in the go-m17
  repository worked from prompts in `investigations/` (F-101; F-104, F-105
  and F-106; F-108 and F-109; F-110), removed on 2026-12-09 and kept in the
  history. They were told not to read libm17,
  OpenRTX, pyM17, m17rt or the spec's code listings, and the last three not
  to read this repository's `internal/` or `cmd/m17gen/`; they could read
  vector files and run the harness through a scratch copy of the adapter.
  The F-110 session did not look for other receivers' designs. One also
  changed `~/projects/alsa` (N1ADJ's fork of `yobert/alsa`, not an M17
  implementation) to give it its own module path. N1ADJ merged them as PRs
  #30 and #31 and tagged v0.10.6 (`a484597`). In this session, the fix
  branches were read as commit messages and session reports, plus the tests
  in `modem/baseband_test.go` where the two PRs conflicted. They were
  combined, tested and rebased here for the PRs. Also read here: `NewLSF` in
  v0.10.5 `lsf.go` (to check F-105, which turned out to be a misreading)
  and the `go doc` of `DecodePacketType`. The adapter moved to v0.10.6:
  `go.mod` lost the alsa `replace`, and `newPacket` calls
  `DecodePacketType`. No generator or vector change: `make vectors` changed
  only `cross_checked_with`.

## Notes for reviewers

- `github.com/jancona/m17` mentions libm17 in source comments (for example
  the Viterbi cost note in `codec.go`), so it may have been written with
  reference to libm17. This does not affect the vectors: the library is only
  run as a separate program, and no library code or value went into the
  generator. Whether the library itself can call itself clean-room is a
  separate question for N1ADJ.
- The generator does not import the library; the adapter lives in its own Go
  module so the main module cannot depend on it by accident.
- **MMDVMHost (2026-12-07).** N1ADJ asked for an MMDVMHost adapter run in
  the bookworm VM (arm64 Debian 12, `~/projects` shared), and accepted the
  plan's decisions (`investigations/mmdvmhost-adapter-plan.md`):
  - Target: `M17-Project/MMDVMHost` at `c6d0a9f7`, the fork's HEAD, which
    N1ADJ fetched into his clone.
  - Read: the README and the headers listed in CLAUDE.md, from the pinned
    commit. Before that, only the clone's remotes and commit ids were
    looked at, and the interface survey's section on MMDVMHost.
  - `~/projects/m17-MMDVM-workspace` added to the never-read list.
  - Go 1.27.4 installed in the VM under `~/sdk/go1.27.4`, from go.dev with
    its published SHA-256 checked. The VM's existing `/usr/local/go`
    (1.23.5) was left alone.
  - Data layouts were found by probing the calls with known inputs
    (scratch programs, not in the repository): Golay data in the top 12
    bits; `decode24128`'s bool (F-601); CRC written after the data;
    `decodeCallsign`'s text for special addresses ("", "ALL", "Invalid",
    "#…"); `encodeCRC16` asserting on no data.
  - No generator or vector change; `make vectors` added only
    `cross_checked_with` entries.
- **MMDVMHost network layout (2026-12-07).** For `CM17Control`, N1ADJ
  chose black-box capture over reading M17Gateway (the other end of the
  link, also by G4KLX). Method:
  - `M17Control.h`, `M17Network.h` and `M17LSF.h` read (granted).
    `CM17Control` asserts on a null RSSI mapper, so the adapter passes a
    default-constructed `CRSSIInterpolator`; `RSSIInterpolator.h` is
    included by the build but was not read. `M17Control.cpp` needs the
    global `g_listenOnly`, which MMDVMHost's main program defines; the
    adapter defines it as `false`, its type assumed from its name.
  - Scratch programs (not in the repository) fed `CM17Control` frames made
    by this repository's own encoder (`internal/m17`): a voice stream and an
    SMS packet with distinctive callsigns, META, FNs and payloads, and
    printed every UDP datagram sent to a socket standing in for the gateway.
    The fields were located by matching the known input. The captured
    datagrams were then sent back to a second `CM17Control`, whose frames
    for the modem decode, with this repository's decoder, to the original
    contents (apart from F-603 and F-605).
  - After the capture, N1ADJ suggested the layout might be M17_inet's.
    `M17 Internet Interface.md` (M17 Protocol Specification Part II,
    draft, `M17-Project/M17_inet` `origin/main` `133299a7`, 2026-10-14) was
    read with `git show` from `~/projects/M17SpecWorkspace/M17_inet`
    (2026-12-07). It is a specification, not an implementation. The
    captured layouts match its "Stream Mode Packets" and "Packet Mode IP
    Packet", except for F-604 and F-606. The adapter's stream datagrams now
    carry the CRC it defines; results unchanged.
  - The probes also found F-603 to F-605 and that `CM17Control` refuses
    packet frames without an LSF.

- **Latest versions for spec 2.2.0 (2026-12-09).** Before re-running
  against the 2.2.0 vectors, the newest upstream commit of each
  implementation was checked with `git ls-remote`. go-m17 (v0.10.6), m17rt
  (`3fde2966`) and MMDVMHost (`c6d0a9f7`) were current. libm17 (1.4.5,
  `c749bb4`), OpenRTX (0.5.0, `571f2d84`) and pyM17 (0.3.3, `d9ac339f`)
  were newer and replaced the pinned commits in the `Makefile`. Read for
  the update, as `git diff` between the old and new commits: libm17's
  `README.md` and `m17.h` (callsign rules and return values; no signature
  changed); OpenRTX's `openrtx/include/core/crc.h` (adds `crc_oneWire`,
  not used). OpenRTX's M17 headers and pyM17's README did not change.
  For pyM17 0.3.3, the adapter's packet decode raised on a four-byte
  specifier, so `python -m pydoc m17.packet` was read again: it documents
  `encode_protocol` and `decode_protocol`. The adapter now uses the first
  to rebuild packet data and the second for `data_type_specifier_decode`.
- **F-305 repro at OpenRTX 0.5.0 (2026-12-09).** The standalone program in
  the F-305 report (written from OpenRTX's M17 headers only) was compiled
  against `bin/openrtx/571f2d84/libopenrtx-m17.a`, built unread by
  `make openrtx`, with `adapters/openrtx/stubs.c`. Its output was the same
  as at `95f7c420`. No OpenRTX source was opened.
- **F-305 concealment rule (2026-12-09).** After N1ADJ's decision, the
  OpenRTX adapter (0.5.0 `571f2d84`) was run again on
  `baseband/interop/*` with the changed harness: the same 4 fail. Its JSON
  outputs for the two clock vectors were judged again without their leading
  cleared frames, to see what fixing only the stream start would leave. No
  OpenRTX source was opened.
