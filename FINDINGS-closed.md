# Closed and fixed findings

**Not public**, like FINDINGS.md: N1ADJ reviews it before anyone else sees
it. Do not open issues on other projects from it.

Findings moved here from [FINDINGS.md](FINDINGS.md) once they were
**closed** (no action needed) or **fixed** (the implementation changed and
the vectors pass). The entries are kept as they were, with the fix recorded
at the end. Their IDs are not reused; references to F-numbers in other
entries still hold.

| ID | Kind | Summary | Status |
| --- | --- | --- | --- |
| F-101 | go-m17 vs spec | `EncodeCallsign` rejects strings the spec says encode | fixed in v0.10.6 |
| F-102 | go-m17 vs spec | `HardDecode24` rejected correctable words before decoding | fixed in v0.10.4 |
| F-103 | go-m17 vs vectors | `DecodePunctured` ignored the zero start state | fixed in v0.10.4 |
| F-104 | go-m17 vs spec | Data type specifiers above U+10FFFF (and surrogates) encode as U+FFFD | fixed in v0.10.6 |
| F-105 | go-m17 vs spec | `NewPacket` was thought to set a reserved Data Type; it does not | closed: misread |
| F-106 | go-m17 vs spec | Transmitter derives LICH_CNT from FN instead of counting from 0 | fixed in v0.10.6 |
| F-107 | go-m17 API | No public API to decode or produce baseband samples; Layer 5 cannot be run | fixed in v0.10.5 |
| F-108 | go-m17 build | `modem` package does not build as a dependency: `go.mod` replaces `yobert/alsa`, which applies only in the main module | fixed in v0.10.6 |
| F-109 | go-m17 transmitter | The last 4 symbols of the EoT marker are not in the baseband output (as OpenRTX, F-303) | fixed in v0.10.6 |
| F-110 | go-m17 receiver | Decodes nothing at ±1000 Hz frequency offset or more (OpenRTX: ±2000 Hz) | fixed in v0.10.6 |
| F-201 | libm17 | `decode_LSF` aborts the process (5b3ea2f) | closed: old version, fixed in 49c3010 |
| F-202 | libm17 vs vectors | `viterbi_decode_punctured` disagrees on `viterbi/lsf-isolated-16`, as go-m17 did before F-103 | closed: old version, fixed in 49c3010 |
| F-203 | libm17 vs spec | `gen_eot` writes zeros in half the EoT marker | closed: old version, fixed in 49c3010 |
| F-204 | libm17 API | Uncorrectable words are reported only by undocumented sentinel values | fixed in 6da6f3d (documented) |
| F-206 | libm17 vs vectors | `golay24_sdecode` leaves 0.19% of 4-error words unflagged, including every one for data `0xFFF` | fixed in 6da6f3d |
| F-205 | libm17 build | Header declares `set_LSF*` and `update_LSF_CRC`; the CMake build does not provide them | closed: old version, fixed in 49c3010 |
| F-302 | OpenRTX vs spec | `Modulator` sends a 160 ms preamble (header: 80 ms; spec: ≥ 40 ms) | closed: conforms (F-020) |
| F-401 | pyM17 vs project | Golay soft decoder leaves some 4-error words unflagged, as libm17 did before 1.4.4 (F-206) | fixed in 0.3.1 (3c00348) |

---

## F-101: go-m17 `EncodeCallsign` rejects strings the spec encodes

- **Vectors failing (11):** `callsign/encode/` `shortest-a` (`A`), `longest-dots`
  (`.........`), `alphabet-a-i`, `alphabet-j-r`, `alphabet-s-z-0`,
  `alphabet-1-9`, `alphabet-punct` (`A-/.`), `echo` (`ECHO`), `embedded-space`
  (`A B`), `trailing-spaces` (`ABC      `), `only-space` (` `).
- **go-m17 v0.10.3:** returns an error such as "callsign 'ECHO' is not valid"
  for each. `UNLINK` and `M17-M17 C` pass.
- **Spec:** A.2 defines encoding for any string over the alphabet and names
  `ECHO` and `UNLINK` as typical destinations. A.3 gives `A` and `.........`
  as the ends of the standard range.
- **Reading:** the library applies callsign-shape validation inside the
  encoder. That is a reasonable policy for user input, but it means the
  library cannot encode addresses the spec defines, including `ECHO`. The spec
  reading looks right. Suggest exposing an unvalidated encoder and validating
  separately. A.2 also says that strings which don't look like callsigns "can
  be used by applications for triggering events and features", which supports
  this.
- **Next step (N1ADJ, 2026-12-03):** fix it in the library, moving
  callsign-shape checks to the gateway and apps where they belong. Prompt:
  `investigations/F-101-callsign.md`.
- **Fixed in v0.10.6 (`a484597`, 2026-12-07; PR #30, commits `5cc1e18`,
  `b884188`).** `EncodeCallsign` keeps its name and encodes any string of up
  to 9 alphabet characters after uppercasing, plus `@ALL` and the `#` room
  convention. `""` and `" "` both give the reserved address 0 (N1ADJ's
  decision, 2026-12-07). The shape checks moved to `ValidateCallsign`,
  `IsAmateurCallsign`, `IsReflectorName`, `IsRoomName` and
  `inet.ValidateReflector`, which the apps now call. All 11 vectors pass.
  The fix session also found, and left alone, three library issues outside
  the spec: the regex class `[ -/\.]` is a range that admits
  `!"#$%&'()*+,` (the character check hides it); m17-inet and m17-text-cli
  check the server host as a reflector name; and an empty module never
  matches, though the gateway config allows one.

## F-102: go-m17 `HardDecode24` does not correct single errors in data bits

- **Vectors failing:** `golay/decode/000-1err`, `800-1err`, and the 3-error
  vectors `000-3err-1`, `123-3err-1`, `123-3err-2`, `a5c-3err-1`,
  `a5c-3err-2`, `fff-3err-1`, `fff-3err-2`. Each reports
  `uncorrectable: true`; the generator corrects them.
- **Probe:** for data words 0x000, 0xA5C, 0x123 and 0xFFF, a single flipped bit
  at any of positions 12-23 (the data bits) is reported uncorrectable; flips
  at positions 0-11 are corrected. Every 24-bit word within 3 bits of a
  codeword is correctable (minimum distance 8).
- **Cause (library investigation, 2026-12-03):** before decoding,
  `HardDecode24` gave up if the received word was more than 6 bits from the
  codeword built from its own data bits. That distance is not the number of
  errors: every row of the encode matrix has weight 7, so one flipped data bit
  puts the word 8 bits from its own re-encoding but 1 bit from the codeword
  sent. Flipped check bits only move the check bits, which is why bits 0-11
  were corrected. The decoder behind the check (`SoftDecode24`) was already
  correct.
- **Scale, measured over every data word:** before the fix `HardDecode24`
  failed 49,212 of 98,424 single-bit errors (every data-bit flip), 270,666 of
  1,131,876 two-bit errors and 4,150,212 of 8,300,424 three-bit errors. After:
  none. Four-bit errors were always reported, before and after.
- **Effect in practice: none on air.** Nothing in the library's production
  code calls `HardDecode24`. Stream LICH decoding (`DecodeLICH` →
  `SoftDecode24`) corrected every 0-3 error pattern before and after the fix,
  so late-entry LSF reassembly was never affected. The library's own test
  missed it because `TestHardDecode24` only flipped a check bit.
- **Fix:** branch `golay-decode-fix`, commit `cb1f041`, from `master`
  (local, unreleased). The pre-check is removed. Tests added include the 9
  failing conformance rows and exhaustive checks of every 1-3 bit error
  pattern for both decoders. One existing library test was wrong (it expected
  a word 3 bits from a codeword to fail) and was corrected.
- **Harness against `cb1f041`:** all 42 Golay decode vectors pass. 612 pass,
  12 fail (F-101 and F-103), 12 skip, 11 info. With the F-103 fix also
  applied: 613 pass, and the only failures left are the 11 F-101 vectors.
- **Released in v0.10.4 (`ce1aa7b`, 2026-12-03).** The merged PR has a second
  commit, `bcda374`, beyond the fix above. It replaces the hard decoder with a
  standard extended-Golay syndrome decoder, makes `SoftDecode24` a Chase-II
  soft-decision decoder, adds `DecodeLICHChecked`, makes the stream decoder
  skip LICH chunks with an uncorrectable block, and fixes the fallback bits
  `DecodeLICH` returned for such a block. Because the decoder was rewritten
  after the investigation, I rechecked it as a black box (a scratch program
  calling the released module, with a reference encoder written from
  Appendix D):
  - `Encode24` matches the reference for all 4,096 data words.
  - `HardDecode24`, and `SoftDecode24` given hard bits, decode every pattern
    of 0-3 errors on every data word (9,523,200 cases) and report all
    43,524,096 four-error patterns as uncorrectable. None is miscorrected.
  - `SoftDecode24` decodes every pattern of f errors and e erasures with
    2f + e < 8 (2,145,075 patterns for each of data words 0x000, 0xA5C, 0x123
    and 0xFFF), as its commit message claims.
  - Harness: 613 pass, 11 fail (all F-101), 12 skip, 11 info, recorded in
    `crosscheck/go-m17.json`.
- **Phase 2:** confirmed. go-m17 v0.10.4 passes all 46 judged Layer 4
  vectors, including `robust/stream-errors/lich-4-in-word-1` (LICH chunk
  flagged, through `DecodeLICHChecked`).
- **Noted for Layer 4 (Phase 2) before v0.10.4; both addressed by
  `bcda374`:**
  - When a LICH block cannot be decoded, `DecodeLICH` silently returns the
    uncorrected data bits instead of reporting a failure. Layer 4 vectors with
    uncorrectable LICH blocks will show what that does to LSF reassembly.
  - `SoftDecode24` turns every soft value into a hard bit before decoding, so
    erasures count as either correct bits or errors. With 4 erasures it
    decodes 41,444 of 53,130 patterns, where a true erasure decoder decodes
    all of them. The spec doesn't require soft decoding, so this is
    performance, not conformance.

## F-103: go-m17 `DecodePunctured` ignored the zero start state

- **Vector:** `viterbi/lsf-isolated-16`: LSF Type 3 bits (P1) with 16 isolated
  single-bit errors at Type 3 indexes 6, 34, 61, 74, 101, 126, 149, 178, 190,
  218, 235, 269, 284, 314, 334, 356.
- **Expected** (`type1`):
  `136829d3fa944277562dd66f604e6710f408d29be08ab5ac77c19af55833`
- **go-m17 v0.10.3:**
  `536829d3fa944277562dd66f604e6710f408d29be08ab5ac77c19af55833`
  (bit 1 differs).
- **Cause (library investigation, 2026-12-03):** the decoder started every
  state at metric 0, so it treated the encoder's start state as unknown. The
  encoder always starts in state 0. With an unknown start, this input has two
  equally close paths (both 4,980,669 under the library's metric), and the
  tie-break chose one starting in state 0011. With the start fixed at state 0,
  that path is 19 bits from the input against 16 for the transmitted path, so
  the vector's answer is unique.
- **Correction to the first version of this entry:** it said the generator
  also decodes this input correctly with an unknown start state, "so assuming
  a zero start state is not the explanation". That was wrong. Under an unknown
  start the input is an exact tie, and the generator's probe happened to break
  it the right way.
- **Fix:** branch `viterbi-ml-fix`, commit `e776ace`, in `~/projects/m17`
  (local, unreleased). Non-zero start states get a large starting metric, and
  the reported cost is state 0's final metric. Tests:
  `TestViterbiLSFIsolated16`, and `TestViterbiMatchesReference`, which
  compares against a reference decoder on random frames. The library's
  reported cost and `channelBitErrors` now both give 16 for this vector
  (before: 16 and 19), so its logged BER was overstated in such cases.
- **Harness against `e776ace`:** `viterbi/lsf-isolated-16` passes. 604 pass,
  20 fail (all F-101 and F-102), 12 skip, 11 info.
- **Released in v0.10.4 (`ce1aa7b`, 2026-12-03)** unchanged from `e776ace`;
  `viterbi/lsf-isolated-16` passes and is recorded in `crosscheck/`.
- **Before the fix**, 21.5% of random LSF frames at this error density decoded
  differently from a reference decoder, and 1,005 of 10,000 decoded to a path
  farther from the input than the closest one. Stream (P2) and packet (P3)
  frames were unaffected.
- **Effect on the generator:** the investigation found that about a quarter
  of random P1 frames at one error per 23 bits have more than one closest
  path. P1 leaves error patterns of weight 4 where it punctures G1, so two
  errors can land midway between codewords. The generator's test for
  "corrected" used to be that two tie-breaking rules both recovered the input,
  which does not prove uniqueness. It now counts the closest paths
  (`ViterbiClosestPaths`, checked against brute force) and labels a vector
  "corrected" only when there is exactly one. All 12 existing "corrected"
  vectors pass the stricter test, so no expected values or labels changed.
  The count is recorded in each `unspecified` Viterbi vector's annotations.

## F-104: go-m17 data type specifiers outside Unicode

- **Vectors failing:** `packet/specifier/1fffff` (expected `f7bfbfbf`, got
  `efbfbd`) and `packet/encode/specifier-4byte` (its CRC and frames follow).
- **Cause (from the library source, which this project may read):**
  `Packet.PayloadBytes` writes the type with `utf8.AppendRune`, and
  `NewPacketFromBytes` reads it with `utf8.DecodeRune`. Go's UTF-8 functions
  replace anything that is not a Unicode scalar value with U+FFFD, so values
  above 0x10FFFF and in 0xD800..0xDFFF cannot be sent or received.
- **Reading:** the spec allows values up to 2^21-1 (§3.3.2). Defined
  protocol IDs are all below 0x80, so nothing breaks today. Suggest encoding
  the bit layout directly, or limiting the type to valid runes and saying so.
  See F-015.
- **Fixed in v0.10.6 (`a484597`, 2026-12-07; PR #30, commit `42d3505`).**
  New `AppendPacketType` and `DecodePacketType` write and read the UTF-8 bit
  layout over 0..2^21-1, surrogates included. `NewPacketFromBytes` now
  returns an error for a malformed, truncated or overlong specifier, where it
  used to read U+FFFD. Both vectors pass. The adapter had its own
  `utf8.DecodeRune` split, which kept `packet/encode/specifier-4byte`
  failing after the library fix; it now calls `DecodePacketType`.

## F-105: go-m17 `NewPacket` sets a reserved field

- **Found reading the library**, not by a vector: `NewPacket` builds its LSF
  with `NewLSF(..., LSFTypePacket, LSFDataTypeData, 0)`, so every packet LSF it
  makes has Data Type 01 (TYPE `0x0002`).
- **Spec:** §3.3.1: Data Type is Reserved in Packet Mode, and §3.1.2:
  reserved bits "shall be set to zero by the transmitter".
- **Effect:** none on conforming receivers, which ignore the field
  (`robust/type/packet-reserved-fields-set`). Suggest Data Type 00.
- **Closed (2026-12-07): not a bug; this entry misread the code.**
  `NewLSF` (v0.10.5 `lsf.go`) clears the Data Type argument when the LSF type
  is Packet (`LSFTypePacket` is 0: "Data Type is only defined for stream
  mode"), so `NewPacket` has always sent TYPE `0x0000`. Found by the go-m17
  fix session, checked here against the v0.10.5 source. Its branch passes
  `LSFDataTypeReserved` explicitly and adds a test of TYPE against §3.3.1,
  with no change on air. Side note from that session: the gateway's echo and
  info replies reuse the received LSF, so they send back any reserved bits
  the sender set.

## F-106: go-m17 LICH_CNT follows FN

- **Found reading the library:** the modems' `generateStreamSymbols` use
  `LICH_CNT = (FN & 0x7FFF) mod 6`.
- **Spec:** §2.8.1: "LICH_CNT starts at 0, increments to 5, then wraps back
  to 0", independently of FN.
- **Effect:** the same for a stream that starts at FN 0, until FN wraps after
  0x7FFF (about 22 minutes): 32767 mod 6 = 1, so the next frame (FN 0) would
  repeat chunk 0 early. Also differs for a stream relayed from a frame number
  other than 0. Receivers use the transmitted LICH_CNT, so they are
  unaffected. Noted; no vector.
- **Fixed in v0.10.6 (`a484597`, 2026-12-07; PR #30, commit `5345003`).**
  The transmit paths (MMDVM, CC1200, SX1255, `StreamBaseband`) keep a
  LICH_CNT for each stream, reset on its first frame. No vector.

## F-107: go-m17 has no public baseband API

- **Found writing the Layer 5 adapter** (v0.10.4, `modem` package read
  2026-12-05, after the generator commit `804a23d`).
- The receiver's sync search, timing and payload extraction are in the
  unexported `processSymbolStream`, reached only through the `CC1200` and
  `SX1255` modem types, which need a serial port, GPIO pins or an ALSA
  device. The RRC taps (`rrcTaps5`) are unexported, so the exported pieces
  (`NewSampleToSymbol`, `NewTXPulseShaper`, `NewSymbolToSample`) can only
  be used with taps the caller supplies. The transmitter's baseband is
  likewise produced only inside the modem types.
- **Effect:** the adapter replies `unsupported` to `baseband_decode` and
  `baseband_encode`, so none of the 81 Layer 5 vectors run. Supplying taps
  or rebuilding the pipeline in the adapter would test the adapter, not the
  library.
- **Suggestion:** export a sample-level receiver (samples in, frames or soft
  bits out, at a stated sample rate and scale) and a transmitter
  (transmission in, baseband samples out). Useful beyond testing, for SDR
  and file-based tools.
- **Fixed in v0.10.5 (2026-12-05).** A separate session in the go-m17
  repository exported the existing pipeline without changing its DSP
  (PROVENANCE.md): `modem.DecodeBaseband` / `NewBasebandReceiver` (Hz in;
  24 kHz native, other rates resampled by the library) and
  `modem.StreamBaseband` / `PacketBaseband` (Hz out at 24 kHz). The CC1200
  and SX1255 modems use the same functions. The adapter now runs Layer 5:
  97 pass, 11 fail (F-021, F-110), 13 skip (BERT), 2 info (F-109). After
  F-021's decision: 108 pass, 0 fail.

## F-108: go-m17 `modem` package does not build as a dependency

- **v0.10.5** `go.mod` has
  `replace github.com/yobert/alsa => github.com/jancona/alsa v0.0.0-20260224125037-816157b04153`.
  Go applies `replace` only in the main module. So a program that imports
  `github.com/jancona/m17/modem` gets upstream `yobert/alsa`, and the build
  fails: `dev.Drop undefined` (`sx1255_alsa.go`), `m.playDev.Drain undefined`
  (`sx1255_modem.go`).
- **Adapter:** copies the `replace` into `adapters/go-m17/go.mod`, so the
  library is built as its own build builds it.
- **Suggestion:** depend on the fork by its own module path, or get the
  methods upstream, so the `modem` package (and now its baseband API) can be
  imported without the workaround.
- **Decided (N1ADJ, 2026-12-07):** give the fork its own module path,
  `github.com/jancona/alsa`, depend on that, and remove the `replace`.
  Prompt: `investigations/F-108-109-modem.md`.
- **Fixed in v0.10.6 (`a484597`, 2026-12-07; PR #30, commit `6107ea2`).**
  The fork has its own module path, `github.com/jancona/alsa` v0.1.0, and the
  library requires it with no `replace`. The adapter's copy of the `replace`
  is gone, and it builds against plain v0.10.6.

## F-109: go-m17 transmission ends before the EoT marker does

- **Vectors:** `baseband/encode/voice` and `baseband/encode/packet`:
  `symbol_errors` 4 (tolerance 0), symbols 188–191 of the EoT marker; on the
  packet vector also `rms_error` 0.060 (tolerance 0.05). Everything else is
  within the stated tolerances: polarity +1, 798.6 and 796.4 Hz per unit,
  offset under 2 Hz, symbol rate within 5 ppm, a 40 ms preamble.
- **Cause, as the library documents it:** `BasebandModulator`: "Output lags
  input by the filter's delay (4 symbols, 20 samples), and nothing flushes
  the filter at the end: as on the air today, the last samples of a
  transmission are those of its final Modulate call."
- **Same as OpenRTX (F-303),** in the same place and by the same count. Two
  independent transmitters both stop with the shaping filter still holding
  the last 4 symbols. The spec (§1.4.5) gives the EoT marker as 192 symbols
  and says nothing about the filter at the end of a transmission. That may be
  worth a sentence in the spec too.
- **Effect on interoperability:** small. A receiver that needs the whole EoT
  marker could miss it.
- **Fixed in v0.10.6 (`a484597`, 2026-12-07; PR #30, commit `b1a6b83`).**
  The modulator flushes the RRC filter after the EoT marker. Both
  `baseband/encode` vectors are within all six tolerances, with 0 symbol
  errors. OpenRTX (F-303) is unchanged.

## F-110: go-m17 receiver loses frequency offsets of ±1000 Hz

- **Vectors:** `baseband/interop/{voice,packet}-{24k,48k}-offset-{plus,minus}{1000,2000}hz`:
  nothing decoded (no LSF, no frames). ±250 and ±500 Hz decode correctly.
  OpenRTX decodes all of them, ±2000 Hz included.
- **Judged:** not wrong data, so the voice vectors pass as rejections. The
  packet vectors failed only because of F-021, and pass since its decision.
- **Why it matters:** ±1000 Hz is about 2.3 ppm at 435 MHz, within the
  frequency error of ordinary amateur radios. Two such radios can be 1 kHz
  apart. The vectors model the offset as a constant added after the
  discriminator, which is what a carrier offset becomes in an FM receiver.
- **Spec:** silent on frequency tolerance (F-019). Cause not investigated.
- **Also:** inverted polarity is not decoded (rejected, as the spec's
  polarity allows). At −2000 ppm clock error, frames 0–4 are lost and 5–11
  are delivered correctly after late entry (F-021).
- **Fixed in v0.10.6 (`a484597`, 2026-12-07; PR #31, commit `6c95b4d`).**
  Cause, from the fix session: the sync detector compared symbols with the
  patterns as received, against fixed thresholds, and the slicer used fixed
  levels. Nothing removed the constant an offset adds (about 1.39 symbol
  units per 1000 Hz), so no sync passed at ±1000 Hz and from ±750 Hz a
  quarter of payload symbols were sliced wrong. The receiver now fits the
  constant over each sync word and removes it before slicing, clamped at
  about 3000 Hz, and the EOT threshold went from 4.5 to 3.5 to avoid false
  EOTs. The session reports decoding from -3000 to +3000 Hz. All 16
  ±1000/±2000 Hz vectors now deliver everything, correctly (they passed
  before only as "nothing delivered").
  Not fixed: frames 0-4 lost at -2000 ppm clock error. The session reports a
  different cause, probably timing drift across the LSF, which needs symbol
  timing tracking.

## F-201: libm17 `decode_LSF` aborts

**Closed (2026-12-04, N1ADJ):** `5b3ea2f` was an old local checkout. Fixed in
`49c3010`; not to be raised. F-202, F-203 and F-205 likewise.

- **libm17:** commit `5b3ea2f` (the local clone's HEAD; upstream `master` is
  `49c3010`), built with CMake on macOS arm64 (Apple clang).
- **Vectors:** every `lsf_decode` vector: 42 errors ("adapter failed: signal:
  abort trap").
- **Observed:** `decode_LSF` raises SIGABRT on every call, including an
  error-free LSF made by libm17's own `gen_frame`. A probe passing a 128-byte
  buffer as the `lsf_t` still aborts, so the overrun is inside the library,
  not in the caller's struct. `viterbi_decode_punctured` with P1, called on
  its own, writes 32 bytes of output (a leading byte, the 30 LSF bytes, one
  more), so an internal 30- or 31-byte buffer would explain it; this is a
  guess from outside, not from the source.
- **Upstream `49c3010` (libm17 1.4.3, fetched 2026-12-03):** fixed. All 20
  `lsf/decode` and 22 Layer 4 `lsf_decode` vectors pass.

## F-202: libm17 Viterbi on `viterbi/lsf-isolated-16`

- **libm17 `5b3ea2f`:** `viterbi_decode_punctured` returns the same wrong bit
  1 as go-m17 v0.10.3 did (F-103): got `5368…`, expected `1368…`.
- **Reading:** consistent with not forcing the zero start state, the cause in
  go-m17. Not checked from the source. The other 23 Viterbi vectors agree.
- **Upstream `49c3010`:** passes. All 24 Viterbi vectors agree.

## F-203: libm17 `gen_eot` writes zeros

- **Vector:** `eot/marker`: element 8 differs (expected 3, got 0).
- **Observed:** `gen_eot` fills its 192 symbols with the 8-symbol pattern,
  then 8 zeros, alternately: 96 of the 192 are 0. Its `eot_symbols` table
  is right (`+3 +3 +3 +3 +3 +3 -3 +3`), and it advances the counter by 192.
- **Spec:** §1.4.5: 192 symbols of repeating `0x555D`. 0 is not a 4FSK
  symbol.
- **Upstream `49c3010`:** fixed; `eot/marker` passes.

## F-204: libm17 decoders cannot report uncorrectable codes

- **Vectors:** the 12 `golay/decode/*-4err-*` vectors and
  `robust/stream-errors/lich-4-in-word-1` fail with "missing required output".
- **Observed:** `golay24_sdecode` returns 12 data bits only; given a codeword
  with 4 errors it returned the transmitted data (one of several codewords at
  distance 4). `decode_str_frame` returns LICH bytes but no indication that a
  Golay word failed, so a receiver cannot tell a bad LICH chunk from a good
  one (go-m17 had the same gap until v0.10.4's `DecodeLICHChecked`).
- **Spec:** F-004 (decided: such words must be reported).
- **Upstream `49c3010`: correction (2026-12-04).** The library does report
  these words; the adapter hid it. Probed from outside with the public API:
  - `golay24_sdecode` returns `0xFFFF` for every 4-error word tried (60 random
    data words and error patterns, plus the vectors). Correctable words
    return the 12-bit data, so `0xFFFF` cannot be confused with data. The
    adapter masked the result to 12 bits and reported `0xFFF`.
  - `decode_str_frame` on `lich-4-in-word-1` sets `lich_cnt` to 255 and the
    chunk to zeros; the FN and payload are right.
  - Neither value is documented in `m17.h` or the README. `decode_LICH`'s new
    `int8_t` return is also undocumented and is not reachable from the
    adapter's calls.
  - With 5 errors the decoder returns a wrong codeword (60 of 60), as any
    bounded-distance decoder must; not a finding.
- **Decision (N1ADJ, 2026-12-04):** the adapter maps a result above `0xFFF`
  to `uncorrectable: true` and `lich_cnt > 5` to `lich_ok: false`, from
  observed behaviour. N1ADJ asked SP5WWP to document the values
  (`investigations/F-204-libm17-doc-request.md`). If the documentation says
  otherwise, change the adapter and re-run.
- **After mapping:** 11 of the 13 vectors pass. The other two,
  `golay/decode/fff-4err-1` and `-2`, are F-206.
- **Fixed in `6da6f3d` (libm17 1.4.4, 2026-12-05):** `m17.h` now names both
  values (`M17_GOLAY_UNCORRECTABLE`, `M17_LICH_CNT_INVALID`) and documents
  the error returns of the decoders, `decode_LICH`, `extract_LICH`,
  `gen_frame*`, `set_LSF*`, `encode_callsign_*` and
  `get_LSF_meta_position`. The adapter now uses the named constants.

## F-205: libm17 header and library differ

- `m17.h` at `5b3ea2f` declares `set_LSF`, `set_LSF_meta*`, `get_LSF_meta_position`
  and `update_LSF_CRC`; the CMake build's `libm17.a` does not define them
  (seen with `nm`). The adapter does not use them. Noted.
- **Upstream `49c3010`:** fixed; all are defined.

## F-206: libm17 Golay decoder misses some 4-error words

- **libm17 `49c3010`.** Vectors failing: `golay/decode/fff-4err-1` and
  `fff-4err-2` (expected `uncorrectable: true`; `golay24_sdecode` returns
  `0x0FFF`, not the `0xFFFF` it uses to flag a word, F-204).
- **Exhaustive check** (a scratch C program against the built library, public
  API only, hard inputs `0x0000`/`0xFFFF`, every data word):
  - 0 to 3 errors: all 9,424,896 patterns corrected.
  - 4 errors: of 43,524,096 patterns, 43,440,528 are flagged. 83,568 (0.19%)
    are not: 69,640 return a **different** data word, 13,928 return the
    transmitted one.
  - Data `0xFFF` is never flagged: all 10,626 of its 4-error patterns
    return `0x0FFF`. Every other data word is flagged for most patterns.
- **Why it matters:** a hard-decision word with 4 errors is equally far
  (distance 4) from six codewords, so no decoder can choose among them. Most
  are flagged; the rest are silently decoded, and four times in five to the
  wrong data. In the LICH that means a wrong LSF chunk accepted as good.
- **Spec:** silent (F-004); the flag is this project's requirement.
  - Every unflagged result is a data word from `0xF00` to `0xFFF` (all
    83,568). No 4-error pattern decoding to a word below `0xF00` escapes
    the flag.
- Cause not investigated (source not read). The pattern suggests the
  uncorrectable check and the top four data bits interact, but that is a
  guess from outside.
- **Reported:** `investigations/F-206-libm17-golay-report.md`, sent to
  SP5WWP by N1ADJ.
- **Fixed in `6da6f3d` (libm17 1.4.4):** the same exhaustive check flags all
  43,524,096 four-error patterns and still corrects every 0-3 error pattern.
  Both `fff-4err` vectors pass.

## F-302: OpenRTX preamble is 160 ms

- **Vectors:** `baseband/encode/voice`, `baseband/encode/packet` (reported
  against tolerances, not judged).
- **Observed:** the `Modulator` output has 768 symbols (160 ms) of
  alternating outer symbols before the LSF sync burst. The reference
  receiver finds the expected transmission starting 576 symbols (0.12 s)
  into the output.
- **Header:** `sendPreamble()`: "Send an 80ms long transmission preamble."
  The adapter calls it once. Why the output is twice that long was not
  investigated (source not read).
- **Spec:** §1.4.1, "shall consist of 40 ms (192 symbols)"; ≥ 40 ms in
  §2.8.2 (F-020).
- **Effect on interoperability:** probably none. A longer preamble only
  delays the start.
- **Closed (N1ADJ, 2026-12-05):** ≥ 40 ms is the intent (F-020), so 160 ms
  conforms. That the output is twice the header's 80 ms is OpenRTX's own
  matter and not a conformance issue.

## F-401: pyM17 Golay decoder misses some 4-error words

- **Vectors failing:** `golay/decode/fff-4err-1` and `fff-4err-2`. Both
  expect `uncorrectable: true`. `golay24_soft_decode` returns `0xFFF`; its
  docstring says it returns None "if uncorrectable or ambiguous".
- **Check** (scratch script, public API only, hard inputs `0`/`0xFFFF`):
  - 0 to 3 errors: all 148,736 patterns for 64 random data words corrected.
  - Data `0xFFF`: none of its 10,626 four-error patterns is flagged. All
    return `0xFFF`.
  - 200,000 random 4-error patterns over all data words: 199,605 flagged,
    63 return the transmitted word, 332 return a **different** one. Every
    unflagged result is a data word from `0xF00` up.
- **Same pattern as libm17 `49c3010` (F-206):** about 0.2% unflagged, four
  in five of those to wrong data, all at `0xF00` and above, and `0xFFF`
  never flagged. That fits the README's account of the port. libm17 fixed it
  in 1.4.4 (`6da6f3d`).
- **Spec:** silent (F-004). The flag is this project's requirement.
- **Why it matters:** in the LICH, a wrong chunk is accepted as good.
- **Fixed in 0.3.1** (`3c00348a`, "follow libm17 1.4.4", 2026-12-06). Both
  vectors pass. The same check: all 10,626 four-error patterns of `0xFFF`
  and all 200,000 random 4-error patterns flagged; 0 to 3 errors still all
  corrected.
