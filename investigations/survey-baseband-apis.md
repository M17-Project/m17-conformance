# Prompt: survey of testable M17 interfaces (OpenRTX, M17-Project MMDVM forks)

Run this in a **separate session started outside `~/projects/m17-conformance`**
(for example in `~/projects` or a new scratch folder). The conformance
repository's `CLAUDE.md` forbids reading these implementations there, and
that session must not see this survey's sources. N1ADJ reviews the report
before it is passed on.

---

I maintain M17 conformance test vectors (a clean-room project). I want to
know whether two M17 implementations can be driven by a test harness, and
how. The harness runs each implementation through a small **adapter**: a
separate executable that reads one test input as JSON on stdin and writes
the implementation's output as JSON on stdout. The adapter may only call the
implementation's own code; it must not reimplement any step.

Your report will be read by the clean-room session, so it must describe the
**interface only**. Do not include code, constants, filter taps, thresholds,
or any description of how an algorithm works or why it behaves as it does.
If you notice something that looks like a bug, don't describe it; just say
"one possible issue noticed; ask me" and I'll follow it up separately.

## Targets

1. **OpenRTX** (`github.com/OpenRTX/OpenRTX`). Use `~/projects/openrtx` if
   it exists; otherwise clone into a scratch directory.
2. **The M17-Project forks of MMDVM**: find them under
   `github.com/M17-Project` (for example MMDVM, MMDVM_HS, MMDVMHost, or
   whatever the forks are called). Clone into a scratch directory.

Don't modify any of these repositories, and don't open issues, PRs or
comments anywhere.

## Questions, for each target

1. **Baseband receiver.** Is there code that takes demodulated baseband
   samples (the FM discriminator output) and produces M17 frames, LSF data,
   payloads or soft bits? Can it be compiled and run on a host (Linux or
   macOS) without radio hardware, for example via a host/emulator build
   target, unit-test build, or by compiling selected source files?
2. **Baseband transmitter.** The same for the reverse direction: frames or
   symbols in, baseband samples out.
3. **Entry points.** For each of the above: the function or class names and
   signatures, the header file a caller would include, the sample format
   (rate, type, scale or units, mono/IQ), whether it streams or works on
   buffers, how results come out (return value, callback, queue), and what
   state or setup it needs.
4. **Smaller units**, in case the baseband path is not reachable: entry
   points for symbol-level decode (symbols to frames), frame encoders and
   decoders (LSF, stream, packet), callsign encode/decode, CRC, Golay,
   convolutional encoder, Viterbi, interleaver, randomizer. Names, signatures,
   headers only.
5. **Public or internal.** Is each entry point part of an intended API (a
   header meant for users, a library target) or internal to the firmware?
   How tightly is it tied to the platform (RTOS, hardware abstraction,
   global state)?
6. **Build.** What a host build needs: toolchain, build system and target,
   dependencies, and roughly how hard it would be to link a small adapter
   program against the relevant pieces.
7. **Licence** of the relevant code, and the repository commit you read.

## Report

Write the report to `~/projects/m17-api-survey.md` (not inside
`m17-conformance`). Per target: a short feasibility verdict (baseband
testable / symbol level only / unit level only / not practical), then the
answers above as a list of entry points with signatures, headers and build
notes, then the commits and licences. Keep it to the interface.
