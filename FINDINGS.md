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
| F-101 | go-m17 vs spec | `EncodeCallsign` rejects strings the spec says encode | open |
| F-102 | go-m17 vs spec | `HardDecode24` rejected correctable words before decoding | fixed in v0.10.4 |
| F-103 | go-m17 vs vectors | `DecodePunctured` ignored the zero start state | fixed in v0.10.4 |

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
- **Noted for Layer 4 (Phase 2) before v0.10.4; both addressed by
  `bcda374`, to be confirmed by Layer 4 vectors:**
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

---

## Not findings

- `puncture/*` (12 vectors) are skipped for go-m17: the library punctures only
  inside `ConvolutionalEncode`, so there is nothing to call. Its puncturing is
  covered by the `lsf/` and `stream/` vectors, which pass.
- `viterbi/*-random-*` (9 vectors) are past the correction limit, and
  `callsign/decode/extended-*` (2) are left to the developer by the spec;
  all 11 are recorded, not judged.
