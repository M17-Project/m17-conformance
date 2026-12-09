# Re-pin to M17 spec 2.2.0: plan

**Status:** approved by N1ADJ as written, with the recommended decisions (2026-12-09). The `spec-2.1.1` tag is local only.

M17_spec PR 185 was merged on 2026-12-09 as `02ea095dfb87112cf12aa0a24d6f20b8b8430719`
("Merge pull request #185"), version 2.2.0. Its tree is identical to the PR
head `6c986a1`. `spec/PIN` still names 2.1.1 at `9ae2874`.

## Versioning decision

- **One current vector set.** `vectors/` follows the pinned spec only. No
  `vectors/2.1.1/` alongside.
- **Tag `spec-2.1.1`** on the last commit generated from 2.1.1 (`main` at
  `4c805c0` today), so the 2.1.1 vectors stay available.
- Every vector already carries `spec_version`; the manifest carries
  `spec_version` and `spec_commit`. Those become 2.2.0 and `02ea095`.
- README gets a short "Spec versions" note: which tag holds which spec's
  vectors, and that implementations are judged against the current pin.

This is the first re-pin, so CLAUDE.md's "plan will be decided the first
time it happens" gets this text once N1ADJ agrees.

## Work, in order

All on a local branch `repin-2.2.0`, one commit per item, merged to `main`
after `make check` passes. Each commit that changes an algorithm or
expectation quotes the 2.2.0 text with its section.

### 1. Pin

- `spec/PIN`: version 2.2.0, commit `02ea095…`.
- `internal/m17/bits.go` `SpecVersion` to 2.2.0 (the generator refuses a
  mismatch with `spec/PIN`).
- README (two places) and PROVENANCE (new source row; the 2.1.1 row stays).
- Section numbers: only Digital Signatures moved (3.2.4 to 3.2.5; Lost
  Frames is the new 3.2.4, Tolerances and Polarity the new 1.5, before the
  Flow Summary). `secSig` in `cmd/m17gen/main.go` changes; no other cited
  section number does.
- The 67 `spec 2.1.1 §…` provenance comments become `spec 2.2.0 §…`. Each
  cited section is checked against the 2.2.0 diff first; the ones whose text
  changed are handled in step 2, not by search and replace.

### 2. Generator and vectors, by area

| Area (2.2.0 section) | Now | Change | Findings |
| --- | --- | --- | --- |
| Callsign encode (A.1, A.2) | `only-space` expects address 0; invalid characters and over-long input have no vectors (dropped under F-001, F-003) | `only-space` and empty input expect rejection. Add rejection vectors: characters outside the alphabet, ten characters. Add lowercase (uppercased), `@ALL` and `@all` | close F-001, F-003 |
| Hash addresses (A.2, A.3) | none | Encode: `#A`, `#a`, `#ABC`, `#........`. Reject: `#`, `# `, `#ABCDEFGHI`, `##A`, `#AB!`. Decode: `0xEE6B28000001` to `#A`, `0xF46108FFFFFF` to `#........` | F-022 |
| Callsign decode (A.2, A.3) | `extended-min` (`0xEE6B28000000`) and `extended-max` unspecified | `0xEE6B28000000` is now Reserved: stays unspecified, description updated. `0xFFFFFFFFFFFE` stays unspecified (application use). Broadcast decodes to `@ALL` | F-007 stays |
| Golay decode (D) | 4-error words expect `flag_error` | Same expectation, now required by "should report a word that is equally close to more than one codeword". Descriptions cite 2.2.0 | close F-004, F-005 |
| Convolutional encoder (C) | zero start state and tail assumed | Descriptions cite 2.2.0 | close F-002 |
| LICH order (2.8.1), trailing spaces (A.2) | assumed | Descriptions cite 2.2.0 | close F-008, F-009 |
| PRBS9 (G.1) | `prbsInitNote` says the cell is a reading | Drop the note. Add a test against the spec's published first output, `0x08C272AC` | close F-013 |
| BERT receiver (G.2.3) | block windows, "more than 18" | Sliding 128-bit window, resync when the count reaches 25. Add vectors with 24 and 25 errors in one window, and one that only a sliding window catches. Decide on `dropped-frame` (below) | close F-014 |
| Data type specifier (3.3.2) | `data_type_specifier` is encode only | Add rejection vectors: overlong, missing continuation byte, unexpected continuation byte. There is no decode operation, so these go through `packet_decode` (packet frames whose specifier is malformed but whose CRC is good). Only go-m17, OpenRTX and pyM17 run `packet_decode` today | close F-015 |
| Reserved TYPE values (3.1.2) | five `robust/type` vectors unspecified | Judged: Data Type 00 and Encryption Type 11 not played as voice or delivered as plain; reserved META type ignored, reception continues; encrypted packet discarded. Scrambler subtype 11: reserved key length, so unsupported | close F-012 |
| Missing EoT (1.4, 2.8, 2.9) | `robust/packet/no-eot` unspecified | Judged: the packet is delivered (complete when the EOF frame's CRC is good). `robust/truncated/no-eot`: the stream ends after 240 ms | close F-016 |
| Lost frames (3.2.4) | stream interop uses `no_wrong_data` | No change expected: a substitute frame must not be reported as received, which `no_wrong_data` already checks. Confirm while there | F-021 stays |
| Physical layer (1.3, 1.5) | RRC taps recorded; tolerances untested | Test that the generator's taps meet the RRC mask. Add Layer 5 vectors: the +3,+3,−3,−3 and +1,+1,−1,−1 calibration tones, and transmissions at +1 kHz, −1 kHz and ±100 ppm (transmitter limits, so a receiver must decode them) | close F-017, F-018; F-019 narrows to receiver tolerances |
| Editorial (P-02, P-03, P-04) | | Nothing to generate | close F-006, F-010, F-020 |

F-011 (licensing of the code listings) stays open; it is P-18, not in 2.2.0.

### 3. Findings and proposals

- Spec findings closed above move to `FINDINGS-closed.md` with "fixed in
  spec 2.2.0 (M17_spec PR 185)".
- Implementation findings that were "vs proposed spec" become "vs spec":
  F-306 (OpenRTX), F-502 (m17rt).
- `proposals/spec-2.1.x.md` (spec-proposals branch): P-01 to P-17 marked
  merged in 2.2.0 with the merge commit; P-18 stays open.

### 4. Run everything

- `make vectors`, `make check`.
- Run all six adapters (go-m17, libm17, pyM17, m17rt, OpenRTX, and
  MMDVMHost in the bookworm VM) and record to `crosscheck/`, then
  `make vectors` again. Old cross-check records for changed vectors must
  not carry over; the records are regenerated, not edited.
- Expected new failures, from the 2026-12-09 probes: go-m17, libm17 and
  pyM17 encode blank input to 0 and `# ` to the Reserved
  `0xEE6B28000000`; OpenRTX and m17rt do not handle hash addresses. Each
  becomes a finding (new numbers in each implementation's range), not a
  vector change.

### 5. Stop for review

Stop after step 4 with the findings list, as at the end of a phase.

## Decisions for N1ADJ

1. **Versioning:** one current set, tag `spec-2.1.1`. Push the tag to the
   private remote, or keep it local?
2. **Hash address as source:** 2.2.0 says it "shall not be used as a source
   address", which binds whoever builds the LSF. Recommended: no vector.
   `lsf_encode` takes addresses, not text, so an adapter has no point at
   which to refuse, and 2.2.0 does not require receivers to reject one.
3. **`robust/bert-receive/dropped-frame`:** 2.2.0 now says what happens
   (errors reach 25 in the window, so resync). Recommended: judge it.
4. **Order with the phases:** do this before any further phase work, as
   its own review stop.

## Outcome (2026-12-09)

Done on `repin-2.2.0` and merged to `main`. Departures from the plan above:

- **`callsign/decode/reserved-40-9`** (`0xEE6B28000000`) requires category
  `reserved` instead of staying unspecified. The 2.2.0 address table names
  it Reserved, and `reserved-zero` already requires its category (F-007).
  `extended-min` moved to `0xF46109000000` and stays unspecified.
- **Rejection** needed a harness rule: a vector can expect
  `"rejected": true`, and any non-empty reason from the adapter matches.
- **Hash decodes:** the go-m17, libm17, pyM17 and MMDVMHost adapters now
  report a library's `#` text as `callsign`. They already derived the
  category from the library's text; nothing is computed in the adapter.
- **Data type specifier:** `packet_decode` does not report whether the
  specifier was valid, so rejection vectors use a new op,
  `data_type_specifier_decode`. No adapter supports it yet.
- **Reserved TYPE values:** `meta-type-11` and `packet-encrypted` are
  judged. `data-type-00`, `encryption-type-11` and `scrambler-subtype-11`
  stay unspecified: their 2.2.0 rules are about voice playback, which
  `tx_decode` does not report.
- **Physical layer:** the ±1 kHz and ±100 ppm cases were already among the
  receiver impairments and stay informational, because 2.2.0 sets
  transmitter tolerances, not receiver ones. The calibration tones were not
  added: they need a symbols-to-baseband op in every adapter. Transmitter
  tolerances use the spec's values (deviation ±5%, symbol rate ±100 ppm)
  but are still reported, not judged (F-017).
- **BERT:** besides the planned 24- and 25-error vectors, `window-sliding`
  shows the sliding window in the reported count.

Results, each implementation at its newest upstream version (libm17
1.4.5, OpenRTX 0.5.0 and pyM17 0.3.3 were released during the re-pin):
no vector that passed before fails now. New findings F-111, F-112, F-307
and F-607; F-306 and F-502 are now against the spec. libm17 1.4.5
and pyM17 0.3.3 pass every vector they run; pyM17 0.3.3 is the first to
run `data_type_specifier_decode`, and F-402 is fixed. Eighteen spec findings are
closed as fixed in 2.2.0.
