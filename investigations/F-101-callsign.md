# Prompt: fix F-101 (jancona/m17 callsign encoding)

Paste everything below the line into a Claude Code session started in
`~/projects/m17`. Start from `master`, not from `golay-decode-fix` or
`viterbi-ml-fix`, so each fix can be reviewed on its own.

---

Fix this library's callsign encoding so it can encode every address the M17
spec defines, and move callsign-shape checks out of the encoder. Some of those
checks probably belong in the gateway and the apps rather than the library.
Decide where each one goes and explain why.

## The problem

`EncodeCallsign` in `encoding.go` encodes the string only after it matches
`exactCallsignRegex` or `reflectorRegex` (or `roomRegex` for `#` names). The
M17 conformance vectors (`~/projects/m17-conformance`) show that it rejects
strings the spec says encode. All of these return "callsign '…' is not
valid":

| Vector `callsign/encode/…` | Input | Expected address (hex) |
| --- | --- | --- |
| `shortest-a` | `A` | `000000000001` |
| `longest-dots` | `.........` (9 dots) | `ee6b27ffffff` |
| `alphabet-a-i` | `ABCDEFGHI` | from the vector file |
| `alphabet-j-r` | `JKLMNOPQR` | from the vector file |
| `alphabet-s-z-0` | `STUVWXYZ0` | from the vector file |
| `alphabet-1-9` | `123456789` | from the vector file |
| `alphabet-punct` | `A-/.` | from the vector file |
| `echo` | `ECHO` | `0000000ed87d` |
| `embedded-space` | `A B` | `000000000c81` |
| `trailing-spaces` | `ABC      ` (ABC + 6 spaces) | `000000001311` |
| `only-space` | ` ` (one space) | `000000000000` |

The vector files are in `~/projects/m17-conformance/vectors/callsign/encode/`.
Read the expected values from them; don't change them. `UNLINK`, `M17-M17 C`,
ordinary callsigns and the spec's published examples (`AB1CD`, `N0CALL`,
`W1AW`) already pass. So do all the `callsign/decode/` vectors.

## What the spec says (M17 2.1.1, Appendix A)

- A.1: the alphabet is space, `A`–`Z`, `0`–`9`, `-`, `/`, `.` (values 0–39).
  The appendix introduction says a destination is "typically" a unit command
  like `ECHO` or `UNLINK`, or a reflector module like `M17-M17 C`.
- A.2: an address is the base-40 value of a string of up to 9 characters,
  first character least significant. Trailing spaces don't change it. A
  string of only spaces encodes to 0, which is reserved. Amateur callsigns
  should be left-justified. Strings that don't look like callsigns "can be
  used by applications for triggering events and features", so the encoder
  must not require a callsign shape.
- A.3: `0` is reserved. `1` (`A`) to `0xEE6B27FFFFFF` (`.........`) is the
  standard range. Of the addresses above that, only `0xFFFFFFFFFFFF`
  (broadcast) has a specified use. The `#` room range this library uses
  above `40^9` is not in spec 2.1.1. Keep it, but treat it as a library
  convention, separate from the spec encoding.

Things the spec leaves open. Don't settle these; keep the library's current
behaviour and mention them in your report:

- Characters outside the alphabet. A.1 says they map to space; the
  conformance project dropped its vectors for this until the spec is
  clarified. Keep uppercasing lowercase letters and keep rejecting other
  characters.
- The empty string, and strings of only spaces. A.2 says both encode to the
  reserved address 0, and the `only-space` vector expects `000000000000`.
  Today the empty string is an error, and `" "` is rejected by the regexes.
  Whether the encoder should return 0 or an error is not settled by the
  spec. Tell me what you think; don't decide alone.

## What I want

1. **A plain encoder.** `EncodeCallsign` should do what A.2 and A.3 say and
   nothing more: any string of up to 9 characters from the alphabet, after
   uppercasing, plus the existing `@ALL` broadcast and `#` room handling.
   My preference is to change `EncodeCallsign` itself, since the
   library is pre-1.0, rather than add a second encoder next to it. If you
   think a new name is better, say why before you do it.
2. **Validation kept, but separate.** Put the callsign, reflector and room
   checks in their own exported function or functions, with names that say
   what they check (for example, whether a string looks like an amateur
   callsign, a reflector name or a room). They should accept and reject
   exactly what the encoder accepts and rejects today, unless you find a real
   bug in them. If you do, list it, don't fix it silently.
3. **Audit the callers.** Each of these uses `EncodeCallsign`,
   `DecodeCallsign`, the regexes, `NormalizeCallsignModule` or `IsBroadcast`:
   - `cmd/m17-gateway/gateway.go`
   - `cmd/m17-inet/m17-inet.go`
   - `cmd/m17-message/m17server.go` and `ui.go`
   - `cmd/m17-text-cli/textclient.go`
   - `decoder.go`, `lsf.go`
   - `inet/client.go`, `inet/server.go`
   - `server/discord_module.go`, `server/irc_module.go`

   For each call, decide whether it is checking input from a person or a
   config file (validate there, in the app or gateway), handling addresses
   from the air or the network (encode or decode as-is, without rejecting
   spec-valid addresses), or building an address the code itself chose. Add
   validation calls where the app relied on the encoder's checks, so that
   every app accepts and rejects the same user input as before.
   Received-address paths should not start rejecting things they accept now.
   If one already rejects spec-valid addresses, report it.
4. **Tests.**
   - A table test with the 11 cases above, expected values copied from the
     vector files.
   - A round-trip test (encode, then decode) over random strings from the
     alphabet, lengths 1 to 9, without trailing spaces. `DecodeCallsign`
     drops trailing spaces, so leave them out of the round trip or compare
     after trimming.
   - Tests that the validators accept and reject the same inputs as the old
     encoder. Collect the inputs from the existing tests and the apps' typical
     inputs.
   - `go test ./...` must pass, and every `cmd/` must build.
5. **Leave alone**, but mention anything you notice: `DecodeCallsign`'s
   output format (`@ALL`, the `#` prefix), `IsBroadcast` treating `ALL` and
   `#ALL` as broadcast, and the debug logging in `NormalizeCallsignModule`.

## Rules

- Work only in this repository, on a new branch from `master`. Don't push,
  tag or open a PR without asking me.
- Don't change `~/projects/m17-conformance`; I'll re-run its harness against
  your branch myself.
- Don't read the source of libm17, OpenRTX or any other M17 implementation.
  This library is Apache-2.0 and libm17 is GPL. Also, the libm17 cross-check
  planned for later is only an independent check if this fix doesn't come
  from libm17. Work from this repository and the M17 spec
  (`~/projects/M17SpecWorkspace/M17_spec`, Appendix A). Don't read or copy
  the spec's encoder and decoder code listings in A.4 and A.5. They are
  GPLv2, and the prose and tables in A.1–A.3 are enough.

## Report

End with:

- What changed in the library API, and what callers of `EncodeCallsign`
  outside this repository need to do.
- The caller audit: one line per call site, saying where validation now
  happens and why.
- Any app whose accepted input changed, even slightly.
- Your view on the empty-string and spaces-only cases.
- The branch name, the commit, and the tests added.
