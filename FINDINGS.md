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

Findings that are **closed** (no action needed) or **fixed** (the
implementation changed and the vectors pass) are in
[FINDINGS-closed.md](FINDINGS-closed.md). Their IDs are not reused.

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
| F-022 | Spec gap | `@ALL` and `#` text forms are not in the spec; three implementations share them, two do not | decided: specify `@ALL` and hash addresses (M17_spec PR 185) |
| F-301 | OpenRTX API | `Callsign` text for broadcast and zero addresses is "ALL" and "INVALID", the same as the standard callsigns ALL and INVALID | noted |
| F-303 | OpenRTX transmitter | The last 4 symbols of the EoT marker are not in the `Modulator` output | open |
| F-304 | OpenRTX | `Modulator` output and `Demodulator` input use opposite signs for the same symbol | open |
| F-305 | OpenRTX API | `FrameDecoder` reports a stream frame it did not decode; the caller gets the previous frame again | open |
| F-306 | OpenRTX vs proposed spec | `@` and `#` encode as spaces; Extended addresses decode as Standard callsign text | open |
| F-402 | pyM17 vs spec | Data type specifiers of 128 and up are written as one raw byte, not UTF-8; 256 and up raise | open |
| F-501 | m17rt receiver | Decodes nothing at ±1000 Hz frequency offset or more; loses voice frames at −500 Hz | open |
| F-502 | m17rt vs spec | `Callsign` drops characters outside the alphabet, so `#ABC` encodes as ABC | open |
| F-601 | MMDVMHost API | `decode24128` returns false for some words it corrected, so false does not mean uncorrectable | open |
| F-602 | MMDVMHost vs vectors | `CM17Convolution::decodeLinkSetup` disagrees on `viterbi/lsf-isolated-16`, as go-m17 and libm17 did before their fixes | open |
| F-603 | MMDVMHost vs spec | Streams from the network are transmitted with the end-of-stream bit cleared in the last frame | open |
| F-604 | MMDVMHost relay | Received streams are forwarded with the end-of-stream bit cleared, plus a made-up last frame (FN `0x8000`, Codec 2 silence) | open |
| F-605 | MMDVMHost relay | Network streams are transmitted with SRC replaced by the station's own callsign | noted |
| F-606 | MMDVMHost vs M17_inet draft | Stream datagrams are sent with a zero CRC; the M17 Internet Interface draft calls for the CRC of the packet | open |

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

## F-022: `@ALL` and `#` callsign forms

- **Spec:** A.1 and A.3 define the BROADCAST address and the Extended range
  ("for application use") but no text for either. A.5 points to libm17 for
  "how to use part of the Extended address space".
- **Seen (black-box, `callsign_encode` and `callsign_decode`, 2026-12-08):**
  - go-m17, libm17 and pyM17 agree. `@ALL` (any case) encodes to
    `0xFFFFFFFFFFFF`. `#` followed by up to 8 alphabet characters encodes
    to `0xEE6B28000000` plus their Standard encoding: `#ABC` is
    `0xEE6B28001311`, `#........` is `0xF46108FFFFFF`. Decoding reverses
    both.
  - go-m17 rejects `#` alone but encodes `# ` to `0xEE6B28000000`, which it
    decodes as `#`. It rejects Extended addresses above `0xF46108FFFFFF`.
  - m17rt and OpenRTX support neither form (F-502, F-306).
- **SP5WWP (issue 1 on this repo, P-12):** `#` valid only as the first
  character, selecting the Extended range; `@ALL` the broadcast case.
- **Decision (N1ADJ, 2026-12-08):** the spec proposal (P-12) specifies
  `@ALL` and leaves the `#` mapping to applications, within the Extended
  range "for application use". The encoder rules (uppercase; reject
  characters outside the alphabet and over-long input) then apply to
  Standard callsigns only. Vectors: none until the spec change is merged
  and re-pinned; Extended decodes stay `unspecified` (F-007).
- **Revised (SP5WWP's review of M17_spec PR 185, accepted by N1ADJ,
  2026-12-09):** the PR now specifies hash addresses too:
  - `#` and up to eight characters encode as a Standard callsign plus
    40^9, `0xEE6B28000001` to `0xF46108FFFFFF`; a decoder returns `#` and
    the decoded characters. This is the go-m17, libm17 and pyM17 mapping.
  - A hash address shall not be a source address.
  - `0xEE6B28000000` becomes Reserved; the rest of the Extended range,
    `0xF46109000000` to `0xFFFFFFFFFFFE`, stays for application use.
  - An encoder rejects a Standard callsign with no character other than
    space, so blank input, and `#` with nothing but spaces after it, are
    rejected.
- **Seen against the PR text (black-box, 2026-12-09):**
  - go-m17, libm17 and pyM17 encode "" and "   " to `0x000000000000`
    instead of rejecting them.
  - libm17 and pyM17 encode `#` to `0xEE6B28000000`; go-m17 rejects it.
    All three encode `# ` and `#   ` to `0xEE6B28000000` and decode that
    address as `#`. Under the PR these inputs are rejected and the
    address is Reserved.
  - All three reject `#ABCDEFGHI` (nine characters after `#`), as the PR
    requires, and encode `#a` as `#A`.
  - m17rt and OpenRTX: see F-502 and F-306.
- **Vectors:** none until the PR is merged and the spec re-pinned. Then:
  hash encodes and decodes, the rejections above, and hash addresses as
  source addresses.

## OpenRTX (F-301 to F-306)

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

## F-306: OpenRTX `@`, `#` and Extended addresses

- **Seen (black-box, 2026-12-08):**
  - `Callsign("@ALL")` is `0x0000000C0328`, the callsign " ALL";
    `Callsign("#ABC")` is `0x00000002FAA8`, " ABC". `@` and `#` become
    spaces, as the A.1 table note ("any invalid character") says. So do
    lowercase letters: `n0call` is `0x000000000438` (F-001).
  - Extended addresses decode as Standard callsign text:
    `0xEE6B28001311` (go-m17's `#ABC`) as "ABC      ",
    `0xEE6B28000000` as nine spaces, `0xF46108FFFFFF` as "........ ",
    `0xFFFFFFFFFFFE` as "NFD4BS.-B".
  - Broadcast text is "ALL" (F-301).
- **Spec 2.1.1:** encoding is what A.1 says; decoding Extended addresses is
  left to developers (F-007). Not a conformance failure today.
- **Against the P-12 proposal:** `@ALL` would have to give the broadcast
  address, and `@`, `#` and lowercase would have to be rejected or
  uppercased. Showing an Extended address as a Standard callsign is still
  allowed unless the spec adds "a decoder shall not present an Extended
  address as a Standard callsign". Shown that way, a `#` room and the
  station of the same name look the same.
- **Against M17_spec PR 185 (2026-12-09):** hash addresses are specified,
  so OpenRTX would not conform for them. `#ABC` would have to encode to
  `0xEE6B28001311`, not " ABC", and `0xEE6B28001311` would have to decode
  as `#ABC`, not "ABC". Seen 2026-12-09: `#`, `# ` and `#a` encode to
  `0x000000000000` (blank, which the PR rejects); `#ABCDEFGHI` is
  truncated to " ABCDEFGH" (`0x30BFE75BBAA8`) instead of rejected.

## pyM17 (F-402; F-401 fixed)

pyM17 0.3.0, `M17-Project/pyM17` commit `3d9e47e4` (2026-11-18), AGPL-3.0;
retested at 0.3.1, `3c00348a` (2026-12-06).
Installed from `git archive` of that commit into a venv (`make
adapter-pym17`). The adapter was written from the README and `pydoc` output
only (PROVENANCE.md).

**Not independent of libm17.** Its README says version 0.2 was "ported from
libm17 and gr-m17" and that its tests compare it with libm17's output. A
pass by both says less than a pass by two separate implementations, and
F-401 is libm17's F-206 again.

Results at 0.3.1: 387 pass, 6 fail, 528 skipped, 19 recorded. The failures
are F-402 (6). At 0.3.0 there were 8, with F-401 (2).
- **Layers 2 to 4:** no failures. Frame decoding goes through
  `decode_lsf`, `decode_stream` and `decode_packet`, and whole
  transmissions through `Receiver`.
- **Layer 5:** transmit only. `phy.modulate` gives the shaped baseband in
  the symbols' own unit. The harness measured 1.0009 units per symbol unit
  and no symbol errors on both encode vectors, so at 800 Hz per unit it is
  at the spec's deviation. Receive is skipped: the README leaves symbol
  timing recovery to the caller.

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

## m17rt (F-501, F-502)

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

## F-502: m17rt drops characters outside the alphabet

- **Seen (black-box, 2026-12-08):** the adapter passes the text to
  `Callsign` as 9 space-filled ASCII bytes and calls `encode_address`.
  - `#ABC` encodes to `0x000000001311` (ABC); `@ALL` to `0x000000004CE1`
    (ALL); `A@B` to `0x000000000051` (AB); `N0CALL!` to `0x00004B13D106`
    (N0CALL). The character is skipped, not turned into a space.
  - `n0call` is uppercased to N0CALL.
  - Extended addresses decode to `Address::Reserved(value)`, with no text;
    broadcast to `Address::Broadcast`.
- **Spec 2.1.1:** A.1 maps an invalid character to space, value 0, which
  would keep its position. Skipping it shifts the characters after it, so
  m17rt differs from the spec text whenever the character is not last.
- **Effect:** `#ABC` (a room in go-m17, libm17 and pyM17, F-022) becomes the
  station ABC. `@ALL` becomes the station ALL, not broadcast; m17rt's own
  way to address broadcast is `Address::Broadcast`. Under the P-12
  proposal all of these would be rejected.
- **Against M17_spec PR 185 (2026-12-09):** `#ABC` would have to encode to
  the hash address `0xEE6B28001311`, and hash addresses would have to
  decode as `#` and the characters; m17rt decodes the whole Extended range
  to `Address::Reserved(value)`. Seen 2026-12-09: `#` and `# ` encode to
  `0x000000000000` (blank, which the PR rejects), `#a` to
  `0x000000000001` (A), and `#ABCDEFGH` to `0x0137FF624B11` (ABCDEFGH).

## MMDVMHost (F-601 to F-606)

MMDVMHost, `M17-Project/MMDVMHost` commit `c6d0a9f7` (2026-12-06), GPLv2
(some files version 2 only). The adapter (`adapters/mmdvmhost`) links its
M17 unit classes. MMDVMHost is a Linux program, so the adapter is built and
run in the bookworm VM, and `bin/adapter-mmdvmhost` runs it there over ssh
(`investigations/mmdvmhost-adapter-plan.md`). It was written from the
README, the headers N1ADJ allowed, and black-box probes of the data layouts
(PROVENANCE.md).

- **Layer 1:** the unit classes (CRC, callsigns, Golay, the three punctured
  Viterbi decoders).
- **Layer 2, encoding:** through `CM17Control` with a real `CM17Network`.
  The adapter stands in for M17Gateway on localhost: it sends MMDVMHost a
  network stream or packet and takes the frames `CM17Control` queues for the
  modem. The datagram layout was found by capturing what `CM17Control`
  sends for known input, and confirmed by sending the captured datagrams
  back (PROVENANCE.md). M17Gateway was not read. The layout turned out to be
  that of the M17 Internet Interface draft (M17 Protocol Specification Part
  II, `M17-Project/M17_inet`): "Stream Mode Packets" and "Packet Mode IP
  Packet". The adapter sends datagrams as that draft defines them, with
  the stream CRC filled in (F-606).
  - `lsf_encode`: the LSF frame MMDVMHost sends before a one-frame stream
    (stream LSFs) or a one-byte RAW packet (packet LSFs).
  - `stream_encode`: MMDVMHost counts LICH chunks from 0 at its first
    frame, so the vector's frame is sent after `lich_cnt` frames with the
    preceding FNs and zero payloads, and the frame at that position is
    judged.
  - `packet_encode`: any Packet Mode LSF, then the vector's data with its
    CRC (computed with `CM17CRC`); the packet frames are judged.
  - For streams the station callsign is set to the vector's source (F-605).
    That is configuration, not processing.
- **Receiving cannot be run from the vectors.** `CM17Control` forwards
  nothing for a lone LSF frame or a lone stream frame, refuses packet frames
  without an LSF, and does not report the LICH. The Layer 3 and 4
  transmissions are symbols, and finding sync in symbols is the modem's
  job. What receiving does was seen by probing instead (F-604).

Results: 182 pass, 6 fail, 741 skipped, 11 recorded. The failures are F-601
(3), F-602 (1) and F-603 (2). All 20 LSF and 11 packet encode vectors pass,
and 17 of 19 stream encode vectors.

- **Encryption Type constants:** `M17Defines.h` names AES `0x01` and
  scrambling `0x02`; spec §3.1.2 has Scrambler `01` and AES `10`. On
  transmit, TYPE passes through unchanged (`lsf/encode/voice-aes-*` and
  `voice-scrambler-*` pass). Whether anything on receive reads the field
  with these values was not seen.

## F-601: MMDVMHost `decode24128`'s result does not separate corrected from uncorrectable

- **Vectors failing:** `golay/decode/fff-2err`, `800-3err-1`, `a5c-3err-1`.
  Each expects the data, which MMDVMHost returns correctly, and
  `uncorrectable: false`. `decode24128(in, out)` returns false.
- **API:** `static bool decode24128(unsigned int in, unsigned int& out)`.
  The header does not say what the bool means. The adapter reports false as
  uncorrectable and also reports the raw value
  (`mmdvmhost_decode24128`).
- **Probe** (public API, 20,000 random words per error count):
  - 0 or 1 errors: always true, data right.
  - 2 errors: true 95.8%, false 4.2%; data right in every case.
  - 3 errors: true 90.1%, false 9.9%; data right in every case.
  - 4 errors: always false; data right in 16.5%, wrong in 83.5%.
- **Reading:** true is safe: it never comes with wrong data. False covers
  both corrected and uncorrectable words, so no reading of the bool passes
  all the vectors: reported as "uncorrectable", it fails these three;
  ignored, the 4-error vectors (which pass now) would fail.
- **Spec:** silent on decoding (F-004). The flag is this project's
  requirement.
- **Effect:** depends on what callers do with false, which the headers do
  not say. If a LICH part is discarded on false, late entry is slower; if
  the data is used anyway, a 4-error part is accepted wrong 83.5% of the
  time.

## F-602: MMDVMHost Viterbi on `viterbi/lsf-isolated-16`

- **MMDVMHost `c6d0a9f7`:** `CM17Convolution::decodeLinkSetup` returns
  `5368…`, expected `1368…`: bit 1 wrong. Its return value is 16, the
  number of errors inserted.
- **Same as** go-m17 v0.10.3 (F-103) and libm17 `5b3ea2f` (F-202), both
  since fixed. With the encoder's zero start state assumed, this vector has
  one closest path; without it, two paths are equally close (F-002). The
  result fits the decoder not forcing the zero start state. Not checked
  from the source. The other 23 Viterbi vectors agree.
- **Spec:** the start state is not stated (F-002; proposal P-05).

## F-603: MMDVMHost clears the end-of-stream bit when transmitting network streams

- **Vectors failing:** `stream/encode/fn-last-0005` (FN `0x8005`) and
  `fn-last-7fff` (FN `0xFFFF`). MMDVMHost's frames, decoded, are right in
  every field but the FN: `0x0005` and `0x7FFF`.
- **Probe:** a network stream of FNs `0x0100`, `0x0101`, `0x8102` goes out
  as an LSF, frames `0x0100`, `0x0101`, `0x0102`, then the EoT. No frame of
  the transmission has the bit set.
- **Spec:** §2.8.1: "The most significant bit in the FN is used for
  transmission end signaling. When transmitting the last frame, it shall be
  set to 1 (one), and 0 (zero) in all other frames."
- **Reading:** MMDVMHost does not conform here. A receiver that relies on
  the bit to end the stream has to wait for the EoT or a timeout instead;
  one that checks a signed stream's frames (§3.2.4) sees a stream without
  its end.

## F-604: MMDVMHost forwards a made-up last frame

- **Probe** (not a vector: receiving cannot be run from them): an RF stream
  of eight frames, FNs `0x0100` to `0x0107` and the last `0x8107`, then the
  EoT. MMDVMHost sent the gateway:
  - eight datagrams with the right LSD and payloads, the last with FN
    `0x0107`: the end-of-stream bit cleared, as in F-603;
  - at the EoT, a ninth datagram with FN `0x8000` and a payload that is
    Codec 2 3200 silence twice (`M17_3200_SILENCE` in `M17Defines.h`).
- **Spec:** the datagrams are the M17 Internet Interface draft's "Stream
  Mode Packets" (`M17_inet` `133299a7`), whose FN is "exactly as would be
  transmitted as an RF stream frame, including the last frame indicator at
  (FN & 0x8000)". So the eighth datagram should carry `0x8107`, and the
  ninth should not exist: it was never received, its FN breaks the
  sequence, and in a Data or Voice+Data stream silence is wrong data. This
  is the case proposal P-01's last sentence is about: a relay presenting a
  frame as received when it was not. The draft is not part of 2.1.1, and is
  marked as a draft.
- **Also seen:** the stream datagrams carry a zero CRC (F-606). Packets are
  forwarded whole, with the LSF and packet CRCs, as the draft's "Packet
  Mode IP Packet".

## F-605: MMDVMHost transmits network streams under its own callsign

- **Probe:** a network stream with SRC `N1SRC` was transmitted with SRC set
  to the callsign MMDVMHost was configured with (`N0CALL`); everything else
  in the LSF was unchanged. Packets keep their SRC.
- **Spec:** allows it. §3.2.4 says repeaters, gateways and reflectors may
  change the SRC or DST fields of the LSD (signatures carry the signer
  separately).
- **Effect on the tests:** the adapter configures MMDVMHost with the
  vector's source callsign, so a vector whose source is not a standard
  callsign is skipped. None of the stream encode vectors is affected.

## F-606: MMDVMHost sends stream datagrams with a zero CRC

- **Probe:** every stream datagram MMDVMHost sent the gateway, in the
  captures behind F-604 and the Layer 2 runs, ends in `00 00`. For the first
  captured datagram the CRC over its first 52 bytes is `0x9D91`.
- **Spec:** M17 Internet Interface draft (`M17_inet` `133299a7`), "Stream
  Mode Packets": the last field is "CRC16 … CRC for the entire packet", as
  the Air Interface specification's CRC. Not part of spec 2.1.1.
- **Receiving:** MMDVMHost took datagrams with a zero CRC and with the right
  one alike (the Layer 2 results are the same, 182/6, either way). So it
  does not seem to check the field, which is why the zero goes unnoticed
  between MMDVMHost and M17Gateway. A peer that checks it, as the draft's
  wording allows, would drop every stream from MMDVMHost.
- **Effect on the tests:** none. Since 2026-12-07 the adapter sends the
  CRC the draft defines.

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
- MMDVMHost skips (first version):
  - `conv_encode` and `puncture`: `CM17Convolution` encodes only with
    puncturing included.
  - Interleaving and randomizing: private members of `CM17Control`.
  - Symbols, baseband and BERT: the modem's job, or absent.
  - `crc16/empty`: `encodeCRC16` asserts that there is at least one data
    byte. MMDVMHost never calls it on less.
  - Receiving at Layers 2 to 4, `packet_frame_encode`, and symbol-level
    ops (`tx_*`, `preamble`, `eot`): see the MMDVMHost section.
- `viterbi/*-random-*` (9 vectors) are past the correction limit, and
  `callsign/decode/extended-*` (2) are left to the developer by the spec;
  all 11 are recorded, not judged.
