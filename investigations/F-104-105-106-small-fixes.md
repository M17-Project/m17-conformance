# Prompt: fix F-104, F-105 and F-106 (jancona/m17 packet and LICH fixes)

Paste everything below the line into a Claude Code session started in
`~/projects/m17`. Start from `master` (v0.10.5), on a new branch, so the
fixes can be reviewed apart from F-101 and the `modem` work.

---

Fix three small places where this library departs from the M17 spec (2.1.1,
`~/projects/M17SpecWorkspace/M17_spec`). Make one commit for each, on one new
branch from `master`, in this order.

## 1. Data type specifiers outside Unicode (packet data)

`Packet.PayloadBytes` writes the packet's data type specifier with
`utf8.AppendRune`, and `NewPacketFromBytes` reads it with
`utf8.DecodeRune`. Go's UTF-8 functions replace anything that is not a
Unicode scalar value with U+FFFD. So values above 0x10FFFF and in
0xD800..0xDFFF cannot be sent or received.

Spec §3.3.2: the specifier "is a variable-length encoding using the same
format as UTF-8", with values between 0 and 2^21-1. Read that as the UTF-8
bit layout (1 to 4 bytes) applied to any value in that range, surrogates
included.

- Write your own encoder and decoder for that layout. Don't use
  `unicode/utf8` for them.
- The encoder must reject values of 2^21 and up, with an error rather than a
  substitution.
- The decoder: accept every well-formed encoding of a value in range. The
  spec says nothing about overlong encodings (for example `c0 80` for 0) or
  truncated ones. Keep whatever the library does with a malformed specifier
  today unless it is unsafe, and tell me what that is. Don't decide the
  overlong question alone.
- Expected bytes, from the conformance vectors
  (`~/projects/m17-conformance/vectors/packet/specifier/*.json`, field
  `expected.bytes.hex`; read them, don't change them): 0x000000, 0x000005,
  0x00007f, 0x000080, 0x0007ff, 0x000800, 0x00ffff, 0x010000 and 0x1fffff
  (`f7bfbfbf`). Put all nine in a table test, and round-trip a sample of
  values across the whole range, including 0xD800..0xDFFF and
  0x110000..0x1FFFFF.
- `packet/encode/specifier-4byte` and `packet/decode/specifier-4byte` in the
  same directory tree carry a whole packet with a 4-byte specifier. Make a
  test from each.

## 2. `NewPacket` sets a reserved field

`NewPacket` builds its LSF with
`NewLSF(..., LSFTypePacket, LSFDataTypeData, 0)`, so every packet LSF it
makes has Data Type 01 (TYPE `0x0002`).

Spec §3.3.1: in Packet Mode the Data Type field is Reserved. §3.1.2:
reserved bits "shall be set to zero by the transmitter". Make it 00. Check
the rest of the TYPE fields `NewPacket` sets against §3.3.1 while you are
there, and look for other places that build packet LSFs (the apps under
`cmd/` and `server/`) that set reserved fields. Fix the library ones and
list the rest.

## 3. LICH_CNT follows FN

The modems' `generateStreamSymbols` use `LICH_CNT = (FN & 0x7FFF) mod 6`.

Spec §2.8.1: "LICH_CNT starts at 0, increments to 5, then wraps back to 0",
on its own, not derived from FN. That only matters after FN wraps at 0x7FFF
(32767 mod 6 = 1, so the next frame repeats chunk 0 early), or for a stream
that doesn't start at FN 0, but the fix is small. Keep a counter for each
stream that starts at 0 with the stream's first frame. Find every place that
derives LICH_CNT from FN, not only `generateStreamSymbols`. Receivers use the
transmitted LICH_CNT; leave them alone. Test a stream across the FN wrap.

## Rules

- Work only in this repository, on one new branch from `master`. Don't push,
  tag or open a PR without asking me.
- Don't change `~/projects/m17-conformance`. You may run its harness against
  your branch: copy `~/projects/m17-conformance/adapters/go-m17` to a
  scratch directory, add `replace github.com/jancona/m17 => <your worktree>`
  to the copy's `go.mod`, build it, and run
  `~/projects/m17-conformance/bin/m17harness run -vectors ~/projects/m17-conformance/vectors -adapter <built adapter>`.
  Expect the 11 callsign failures (another branch fixes those). Nothing else
  should fail.
- Don't read the conformance project's generator source (`internal/`,
  `cmd/m17gen/`): it is the independent side of the check. Its vector files,
  harness and README are fine.
- Don't read the source of libm17, OpenRTX or any other M17 implementation.
  Don't read or copy the spec's code listings (they are GPLv2). The prose
  and tables are enough.
- Commit messages and code comments may cite the spec and conformance vector
  ids. Don't mention finding numbers (F-1xx) or other implementations'
  results: those notes are not public yet.
- `go test ./...` must pass, and every `cmd/` must build.

## Report

End with: the branch and its three commits, any API change and what callers
outside this repository need to do, what the decoder does with overlong and
truncated specifiers, the reserved-field callers you found outside the
library, and the harness result if you ran it.
