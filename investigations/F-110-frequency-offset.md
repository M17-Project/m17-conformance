# Prompt: investigate F-110 (jancona/m17 receiver and frequency offset)

Paste everything below the line into a Claude Code session started in
`~/projects/m17`. Start from `master` (v0.10.5), on a new branch.

---

Find out why this library's baseband receiver decodes nothing once the
carrier is 1000 Hz or more off frequency, and propose a fix. **This is an
investigation first: report back before changing receiver code.** Probes,
tests and scratch programs are fine.

## What the conformance vectors show

The vectors are in `~/projects/m17-conformance/vectors/baseband/interop/`.
Each `.json` describes one transmission and its expected contents, and the
`.f32` beside it holds the samples (little-endian float32, units of Hz of
deviation: a symbol of +3 is +2400 Hz, +1 is +800 Hz). The files are
`{voice,packet}-{24k,48k}-offset-{plus,minus}{250,500,1000,2000}hz`.

- ±250 Hz and ±500 Hz: everything decodes correctly.
- ±1000 Hz and ±2000 Hz, voice and packet, 24 and 48 kHz: nothing at all is
  decoded: no LSF, no frames.
- At least one other receiver, tested as a black box, decodes all of them,
  ±2000 Hz included, so the signal is decodable.

The offset is modelled as a constant added after the discriminator, which
is what a carrier frequency error becomes in an FM receiver. ±1000 Hz is
about 2.3 ppm at 435 MHz, within the error of ordinary amateur radios, so
two radios can easily be 1 kHz apart. The spec (2.1.1) sets no frequency
tolerance, so this is about interoperability, not conformance.

For comparison, the same receiver also loses frames 0–4 of a voice stream
at −2000 ppm symbol clock error (it recovers by late entry). That may or may
not share a cause.

## What I want to know

1. Where it fails. Follow one ±1000 Hz vector through the receive chain
   (filtering, sync detection, symbol timing, slicing, frame decode) and
   find the first stage that goes wrong. Compare against the ±500 Hz vector.
   Measure, don't guess: correlation peaks, thresholds, symbol values.
2. Why. For example a sync detector or slicer that assumes zero mean, a
   fixed threshold, a DC block that is too slow for a burst, or an offset
   estimate that is computed but not applied in time.
3. A fix, with its cost: what changes, what it does to CPU on the targets
   this library runs on, and what it might break (for example the preamble
   or late entry). If there are several reasonable fixes, list them with
   your recommendation.
4. How far it should reach. Try offsets from 0 to ±3000 Hz in steps of
   250 Hz, using the vectors and your own test signals made by adding a
   constant to the `.f32` samples, and say where decoding stops before and,
   in a prototype if you make one, after.

You may prototype the fix on your branch to answer 3 and 4. Keep it on that
branch and don't polish it until I've read the report.

## Rules

- Work only in this repository, on a new branch from `master`. Don't push,
  tag or open a PR without asking me.
- Don't change `~/projects/m17-conformance`. You may run its harness against
  your branch: copy `~/projects/m17-conformance/adapters/go-m17` to a
  scratch directory, add `replace github.com/jancona/m17 => <your worktree>`
  to the copy's `go.mod`, build it, and run
  `~/projects/m17-conformance/bin/m17harness run -vectors ~/projects/m17-conformance/vectors -adapter <built adapter> -layer 5 -v`.
- Don't read the conformance project's generator source (`internal/`,
  `cmd/m17gen/`), including its reference receiver: it is the independent
  side of the check. Its vector files, harness and README are fine.
- Don't read the source of libm17, OpenRTX, m17rt or any other M17
  implementation, and don't look for their receiver designs online. Standard
  DSP texts and the M17 spec (`~/projects/M17SpecWorkspace/M17_spec`, prose
  only, not its GPLv2 code listings) are fine.
- Commit messages and code comments may cite the spec and conformance vector
  ids. Don't mention finding numbers (F-1xx) or other implementations'
  results: those notes are not public yet.

## Report

End with: the stage that fails and the evidence, the cause, the fix options
with your recommendation and their costs, the offset range decoded before
and after (if you prototyped), whether the clock-error loss shares the cause,
and the branch and any commits.
