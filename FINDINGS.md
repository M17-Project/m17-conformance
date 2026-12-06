# Findings

**Not public.** N1ADJ reviews this file before anyone else sees it
(REQUIREMENTS.md §11.5). Do not open issues on other projects from it.

Spec: M17 2.1.1, `M17_spec` commit `9ae2874d`. Section numbers are those of
the built PDF.

Each entry gives the vectors involved, what each side produced, the spec
text, and which reading looks right. Nothing here was resolved by changing
the generator or an implementation to agree.

Status values: **open** (needs N1ADJ), **decided** (N1ADJ decided; see the
entry), **noted** (no action proposed).

| ID | Kind | Summary | Status |
| --- | --- | --- | --- |
| F-001 | Spec / requirements | Invalid callsign characters encode as space; requirements expected rejection | decided: vectors dropped; raise with spec |
| F-002 | Spec ambiguity | Convolutional encoder initial state and flush bit values not stated | open |
| F-003 | Spec ambiguity | Encoder behaviour for callsigns over 9 characters not stated | open |
| F-004 | Spec ambiguity | Golay decoder behaviour for uncorrectable words not stated | decided: keep flag_error |
| F-005 | Spec ambiguity | Golay parity bit sense (even/odd) not stated in text | noted |
| F-006 | Spec wording | "Reserved addresses can be used by applications" contradicts the address table | open |
| F-007 | Spec / vector design | Decoding of extended-range addresses is left to developers; vectors required a category | decided: not judged |
| F-008 | Spec ambiguity | Order of the four 12-bit LICH parts not stated | noted |
| F-009 | Spec ambiguity | Whether a callsign decoder strips trailing spaces | noted |
| F-010 | Spec editorial | Copy-paste slips in the Packet and BERT sections | open |
| F-011 | Spec licensing | Code listings in the spec are GPLv2 | open |
| F-012 | Spec ambiguity | Receiver handling of reserved TYPE values, and of encryption in Packet Mode, not stated | open |
| F-013 | Spec ambiguity | PRBS9 "state of 1" does not say which cell holds the 1 | open |
| F-014 | Spec ambiguity | BERT resync "period of 128 bits": sliding or block window | open |
| F-015 | Spec ambiguity | Data type specifier "same format as UTF-8": surrogate range and decoder checks | noted |
| F-016 | Spec ambiguity | Receiver behaviour when a transmission ends without EoT | open |
| F-017 | Spec ambiguity | RRC filter gain, and where the ±0.8/±2.4 kHz deviations are measured | open |
| F-018 | Spec ambiguity | RRC filter is only partly fixed ("recommended", "should", no tap formula) | open |
| F-019 | Spec gap | No receiver requirements: noise, frequency or timing tolerance, polarity | open |
| F-020 | Spec inconsistency | Preamble "shall consist of 40 ms" in one place, "≥ 40 ms" in another | decided: ≥ 40 ms is the intent; raise with spec |
| F-021 | Vector design | Interop vectors counted "received nothing" (packet) and "lost some frames, none wrong" (stream) as failures | decided: `no_wrong_data` |
| F-101 | go-m17 vs spec | `EncodeCallsign` rejects strings the spec says encode | open |
| F-102 | go-m17 vs spec | `HardDecode24` rejected correctable words before decoding | fixed in v0.10.4 |
| F-103 | go-m17 vs vectors | `DecodePunctured` ignored the zero start state | fixed in v0.10.4 |
| F-104 | go-m17 vs spec | Data type specifiers above U+10FFFF (and surrogates) encode as U+FFFD | open |
| F-105 | go-m17 vs spec | `NewPacket` sets Data Type 01, a field reserved in Packet Mode | open |
| F-106 | go-m17 vs spec | Transmitter derives LICH_CNT from FN instead of counting from 0 | noted |
| F-107 | go-m17 API | No public API to decode or produce baseband samples; Layer 5 cannot be run | fixed in v0.10.5 |
| F-108 | go-m17 build | `modem` package does not build as a dependency: `go.mod` replaces `yobert/alsa`, which applies only in the main module | open |
| F-109 | go-m17 transmitter | The last 4 symbols of the EoT marker are not in the baseband output (as OpenRTX, F-303) | open |
| F-110 | go-m17 receiver | Decodes nothing at ±1000 Hz frequency offset or more (OpenRTX: ±2000 Hz) | open |
| F-201 | libm17 | `decode_LSF` aborts the process (5b3ea2f) | closed: old version, fixed in 49c3010 |
| F-202 | libm17 vs vectors | `viterbi_decode_punctured` disagrees on `viterbi/lsf-isolated-16`, as go-m17 did before F-103 | closed: old version, fixed in 49c3010 |
| F-203 | libm17 vs spec | `gen_eot` writes zeros in half the EoT marker | closed: old version, fixed in 49c3010 |
| F-204 | libm17 API | Uncorrectable words are reported only by undocumented sentinel values | fixed in 6da6f3d (documented) |
| F-206 | libm17 vs vectors | `golay24_sdecode` leaves 0.19% of 4-error words unflagged, including every one for data `0xFFF` | fixed in 6da6f3d |
| F-205 | libm17 build | Header declares `set_LSF*` and `update_LSF_CRC`; the CMake build does not provide them | closed: old version, fixed in 49c3010 |
| F-301 | OpenRTX API | `Callsign` text for broadcast and zero addresses is "ALL" and "INVALID", the same as the standard callsigns ALL and INVALID | noted |
| F-302 | OpenRTX vs spec | `Modulator` sends a 160 ms preamble (header: 80 ms; spec: ≥ 40 ms) | closed: conforms (F-020) |
| F-303 | OpenRTX transmitter | The last 4 symbols of the EoT marker are not in the `Modulator` output | open |
| F-304 | OpenRTX | `Modulator` output and `Demodulator` input use opposite signs for the same symbol | open |
| F-305 | OpenRTX API | `FrameDecoder` reports a stream frame it did not decode; the caller gets the previous frame again | open |
| F-401 | pyM17 vs project | Golay soft decoder leaves some 4-error words unflagged, as libm17 did before 1.4.4 (F-206) | open |
| F-402 | pyM17 vs spec | Data type specifiers of 128 and up are written as one raw byte, not UTF-8; 256 and up raise | open |
| F-501 | m17rt receiver | Decodes nothing at ±1000 Hz frequency offset or more; loses voice frames at −500 Hz | open |

---

## F-001: Invalid callsign characters encode as space

- **Spec:** A.1, Table "Callsign Alphabet": value 0, space, is "Also, any
  invalid character".
- **REQUIREMENTS.md:** the Layer 1 table lists "invalid characters (expected:
  rejected)".
- **Vectors:** `callsign/encode/invalid-char-bang` (`N0CALL!` → same address
  as `N0CALL`, `0x00004b13d106`), `callsign/encode/invalid-lowercase`
  (`n0call` → only the digit survives, 27 × 40 = `0x000000000438`, which
  decodes as `" 0"`).
- **go-m17 v0.10.3:** rejects `N0CALL!`; uppercases `n0call` and returns
  `0x00004b13d106`.
- **Reading:** the spec text is unambiguous, so the vectors follow it and are
  tagged `spec-literal`. But mapping lowercase letters to spaces is almost
  certainly not what anyone wants on the air, and every implementation I would
  expect uppercases or rejects. **Candidate spec issue:** say whether encoders
  must uppercase, reject, or map to space, and whether "invalid character" is
  meant for decoders only.
- **Decision (N1ADJ, 2026-12-03):** dropped both vectors until the spec says
  what encoders do with characters outside the alphabet. The vector set now
  has no invalid-character cases.

## F-002: Convolutional encoder start state and flush bits

- **Spec:** Appendix C gives G1 = 1 + D³ + D⁴ and G2 = 1 + D + D² + D⁴, read
  alternately, with 4 "tail bits" appended. §2.7, §2.8.1 and §2.9.1 call them
  "flush bits". Neither the initial register contents nor the value of the
  tail bits is stated.
- **Generator:** register starts at zero; tail bits are zero.
- **go-m17:** agrees (all 81 Layer 2 vectors and every `conv/` vector match).
- **Reading:** zero for both is the only sensible reading, but it should be
  written down. **Candidate spec issue.**
- **Why it matters (from F-103):** a decoder that does not assume the zero
  start state can face exact ties that a zero-start decoder does not.
  `viterbi/lsf-isolated-16` is one: with an unknown start, two paths are
  equally close. So the "corrected" Viterbi vectors, and the library fix in
  F-103, both depend on this unstated rule. That makes the spec issue more
  pressing than it first looked.

## F-003: Callsigns longer than 9 characters

- **Spec:** A.1 says up to nine characters fit. Nothing says what an encoder
  does with more: reject, truncate, or something else.
- **Vectors:** none generated.
- **go-m17:** rejects (not tested by a vector).
- **Candidate spec issue.** Once the spec says, add a vector.

## F-004: Golay decoding of uncorrectable words

- **Spec:** Appendix D defines only the encoder.
- **REQUIREMENTS.md:** "4 errors (reported as uncorrectable, or the spec's
  defined behaviour)".
- **Vectors:** `golay/decode/*-4err-*` (12 vectors) expect
  `uncorrectable: true`, `decoder_expectation: flag_error`, tagged
  `spec-silent`. A bounded-distance decoder always detects 4 errors (minimum
  distance 8). A soft or complete decoder may instead return a codeword 4 bits
  away, which these vectors would fail.
- **go-m17:** passes all 12.
- **Decision (N1ADJ, 2026-12-03):** keep `flag_error`. A guess 4 bits from
  the received word is not safe to use, so a receiver should know. This is a
  project requirement, not a spec one; the vectors stay tagged `spec-silent`.

## F-005: Golay parity bit sense

- **Spec:** Appendix D: "The check bits and an additional parity bit are
  appended". Even or odd is not stated.
- **Generator:** even parity. This matches the printed G matrix (every row has
  weight 8) and the printed H matrix, which unit tests check against
  (`TestGolayMatchesPrintedMatrix`, `TestGolayPrintedHIsTransposeOfP`).
- **Reading:** the matrices settle it; one word in the text would help.

## F-006: "Reserved" addresses

- **Spec:** A.3, Table "Address Space": `0x000000000000`, category Reserved,
  "For future use". The paragraph after it says the Reserved addresses can be
  used by applications for their own purposes, with encoding and decoding left
  to the developer.
- **Reading:** the paragraph seems to describe the **Extended** range (which
  the table marks "for application use"), not the single reserved address.
  **Candidate spec issue** (wording).

## F-007: Decoding extended-range addresses

- **Spec:** A.3 leaves decoding of non-standard addresses to the developer.
- **Vectors:** `callsign/decode/extended-min` and `extended-max` require only
  `category: "extended"`, not any text.
- **go-m17:** decodes `0xEE6B28000000` as a `#` room name (category mapped to
  extended by the adapter, pass), but rejects `0xFFFFFFFFFFFE` with "encoded
  callsign value (fffffffffffe) is not valid".
- **Reading:** the library is within its rights; the vector asked for more
  than the spec defines.
- **Decision (N1ADJ, 2026-12-03):** both vectors are now
  `decoder_expectation: unspecified`. The harness records the output and does
  not judge it. `reserved-zero`, `broadcast` and `standard-max` still require
  their category.

## F-008: Order of the LICH Golay parts

- **Spec:** §2.8.1 "LICH Contents ECC/FEC": the 48-bit LICH "is partitioned
  into 4 12-bit parts". Order is not stated.
- **Generator:** first 12 bits first, MSB first, each 24-bit codeword sent MSB
  first, following the spec's general MSB-first rule (§2.3 NOTE).
- **go-m17:** agrees (all stream vectors match).

## F-009: Trailing spaces on decode

- **Spec:** A.2 says trailing spaces do not change the address. It does not say
  whether a decoder returns them.
- **Vectors:** `callsign/decode/*` expect no trailing spaces (a decoder that
  stops when the remaining value is zero produces none).
- **go-m17:** agrees.

## F-010: Editorial slips (Packet and BERT sections)

Found while reading; these areas get vectors in Phase 2.

- §2.9.1 figure "Packet Frame Construction" says "prepend Stream Sync Burst";
  it should be the Packet Sync Burst.
- §2.10 the BERT Mode table caption reads "Packet Mode".
- §2.10.1 "BERT Contents ECC/FEC": "The 197 Type 1 bits of the Packet
  Contents"; should be BERT Contents.
- Phase 2 check: the packet and BERT vectors follow the evident intent (the
  Packet Sync Burst `0x75FF`, BERT Sync Burst `0xDF55`, 197 BERT Contents
  bits). Nothing else in these sections turned up.

## F-011: GPLv2 code listings

- **Spec:** the Licenses front matter puts software included in the spec under
  GPLv2. The listings are the address encoder and decoder (A.4, A.5), the
  MATLAB Golay snippet (Appendix D) and three `PRBS9` C++ fragments
  (Appendix G).
- **Effect:** a permissively licensed clean-room implementation cannot copy
  them. The generator here was written from the prose, tables and equations
  only (see PROVENANCE.md).
- **Suggestion:** relicense the listings (MIT or CC0), or mark them clearly as
  informative. **Candidate spec issue.**

## F-012: Reserved TYPE values at the receiver

- **Spec:** §3.1.2: "Reserved bits shall be set to zero by the transmitter
  and ignored by the receiver." The Data Type table lists `00` as Reserved,
  the Encryption Type table lists `11` as "Other/reserved", the key-length
  table lists subtype `11` as reserved, and the META type table lists `11`
  as Reserved. §3.3.1: "Packet Mode does not support encryption or
  signatures."
- **Reading:** "reserved bits" clearly covers TYPE bits 15..12, and by the
  §3.3.1 table also the fields marked Reserved in Packet Mode (Data Type,
  Signed Stream). Those vectors are judged: the receiver decodes as usual
  (`robust/type/reserved-bits-set`, `robust/type/packet-reserved-fields-set`).
  The spec says nothing about reserved *values* of defined fields, nor about
  a Packet Mode LSF that asks for encryption. REQUIREMENTS.md expected "must
  not decode as voice where the spec says so"; the spec does not say so.
- **Vectors:** `robust/type/data-type-00`, `encryption-type-11`,
  `scrambler-subtype-11`, `meta-type-11`, `packet-encrypted`:
  `unspecified`, outputs recorded.
- **go-m17 v0.10.4:** decodes all five as ordinary traffic (stream payloads
  delivered; the encrypted packet delivered as plain data).
- **Candidate spec issue:** say what a receiver does with each reserved value
  (for example: a stream with Data Type 00 or Encryption Type 11 must not be
  played as voice; a Packet Mode LSF with encryption set is discarded). This
  also bears on N1ADJ's V2.x proposal, whose escape mechanisms rely on
  receivers failing safe.

## F-013: PRBS9 initial state

- **Spec:** Appendix G.1: "The PRBS9 SHOULD be initialized with a state of 1."
  The figure "M17 LFSR" numbers the cells 1..9, feeds cells 5 and 9 back into
  cell 1, and outputs the new bit.
- **Ambiguity:** "a state of 1" does not say whether the 1 is in cell 1 (the
  input end) or cell 9. The two readings give the same sequence at different
  phases: with cell 1 = 1 the output starts `00001000010...`; with cell 9 = 1
  it starts with a 1.
- **Generator:** cell 1 = 1 (state as an integer with cell 1 in bit 0, the
  natural reading of the figure). Tagged `prbs9-init`: `prbs9/sequence`,
  `bert/encode/first-3`, `tx/encode/bert-4-frames`. Receivers are not
  affected, since the BERT receiver self-synchronizes.
- **Cross-check:** neither go-m17 nor libm17's public API generates PRBS9,
  so nothing has confirmed either reading. (libm17's GPL listing in
  Appendix G was not read.)
- **Candidate spec issue:** give the first few output bits.

## F-014: BERT resynchronization window

- **Spec:** Appendix G.2.3: "The receiver must keep track of the number of bit
  errors over a period of 128 bits. If more than 18 bit errors occur, the
  synchronization process starts anew."
- **Ambiguity:** a sliding window of the last 128 bits, or consecutive
  128-bit blocks? They lose sync at different points and so count different
  numbers of bits and errors.
- **Generator:** consecutive blocks of counted bits. Judged BERT receiver
  vectors keep every 128-bit stretch at 18 errors or fewer, so either reading
  gives the same result; `robust/bert-receive/dropped-frame`, which forces a
  resync, is `unspecified`.
- Also unstated: the receiver's LFSR contents before synchronization, which
  moves the point of sync by up to 9 bits. Vectors compare only the error
  count, not the bits counted.

## F-015: Data type specifier format

- **Spec:** §3.3.2: the specifier "is a variable-length encoding using the
  same format as UTF-8" with values "between 0 and 2^21-1".
- **Notes:** UTF-8 proper excludes U+D800..U+DFFF and values above U+10FFFF,
  which this range includes. The generator applies the UTF-8 bit layout to
  any value below 2^21 (`packet/specifier/1fffff` is `f7 bf bf bf`). Nothing
  says whether a decoder must reject overlong encodings. No vector uses the
  surrogate range. See F-104 for what a UTF-8 library does here.

## F-016: Transmission without EoT

- **Spec:** §1.4: a transmission "shall consist of a Preamble, a
  Synchronization Burst, Payload, and an End of Transmission marker." §2.9:
  "Packet Mode is ended with an End of Transmission frame."
- **Ambiguity:** nothing says what a receiver does when the EoT never comes,
  for example whether a complete packet with a good CRC is delivered.
- **Vectors:** `robust/packet/no-eot` is `unspecified`. For streams, the
  truncated vectors judge only what is unambiguous: every received frame is
  delivered with the right FN, and whether an end-of-stream frame arrived.
- **go-m17 v0.10.4:** delivers the packet.

---

## F-017: RRC gain and the deviation reference

- **Spec:** §1.2, table "Dibit Symbol Mapping to 4FSK Deviation": +3 → +2.4
  kHz, +1 → +0.8 kHz, −1 → −0.8 kHz, −3 → −2.4 kHz. §1.3: impulses pass
  "through a root-raised-cosine (alpha=0.5) shaping filter before frequency
  modulation at the transmitter and again after frequency demodulation at
  the receiver."
- **Ambiguity:** a root-raised-cosine filter alone does not have zero
  intersymbol interference, so the transmitted frequency at a symbol instant
  is not exactly ±0.8 or ±2.4 kHz; it overshoots and varies with the
  neighbouring symbols. The table could mean (a) the instantaneous deviation
  of the transmitter at symbol instants, which RRC shaping cannot meet, or
  (b) the deviation per symbol unit, so the ideal values appear after the
  receiver's matched RRC (full raised cosine, zero ISI). The filter's gain is
  not stated either, so (b) also needs a normalisation.
- **Generator's reading:** (b). At s samples per symbol the taps are scaled
  so their sum of squares is s (unit energy times √s). The transmitter's
  RRC followed by the receiver's, scaled by 1/s, is then a raised cosine with
  peak 1 at any sample rate: the matched filter returns ±800 Hz and ±2400 Hz
  at symbol centres, and the transmitted signal itself swings to roughly
  those deviations, as a radio's would. Samples are in Hz; the taps are
  published in `vectors/baseband/rrc-taps.json`. The transmitter checks fit
  the deviation scale, so they accept any filter gain that puts the symbols
  at 800 Hz per unit after a matched filter.
- **Candidate spec issue:** say which reading is meant and give the filter
  gain.

## F-018: RRC filter only partly fixed

- **Spec:** §1.3: alpha 0.5; "Upsampling by a factor of 10 is recommended
  (48000 samples/s)"; the filter "should span at least 8 symbols (81 taps at
  the recommended upsample rate)."
- **Open:** the tap formula (presumably the standard RRC impulse response),
  its value at t = 0 and t = ±T/(4α), truncation or windowing, and any span
  above 8 symbols are left to the implementer. Other sample rates are
  allowed. REQUIREMENTS.md's 24 kHz (5 samples per symbol, 41 taps for 8
  symbols) is not in the spec.
- **Effect:** two conforming transmitters can produce different samples, so a
  baseband *encode* vector cannot be judged sample for sample. Baseband
  vectors will be decode vectors, with the taps used published (as
  REQUIREMENTS.md asks).

## F-019: No receiver requirements at the physical layer

- **Spec:** silent on receiver sensitivity or BER targets, carrier frequency
  tolerance, symbol clock tolerance and timing recovery. §1.2 fixes the
  polarity (+3 is a positive deviation); nothing says whether a receiver
  should also accept an inverted signal, which some radios' discriminator
  outputs produce.
- **Effect:** impairment vectors (frequency offset, clock error, deviation
  error, inverted polarity, noise) cannot be judged on spec grounds. They are
  `no_wrong_data` (F-021) and tagged `interop`, and the harness reports
  per-impairment results for information. Transmitter checks (deviation,
  polarity, shaping, symbol rate) are reported against tolerances this
  project states, not judged (N1ADJ, 2026-12-05). See
  `investigations/phase-3-baseband.md`.
- **Candidate spec issue:** minimum receiver requirements, or at least the
  frequency and clock tolerances a transmitter must meet.

## F-020: Preamble length

- **Spec:** §1.4.1: "Every transmission shall start with a preamble, which
  shall consist of 40 ms (192 symbols) of alternating outer symbols". §2.8.2,
  the Stream Superframes figure: "PREAMBLE | ≥ 40 ms".
- **Inconsistency:** exactly 40 ms, or at least 40 ms? A longer preamble
  gives a receiver more time to settle and does no harm to one that locks
  on the sync burst, so ≥ 40 ms looks like the intent.
- **Vectors:** the generator sends 192 symbols. `baseband_encode` is
  reported against tolerances, not judged, and a transmitter whose preamble
  is longer shows up as extra symbols before the expected ones (F-302).
- **Candidate spec issue:** make §1.4.1 say "at least 40 ms", or the figure
  say "40 ms".
- **Decided (N1ADJ, 2026-12-05):** ≥ 40 ms is the intent. A longer preamble
  conforms. The generator keeps sending the minimum, 192 symbols, and the
  transmitter check already finds the expected symbols after a longer
  preamble, so nothing changes in the vectors or harness. Spec issue: make
  §1.4.1 say "at least 40 ms (192 symbols)".

## F-021: Interop vectors and partial or no reception

- **Vector design, not spec.** The interop vectors are
  `corrected_or_reject`: decode correctly, or reject, but never deliver wrong
  data. The reject alternatives don't cover two results that deliver no
  wrong data:
  - **Packet, nothing received.** The alternatives are
    `packet_complete: false` or `packet_crc_ok: false`. A receiver that never
    sees a packet frame reports neither key, so it fails. (Voice vectors
    accept `lsf_crc_ok: false`, so the same result passes there.)
  - **Stream, some frames lost.** A receiver that misses the first frames,
    gets the LSF by late entry and delivers the rest correctly fails on
    `fns`.
- **Seen with:** go-m17 v0.10.5, 10 packet offset and inverted vectors (F-110)
  and `voice-24k-clock-minus2000ppm` (FNs 5–11 delivered, all correct).
- **Not changed:** changing what a vector accepts after seeing an
  implementation's output needs N1ADJ's decision.
- **Options:**
  - (a) Add an alternative for "nothing delivered", for example no
    `packet_data` and no `fns`. This needs the harness to match on absent
    keys.
  - (b) Judge interop vectors as "everything delivered is right": each
    delivered FN with its payload, the LSF and the packet must match the
    transmitted ones, and anything may be missing. This needs a new
    comparison mode in the harness.
  - (c) Keep as is, and read these failures as "not received".
  - (b) matches the stated intent best. It would also make F-305 (OpenRTX
    repeating frames) fail on wrong FNs rather than on order.
- **Decided (N1ADJ, 2026-12-05): (b).** New `decoder_expectation`
  `no_wrong_data`, used by all 84 interop vectors
  (`cmd/m17harness/nowrong.go`). Nothing is required. For what is delivered:
  - FNs and payloads are taken as pairs, and must be a subsequence of the
    transmitted ones (in order, none repeated or invented).
  - A boolean may be false, but true only where expected.
  - Anything else must be exact.
  - Each vector also states what its transmission does not carry: packet
    vectors expect empty `fns`/`payloads`, voice vectors
    `packet_complete: false`. So a stream frame delivered from a packet
    transmission, or a packet from a stream, is wrong data.
  - The message says how much was delivered, for example "no wrong data;
    partial: fns+payloads 7 of 12".

  This replaced `corrected_or_reject` and the reject alternatives on those
  vectors; no expected value changed. Results:
  - go-m17 v0.10.5: Layer 5 108 pass, 0 fail (was 97 pass, 11 fail).
  - OpenRTX: 50 pass, 4 fail (was 51 pass, 3 fail), all F-305. The new
    fourth is `voice-24k-inverted`: OpenRTX delivered a cleared frame (FN 0,
    zero payload), which the old `lsf_crc_ok: false` alternative let
    through.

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

## F-105: go-m17 `NewPacket` sets a reserved field

- **Found reading the library**, not by a vector: `NewPacket` builds its LSF
  with `NewLSF(..., LSFTypePacket, LSFDataTypeData, 0)`, so every packet LSF it
  makes has Data Type 01 (TYPE `0x0002`).
- **Spec:** §3.3.1: Data Type is Reserved in Packet Mode, and §3.1.2:
  reserved bits "shall be set to zero by the transmitter".
- **Effect:** none on conforming receivers, which ignore the field
  (`robust/type/packet-reserved-fields-set`). Suggest Data Type 00.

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

## OpenRTX (F-301 to F-305)

OpenRTX upstream `95f7c420` (2026-12-05). The M17 sources were built from
`git archive` of that commit and not read. The adapter was written from the
M17 headers and the interface survey (PROVENANCE.md). The baseband input
scale is the adapter's default of 4 s16 units per Hz, with `invertPhase`
false.

**Transmitter results come from the `PLATFORM_LINUX` build.** The adapter
builds with `PLATFORM_LINUX`, the define OpenRTX's Linux emulator uses. On
that build `Modulator` writes its samples to a file; on a radio they go
through the audio stream API instead. F-302 to F-304 were seen in the file
output. Whether the radio path sends the same samples was not checked.

The survey's flagged Modulator issue (detail passed on by N1ADJ,
2026-12-05) is about audio stream ownership, not samples:
- On a `PLATFORM_LINUX` build, `start()` skips opening the audio path and
  stream but still marks the modulator running.
- `stop()` and `terminate()` then release a path and stop a stream whose
  IDs were never assigned. In the emulator that can stop whichever stream
  holds slot 0, likely the microphone input.
- Radio builds are not affected.

It does not explain F-302 to F-304, and it does not affect this adapter.
The adapter calls `init()` before `start()`, and the stray calls reach its
no-op stubs. This is not a conformance finding and is not tracked here.

Results: 297 pass, 4 fail, 629 skipped, 10 recorded (after F-021; before
it, 298 and 3). The 4 failures are all `baseband/interop` vectors at
24 kHz (F-305). Layers 1 to 4 have no failures.

## F-301: OpenRTX callsign text for special addresses

- `Callsign` turns the broadcast address `FFFFFFFFFFFF` into the text "ALL"
  and the zero address into "INVALID"; `Callsign("ALL")` and
  `Callsign("INVALID")` encode to those addresses. The header documents
  neither; both were found by round trips.
- The standard encodings of the callsigns ALL (`000000004CE1`) and INVALID
  also decode to "ALL" and "INVALID". As text, the special addresses and
  those two callsigns look the same, although `call_t` keeps them apart.
- **Spec:** §2.5.1 and the Address Encoding appendix define the addresses;
  how an application shows them as text is left to it.
- **Adapter:** reads "ALL" as broadcast and "INVALID" as reserved. All
  `callsign/` vectors then pass; none uses those two callsigns.
- **Effect:** small. A station that is really called ALL would be shown, and
  may be handled, as broadcast; no one can be called INVALID.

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

## F-303: OpenRTX transmission ends before the EoT marker does

- **Vectors:** `baseband/encode/voice` and `baseband/encode/packet`, with
  `symbol_errors` 4 against a stated tolerance of 0. They are symbols
  188–191 of the final frame, the EoT marker.
- **Observed:** the `Modulator` output stops at the end of the EoT frame's
  sample block. The last 4 symbols' pulses would peak after that (the
  shaping filter's delay), so those symbols are cut short or missing.
  `stop()` does not add them.
- **Spec:** §1.4.5: the EoT marker is 192 symbols repeating the EoT pattern.
- **go-m17 v0.10.5 does the same** (F-109), by the same 4 symbols.
- **Effect on interoperability:** small. A receiver that needs the whole EoT
  marker could miss it. The `rms_error` of 0.060 on the packet vector (stated
  tolerance 0.05) also comes from the cut-off tail.

## F-304: OpenRTX transmit and receive use opposite signs at the sample level

- **Observed:**
  - `Modulator` with `invertPhase(false)` outputs a +3 symbol as negative s16
    samples. The reference receiver measures polarity −1 at about 7,250 s16
    per symbol unit, so ±3 is about ∓21,800.
  - `Demodulator::sample(s, false)` decodes every clean 24 kHz vector with
    +3 as positive samples, the spec's polarity (§1.2). It decodes none of
    them with `invertPhase` true.
  - OpenRTX's own output, fed back to its own demodulator with the same
    `invertPhase` setting, would therefore be inverted.
- **Not known from outside:** whether each platform's radio hardware
  inverts one path, which the per-platform `invertPhase` settings would
  then undo. The harness does not judge polarity for output in s16 units.
- **Not the survey's flagged issue**, which concerns audio stream IDs in
  the Linux emulator (see the note above F-301).

## F-305: OpenRTX `FrameDecoder` repeats the previous stream frame

- **Vectors failing:**
  - `baseband/interop/voice-24k-clock-plus2000ppm`: FNs 0, 1, 1, 1, …;
    10 frames repeat the one before.
  - `baseband/interop/voice-24k-clock-minus2000ppm`: FNs 0, 0, 0, 0, 7, 7, 9,
    9, 0x800B; 5 repeats.
  - `baseband/interop/packet-24k-inverted`: two stream frames with FN 0 and
    an all-zero payload, from a packet transmission.
  - `baseband/interop/voice-24k-inverted`: one stream frame with FN 0 and an
    all-zero payload (the cleared frame). This failed only once F-021's
    `no_wrong_data` replaced the old reject alternative.
  - In each, the first frame delivered is the cleared frame (FN 0, zeros),
    not the transmitted frame 0.
- **Observed:** after a frame whose sync burst says stream,
  `decodeFrame()` returns `FrameType::STREAM` even when the frame was not
  decoded. `getStreamFrame()` then returns the previous frame again, or the
  cleared frame when there was none. The repeats match the previous frame in
  both FN and payload, which a real stream never does. When a frame failed,
  the header documents no way to tell. (`FrameDecoder.hpp` declares a
  `MAX_STREAM_BIT_ERRORS` constant; whether it is involved is unknown.)
- **Inverted input:** the LSF sync burst, inverted, is the stream sync burst
  (and an inverted stream burst is the LSF burst). So an inverted
  transmission arrives as stream frames, or as LSFs that fail their CRC. The
  voice case is rejected because its LSFs fail the CRC. In the packet case
  the reported stream frames are the problem.
- **Adapter:** reports what an application calling the API would get, every
  `STREAM` result with `getStreamFrame()`. It also reports
  `openrtx_repeated_stream_frames` as a diagnostic. Dropping the repeats in
  the adapter would make OpenRTX look better than its API is.
- **Spec:** silent on receiver behaviour (F-019). The vectors' only demand is
  no wrong data.
- **Effect on interoperability:** a radio receiving a weak or off-frequency
  signal could play a voice frame twice, or play a frame that never
  arrived, instead of a gap. Clean signals, ±1000 ppm and every frequency
  offset up to ±2 kHz decode correctly.
- **Standalone repro (2026-12-05):** `FrameEncoder` and `FrameDecoder`
  alone, with a stream frame corrupted after its sync word, show the same
  thing: `STREAM` returned, previous frame repeated. Report drafted in
  `investigations/F-305-openrtx-report.md` for N1ADJ to send.

## pyM17 (F-401, F-402)

pyM17 0.3.0, `M17-Project/pyM17` commit `3d9e47e4` (2026-11-18), AGPL-3.0.
Installed from `git archive` of that commit into a venv (`make
adapter-pym17`). The adapter was written from the README and `pydoc` output
only (PROVENANCE.md).

**Not independent of libm17.** Its README says version 0.2 was "ported from
libm17 and gr-m17" and that its tests compare it with libm17's output. A
pass by both says less than a pass by two separate implementations, and
F-401 is libm17's F-206 again.

Results: 385 pass, 8 fail, 528 skipped, 19 recorded. The failures are F-401
(2) and F-402 (6).
- **Layers 2 to 4:** no failures. Frame decoding goes through
  `decode_lsf`, `decode_stream` and `decode_packet`, and whole
  transmissions through `Receiver`.
- **Layer 5:** transmit only. `phy.modulate` gives the shaped baseband in
  the symbols' own unit. The harness measured 1.0009 units per symbol unit
  and no symbol errors on both encode vectors, so at 800 Hz per unit it is
  at the spec's deviation. Receive is skipped: the README leaves symbol
  timing recovery to the caller.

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

## F-402: pyM17 data type specifiers are one byte

- **Vectors failing:** `packet/specifier/000080` (expected `c280`, got
  `80`). For `0007ff`, `000800`, `00ffff`, `010000` and `1fffff`,
  `build_packet` raises "bytes must be in range(0, 256)".
- **Spec:** §3.3.2: the specifier "is a variable-length encoding using the
  same format as UTF-8".
- **pyM17:** `build_packet(protocol: int, data)` writes `protocol` as one
  byte. `Packet(protocol, data, crc_ok)` from the receiver carries one
  protocol byte, with any further specifier bytes left at the start of
  `data`. (Not read from source: the pydoc and the outputs show it.)
- **Effect:** none for today's defined protocols, which are all below 0x80.
  Values 0x80 to 0xFF go out as a byte that is not valid UTF-8 and is read
  differently by a UTF-8 receiver. The adapter's packet vectors pass because
  it hands pyM17 the specifier bytes inside the data (`packet/encode/
  specifier-4byte`).
- **Reading:** follow §3.3.2, or limit the API to 0 to 127 and say so.
  Compare F-104 (go-m17) and F-015.

## m17rt (F-501)

m17rt `thombles/m17rt` commit `3fde2966` (2025-07-24), MIT. The adapter
(`adapters/m17rt`, Rust) depends on the `m17core` crate at that commit
through Cargo's `git` and `rev`. It was written from the README files and
`cargo doc` output only (PROVENANCE.md).

m17core's public API is the CRC, addresses, the modem and the TNC. Its
coding steps are internal to the modem, and the modem takes samples, so
only Layer 1 CRC and callsign vectors and Layer 5 can be run.

Results: 120 pass, 0 fail, 816 skipped, 4 recorded.
- **Receive:** `SoftDemodulator` takes i16 at 48 kHz, so the 24 kHz
  vectors are skipped. m17rt states no level for its samples. The adapter
  scales Hz to i16 at 3739/800 (about 4.67) units per Hz, the level of
  m17rt's own transmitter as the harness measured it. Every clean 48 kHz
  decode vector passes at any scale from 0.5 to 8.
- **Transmit:** `SoftModulator` and `SoftTnc`, driven by a simulated sound
  card, send packet and voice with no symbol errors at 3739 to 3741 s16 per
  symbol unit. The EoT is complete (compare F-109, F-303).
- **Interop (48 kHz, `no_wrong_data`):** no wrong data in any vector.
  Complete at ±100 and ±500 ppm, deviation ×0.8 to ×1.2, ±250 Hz, packet
  at ±500 Hz, and 20 dB SNR (voice 11 of 12 frames). Nothing at ±2000 ppm
  or inverted. 15 dB SNR: packet nothing, voice 3 of 12 frames. Offsets in
  F-501.

## F-501: m17rt receiver loses frequency offsets of ±1000 Hz

- **Vectors:** `baseband/interop/{packet,voice}-48k-offset-*` (pass under
  `no_wrong_data`, with partial or no delivery).
- **Seen:** at ±1000 Hz and ±2000 Hz nothing is decoded, packet or voice.
  At −500 Hz, voice delivers 10 of 12 frames; at +500 Hz all 12. Packet
  decodes completely at ±500 Hz.
- **Spec:** sets no receiver tolerance (F-019), so this is not a
  conformance failure.
- **Comparison:** go-m17 also decodes nothing at ±1000 Hz (F-110). OpenRTX
  decodes up to ±2000 Hz at 24 kHz. A DC offset this size is what an
  uncorrected crystal error at UHF can produce, so it affects
  interoperability between radios.

---

## Not findings

- `puncture/*` (12 vectors) are skipped for go-m17: the library punctures only
  inside `ConvolutionalEncode`, so there is nothing to call. Its puncturing is
  covered by the `lsf/` and `stream/` vectors, which pass.
- Ops a library has no function for are skipped, not written in the
  adapter: go-m17 has no BERT mode, no SMS encoder and no single packet frame
  encoder; libm17's public API has no packet assembly, no PRBS9 or BERT
  receiver, no BERT frame decoder, no unpunctured convolutional encoder, and
  no receiver for whole transmissions (so it skips all of Layer 3 and the
  transmission-level Layer 4 vectors).
- OpenRTX skips:
  - Layer 1 units, other than CRC and callsigns, which the adapter does
    not wrap.
  - BERT: `FrameDecoder` has no BERT frame type.
  - `stream_decode`: the LICH is decoded only internally, to rebuild the LSF.
  - Symbol-level `tx_encode` and `preamble`: the preamble exists only as
    baseband.
  - 48 kHz receive vectors: `Demodulator` takes 24 kHz only.
  - The adapter classifies no frames itself. For symbol input it packs each
    192-symbol block with OpenRTX's `setSymbol`, converts it with `softBit`,
    and lets `FrameDecoder` find the type from the sync burst.
- pyM17 skips:
  - `puncture`, `interleave`, `deinterleave`, `randomize`, `derandomize`
    and `symbols_to_bits`: pyM17 does these only inside combined steps
    (`conv_encode`, `phy.bits_to_symbols`, `phy.symbols_to_soft`). Its
    `lsf/`, `stream/` and `packet/` results cover them.
  - BERT, other than `bert_frame_encode`: no PRBS9 generator, BERT
    decoder or BERT receiver.
  - Baseband receive: no symbol timing recovery.
  - The adapter maps dibits to symbols through pyM17's exported
    `SYMBOL_MAP`, as the go-m17 adapter does.
- m17rt skips everything but CRC, callsigns and 48 kHz baseband (see its
  section), and BERT.
- `viterbi/*-random-*` (9 vectors) are past the correction limit, and
  `callsign/decode/extended-*` (2) are left to the developer by the spec;
  all 11 are recorded, not judged.
