# Prompt: investigate F-102 (jancona/m17 Golay decoder)

**Done 2026-12-03.** Result in FINDINGS-closed.md F-102.

Paste everything below the line into a Claude Code session started in
`~/projects/m17`. Start from `master`, not from `viterbi-ml-fix`, unless I say
otherwise; the two fixes should be reviewable separately.

---

Investigate a likely bug in this library's Golay(24,12) decoding. The M17
conformance vectors (`~/projects/m17-conformance`) found that
`HardDecode24` in `golay.go` reports some correctable words as
uncorrectable. I want the cause, a fix, and to know whether the soft path
that LICH reception uses, `DecodeLICH` → `SoftDecode24`, has the same
problem.

## Background you can rely on

- The extended Golay(24,12) code has minimum distance 8. Every 24-bit word
  within 3 bits of a codeword has exactly one codeword within 3 bits, so a
  correct decoder corrects every pattern of 0 to 3 errors. Words with exactly 4
  errors can be detected but not corrected.
- `Encode24` agrees with the spec (M17 2.1.1, Appendix D): all 16 conformance
  encode vectors pass, including every single data bit. The codeword layout is
  data in bits 23..12, check bits in 11..1, and a parity bit in bit 0 (bit 0
  is the least significant bit).

## What the conformance vectors show

The adapter calls `HardDecode24(codeword)` and treats an error as
"uncorrectable". These vectors fail. Bit positions count from 0 = LSB:

| Vector | Received | Transmitted | Flipped bits | Library result |
| --- | --- | --- | --- | --- |
| `golay/decode/000-1err` | `100000` | `000000` | 20 | uncorrectable |
| `golay/decode/800-1err` | `810c75` | `800c75` | 16 | uncorrectable |
| `golay/decode/000-3err-1` | `140100` | `000000` | 20, 8, 18 | uncorrectable |
| `golay/decode/123-3err-1` | `3228ac` | `1230ac` | 12, 11, 21 | uncorrectable |
| `golay/decode/123-3err-2` | `1630aa` | `1230ac` | 2, 1, 18 | uncorrectable |
| `golay/decode/a5c-3err-1` | `a0cab3` | `a5cab2` | 0, 18, 16 | uncorrectable |
| `golay/decode/a5c-3err-2` | `a5e832` | `a5cab2` | 13, 7, 9 | uncorrectable |
| `golay/decode/fff-3err-1` | `ffefeb` | `ffffff` | 4, 12, 2 | uncorrectable |
| `golay/decode/fff-3err-2` | `7fb7ff` | `ffffff` | 14, 23, 11 | uncorrectable |

Other vectors pass, including some with data-bit errors: `000-2err` (bits
10, 20) and `123-2err` (bits 12, 23). All 12 four-error vectors are
correctly reported uncorrectable.

A probe through the adapter flipped each single bit of the codewords for data
0x000, 0xA5C, 0x123 and 0xFFF. Flips at bits 0-11 were corrected; flips at
bits 12-23 were all reported uncorrectable.

These are observations, not a diagnosis. The last investigation of this
library started from a hint that turned out to be wrong, so test every
hypothesis rather than trusting one.

## What to find out

1. **Reproduce** each row of the table as a unit test of `HardDecode24`.
2. **Measure exhaustively.** For every 12-bit data word (4,096) and every error
   pattern of weight 1, 2 and 3 (2,324 patterns), check that
   `HardDecode24` returns the data. Also check that every weight-4 pattern is
   reported uncorrectable. That is about 9.5 million single-error to
   triple-error cases plus 43 million weight-4 cases; sample the weight-4 ones
   if a full run is too slow. Report failure counts by weight, and by how many
   of the flipped bits are data bits.
3. **Do the same for the soft path.** Feed hard soft-bits (`SoftZero` /
   `SoftOne`) to `SoftDecode24` directly, and to `DecodeLICH` for whole
   96-bit LICHs. Check whether stream-frame LICH decoding has the same
   failures. If it does, late-entry LSF reassembly fails on noisy signals.
   Say so plainly.
4. **Find the cause.** Look at `HardDecode24`, `SoftDecode24`,
   `SoftDetectErrors`, `SoftCalcChecksum` and the syndrome code, and compare
   the decode matrix (including the commented-out `decodeMatrix`) with what
   the encoder uses. Also check the existing tests in `golay_test.go`: do
   they ever flip data bits, or only check and parity bits? That would explain
   how the bug survived.
5. **Fix it**, keeping the regression tests and a fast version of the
   exhaustive check (for example, every error pattern for a few hundred data
   words under `-short`). `go test ./...` must pass. Check that the soft
   decoder still prefers the right codeword when given erasures
   (`SoftErasure`), since that is what it is for.
6. **Note side effects:** anything that logs or counts Golay corrections, and
   `GetErrorCorrectionCapability`.

## Rules

- Work only in this repository, on a new branch from `master`. Don't push,
  tag or open a PR without asking me.
- Don't change `~/projects/m17-conformance`; I'll re-run its harness against
  your branch myself.
- Don't read the source of libm17, OpenRTX or any other M17 implementation.
  This library is Apache-2.0 and libm17 is GPL. Also, the libm17
  cross-check planned for later is only an independent check if this fix
  doesn't come from libm17. Work from this repository, the M17 spec
  (`~/projects/M17SpecWorkspace/M17_spec`, Appendix D) and textbook Golay
  decoding.

## Report

End with:

- The root cause in two or three sentences.
- Failure counts from steps 2 and 3, before and after the fix.
- Whether LICH decoding was affected in practice.
- The branch name, the commit, and the tests added.
