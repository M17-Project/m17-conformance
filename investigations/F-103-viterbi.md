# Prompt: investigate F-103 (jancona/m17 Viterbi decoder)

**Done 2026-12-03.** Result in FINDINGS-closed.md F-103. Note: the claim below that
an unknown start state is "probably not the explanation" was wrong; it was
the cause.

Paste everything below the line into a Claude Code session started in
`~/projects/m17`.

---

Investigate a possible bug in this library's Viterbi decoder,
`ViterbiDecoder.DecodePunctured` in `codec.go`. The M17 conformance vectors
(`~/projects/m17-conformance`) found one input it decodes differently from a
reference maximum-likelihood decoder. I want to know whether the library is
wrong, and if so why and how to fix it.

## The failing case

Conformance vector `viterbi/lsf-isolated-16`
(`~/projects/m17-conformance/vectors/viterbi/lsf-isolated-16.json`):

- **Input:** 368 Type 3 bits (an LSF after P1 puncturing), as hard bits, MSB
  first:
  `07b1c4def742d6632faae4ee375d22445e8cbb632721bc4ceec51d201598883662b18581e3734ee680146d766f5b`
- The 240 original bits were convolutionally encoded (rate 1/2, K=5,
  G1 = 1 + D³ + D⁴, G2 = 1 + D + D² + D⁴, 4 zero flush bits, encoder starting
  at state 0), P1-punctured, then had 16 single bits flipped at Type 3 indexes
  6, 34, 61, 74, 101, 126, 149, 178, 190, 218, 235, 269, 284, 314, 334, 356.
  That is one error in each 23-bit slot.
- **Expected** 240 decoded bits:
  `136829d3fa944277562dd66f604e6710f408d29be08ab5ac77c19af55833`
- **Library output:**
  `536829d3fa944277562dd66f604e6710f408d29be08ab5ac77c19af55833`.
  Only bit 1 differs, near the first error at Type 3 index 6.

The conformance adapter calls the library like this
(`~/projects/m17-conformance/adapters/go-m17/main.go`, op `viterbi_decode`):
hard bits become `SoftTrue` / 0, then
`vd.DecodePunctured(soft, m17.LSFPuncturePattern)`. The decoded bits are taken
from `out[1:]`, following `decodeLSF` in `decoder.go`.

## What the reference decoder shows

The conformance generator's hard-decision Viterbi decoder recovers the
expected bits with two different tie-breaking rules. Its best path has
Hamming distance exactly 16 from the input, so the transmitted sequence is a
maximum-likelihood path. It also recovers the bits when its start state is
treated as unknown (all start metrics zero), so the library not assuming a
zero start state is probably **not** the explanation.

## What to find out

1. **Reproduce** with a unit test in this repo that feeds the input above to
   `DecodePunctured` and compares with the expected bits.
2. **Find the cause.** Some things to check, not conclusions:
   - Does the path the library chooses really have a worse metric than the
     expected path, or are they tied? Compute both path metrics under the
     library's own metric.
   - The handling of punctured positions (`SoftMaybe`), and the odd-length
     padding in `DecodePunctured`.
   - The add-compare-select in `decodeBit`: the `0x1FFFE - metric` terms,
     the `>=` tie handling, and the state indexing.
   - `chainback`: the starting state, the `bitPos = l + 4` offset, the
     `bitPos/8 < len(out)` guard, and the one-byte offset that callers remove
     with `out[1:]`.
   - Whether the 4 flush bits are used to end the path in state 0.
3. **Measure how often it happens.** Run many random trials, say 10,000 random
   240-bit LSFs, each P1-punctured with isolated errors at the same density.
   Compare the library with a simple hard-decision reference decoder you write
   in the test. Report the mismatch rate and where in the frame the wrong bits
   fall. Also try the stream (P2, 144 bits) and packet (P3, 206 bits) cases.
4. **If it is a bug:** fix it, keep the regression test and the
   random-trial comparison as tests, and make sure the existing tests pass
   (`go test ./...`). Note any effect on the decoder's reported cost and bit
   error figures (`channelBitErrors`, BER logging).
5. **If it is not a bug** (for example, a genuine tie that the vector should
   not depend on), explain why with the metrics, so the conformance vector can
   be relabelled.

## Rules

- Work only in this repository. Don't change `~/projects/m17-conformance`;
  I'll re-run its harness against the fixed library myself.
- Don't read the source of libm17, OpenRTX or any other M17 implementation
  to work this out. The conformance project needs this finding resolved
  without them. Reason from the decoder in this repo, the M17 spec
  (`~/projects/M17SpecWorkspace/M17_spec`), and textbook Viterbi decoding.
- Work on a branch. Don't push, tag or open a PR without asking me.

## Report

End with:

- The root cause in two or three sentences, or why there is no bug.
- The mismatch rates from step 3, before and after any fix.
- The branch name and the tests added.
