# Findings

Spec: M17 2.2.0, `M17_spec` commit `02ea095d`, from 2026-12-09; before
that 2.1.1, `9ae2874d`. Section numbers are those of the built PDF of the
version an entry names. The spec findings 2.2.0 resolved are in
FINDINGS-closed.md.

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
| F-007 | Spec / vector design | Decoding of extended-range addresses is left to developers; vectors required a category | decided: not judged |
| F-011 | Spec licensing | Code listings in the spec are GPLv2 | open |
| F-019 | Spec gap | No receiver requirements: noise, frequency or timing tolerance (2.2.0 sets transmitter tolerances and fixes polarity) | open |
| F-021 | Vector design | Interop vectors counted "received nothing" (packet) and "lost some frames, none wrong" (stream) as failures | decided: `no_wrong_data` |
| F-111 | go-m17 vs spec | Blank callsigns encode to 0, and `# ` to the Reserved `0xEE6B28000000`, which decodes as `#` | open |
| F-112 | go-m17 vs spec | A Packet Mode transmission whose Encryption Type is AES is delivered, not discarded | open |
| F-301 | OpenRTX API | `Callsign` text for broadcast and zero addresses is "ALL" and "INVALID", the same as the standard callsigns ALL and INVALID | noted |
| F-303 | OpenRTX transmitter | The last 4 symbols of the EoT marker are not in the `Modulator` output | open |
| F-304 | OpenRTX | `Modulator` output and `Demodulator` input use opposite signs for the same symbol | open |
| F-305 | OpenRTX API | A stream can start from a frame that was not decoded (FN 0, zero payload), against 2.2.0's "Lost Frames"; later repeats of the previous frame are allowed concealment | decided: repeats judged as concealment; reported |
| F-306 | OpenRTX vs spec | `@`, `#` and lowercase encode as spaces; nothing is rejected and long input is truncated; hash addresses decode as Standard callsign text | open |
| F-307 | OpenRTX vs spec | A Packet Mode transmission whose Encryption Type is AES is delivered, not discarded | open |
| F-501 | m17rt receiver | Decodes nothing at ±1000 Hz frequency offset or more; loses voice frames at −500 Hz | open |
| F-502 | m17rt vs spec | `Callsign` drops characters outside the alphabet, so `#ABC` encodes as ABC and `@ALL` as ALL; nothing is rejected; hash addresses decode with no text | open |
| F-601 | MMDVMHost API | `decode24128` returns false for some words it corrected, so false does not mean uncorrectable | open |
| F-602 | MMDVMHost vs vectors | `CM17Convolution::decodeLinkSetup` disagrees on `viterbi/lsf-isolated-16`, as go-m17 and libm17 did before their fixes | open |
| F-603 | MMDVMHost vs spec | Streams from the network are transmitted with the end-of-stream bit cleared in the last frame | open |
| F-604 | MMDVMHost relay | Received streams are forwarded with the end-of-stream bit cleared, plus a made-up last frame (FN `0x8000`, Codec 2 silence) | open |
| F-605 | MMDVMHost relay | Network streams are transmitted with SRC replaced by the station's own callsign | noted |
| F-606 | MMDVMHost vs M17_inet draft | Stream datagrams are sent with a zero CRC; the M17 Internet Interface draft calls for the CRC of the packet | open |
| F-607 | MMDVMHost vs spec | `@ALL` encodes as " ALL"; lowercase and other characters outside the alphabet as spaces; blank input and malformed `#` forms are not rejected; long input is truncated | open |

---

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
- **Spec 2.2.0 (2026-12-09):** hash addresses (`0xEE6B28000001` to
  `0xF46108FFFFFF`) now have a specified text and are judged
  (`callsign/decode/hash-*`). `0xEE6B28000000` is Reserved, so
  `callsign/decode/reserved-40-9` requires category `reserved`, as
  `reserved-zero` does. `extended-min` moved to `0xF46109000000`, the
  lowest address for application use; it and `extended-max` stay
  unspecified.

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
- **Spec 2.2.0 (2026-12-09):** §1.5 sets transmitter tolerances (carrier
  ±1 kHz, symbol rate ±100 ppm, deviation ±5%) and fixes the polarity: an
  implementation whose hardware inverts the signal shall compensate.
  Receiver tolerances were left out, so the impairment vectors stay
  informational. The transmitter checks now use the spec's symbol rate and
  deviation limits but are still reported, not judged (F-017).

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

  Amended (N1ADJ, 2026-12-09, F-305): in a voice-only stream, an item
  identical to the one delivered just before it is concealment, not wrong
  data. The message counts them, for example "concealment: fns+payloads 10
  repeated".

---

## go-m17 (F-111, F-112; F-101 to F-110 fixed)

go-m17, `github.com/jancona/m17` v0.10.6, Apache-2.0. Earlier findings,
all fixed, are in FINDINGS-closed.md.

## F-111: go-m17 blank callsigns and the Reserved address `0xEE6B28000000`

- **Vectors:** `callsign/encode/reject-empty`, `reject-only-space`,
  `reject-nine-spaces`, `reject-hash-space`; `callsign/decode/reserved-40-9`.
- **Seen (2026-12-09):** "", " " and nine spaces encode to
  `0x000000000000`; `# ` to `0xEE6B28000000`. `#` alone is rejected.
  `0xEE6B28000000` decodes as `#`, which the adapter reports as category
  extended.
- **Spec 2.2.0:** A.2: an encoder "shall reject a Standard callsign that
  ... has no character other than space"; a hash address is "a `#`
  followed by up to eight characters ... encoded as a Standard callsign,
  under the rules above". A.3: `0xEE6B28000000` is Reserved.
- **Reading:** the spec. Every other callsign vector passes, including the
  hash addresses, `@ALL`, `@all` and the other rejections.

## F-112: go-m17 delivers an encrypted packet

- **Vector:** `robust/type/packet-encrypted`: a complete SMS packet whose
  TYPE says AES encryption.
- **Seen (2026-12-09):** delivered: `packet_complete` true, CRC good, the
  data returned. OpenRTX 0.5.0 (F-307) does the same; pyM17 0.3.3 discards it.
- **Spec 2.2.0 §3.1.2:** "A receiver shall discard a Packet Mode
  transmission whose Encryption Type is not None."
- **Reading:** the rule is new in 2.2.0. Whether the library or the
  application built on it should apply it is open: the adapter calls the
  library's packet decoder, which may leave TYPE to its caller.

## OpenRTX (F-301 to F-307)

OpenRTX upstream `95f7c420` (2026-12-05); against spec 2.2.0, 0.5.0,
`571f2d84` (2026-12-08), whose results are the same vector for vector. The
M17 sources were built from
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

## F-305: OpenRTX `FrameDecoder` can start a stream from a frame it did not decode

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
- **Spec:** 2.1.1 was silent on receiver behavior (F-019). 2.2.0 adds the
  following:
  - **Stream Mode, end of a stream:** a frame "counts as received when its
    Stream Sync Burst is detected, even if its contents cannot be decoded".
    So returning `STREAM` is consistent with the spec.
  - **Stream Mode, "Lost Frames":** a receiver "may replace a lost or
    uncorrectable voice frame with substitute audio, for example by
    repeating … the previous frame". Substitution "applies only to voice
    payloads". A receiver "shall not present a substitute frame as a
    received frame (e.g. to a relay, recorder or data consumer), and shall
    not start a stream from a frame it could not decode".

  OpenRTX is radio firmware. The decoded frames are only played to the
  radio's user, and there is no relay, recorder or data consumer (N1ADJ,
  2026-12-09). For OpenRTX, then, repeating the previous frame is allowed
  concealment. The cleared frame is not: when no stream frame has been
  decoded yet, the radio starts a stream from a frame it could not decode.
- **Effect on interoperability:** a radio receiving a marginal signal, or
  an inverted packet transmission, plays a frame of zero payload as the
  start of a stream. Repeats later in a stream are concealment. Clean
  signals, ±1000 ppm and every frequency offset up to ±2 kHz decode
  correctly.
- **Vectors and concealment:** all four failing vectors start with the
  cleared frame, so each fails on the spec's "shall not start a stream"
  sentence. The clock vectors also repeat frames, which for OpenRTX are
  allowed concealment. The options were:
  - (a) keep judging repeats as wrong data, since the API marks nothing;
  - (b) have the harness treat a frame identical to the one before it (same
    FN and payload, which a real stream never sends) as concealed;
  - (c) wait until OpenRTX's API marks undecoded frames, then have the
    adapter report those as lost.
- **Decided (N1ADJ, 2026-12-09): (b) now, then (c) if OpenRTX marks
  undecoded frames.** `no_wrong_data` (`cmd/m17harness/nowrong.go`) skips a
  delivered item identical to the one before it, but only in a voice-only
  stream (LSF Data Type Voice), because "Lost Frames" limits substitution
  to voice payloads. The first item can never be a repeat. No vector
  changed. The OpenRTX 0.5.0 results are unchanged (4 fail, each on the
  cleared first frame). Replaying the clock vectors' outputs without
  their leading cleared frames: plus2000ppm passes (1 of 12 frames,
  10 repeats). minus2000ppm passes only if all four leading cleared frames
  go: they are the cleared frame and its three repeats.
- **Reported (2026-12-09):** N1ADJ sent the report to the OpenRTX
  developers, and may follow it with a pull request.
- **Standalone repro (2026-12-05; re-run at 0.5.0 `571f2d84` on
  2026-12-09, same output):** `FrameEncoder` and `FrameDecoder` alone, with
  a stream frame corrupted after its sync word, show the same thing:
  `STREAM` returned, previous frame repeated. The report was redrafted for
  spec 2.2.0 on 2026-12-09 and sent
  (`investigations/F-305-openrtx-report.md`; the first draft is in the
  history).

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
- **Against spec 2.2.0 (2026-12-09):** OpenRTX does not conform. Failing
  vectors: every `callsign/encode/reject-*`, `broadcast-all`,
  `broadcast-all-lowercase`, `lowercase`, every `hash-*` encode and
  decode, and `callsign/decode/reserved-40-9`.
  - `@ALL` gives " ALL" (`0x0000000C0328`), `@all` and `#a` give
    `0x000000000000`, `n0call` gives `0x000000000438`.
  - `#ABC` gives " ABC" (`0x00000002FAA8`); `#........` gives
    `0xEE6B27FFFFD8`.
  - Nothing is rejected: `N0CALL!` gives N0CALL, `A@B` "A B", blank input
    `0x000000000000`. Long input is truncated: `ABCDEFGHIJ` gives
    `0x36DCE8624B11` (ABCDEFGHI), `#ABCDEFGHI` `0x30BFE75BBAA8`
    (" ABCDEFGH").
  - Hash addresses, and the Reserved `0xEE6B28000000`, decode as Standard
    callsign text.

## F-307: OpenRTX delivers an encrypted packet

- **Vector:** `robust/type/packet-encrypted`.
- **Seen (2026-12-09):** delivered, as in go-m17 (F-112).
- **Spec 2.2.0 §3.1.2:** "A receiver shall discard a Packet Mode
  transmission whose Encryption Type is not None."
- **Reading:** as F-112: the spec, though the adapter drives the frame
  decoder, which may leave TYPE to its caller.

## pyM17 (no open findings; F-401 and F-402 fixed)

pyM17 0.3.0, `M17-Project/pyM17` commit `3d9e47e4` (2026-11-18), AGPL-3.0;
retested at 0.3.1, `3c00348a` (2026-12-06), and at 0.3.3, `d9ac339f`
(2026-12-09), against spec 2.2.0.
Installed from `git archive` of that commit into a venv (`make
adapter-pym17`). The adapter was written from the README and `pydoc` output
only (PROVENANCE.md).

**Not independent of libm17.** Its README says version 0.2 was "ported from
libm17 and gr-m17" and that its tests compare it with libm17's output. A
pass by both says less than a pass by two separate implementations, and
F-401 is libm17's F-206 again.

Results at 0.3.3 against spec 2.2.0: 439 pass, 0 fail, 531 skipped, 16
recorded, including all 21 `data_type_specifier_decode` vectors (through
`packet.decode_protocol`). At 0.3.1 against 2.1.1: 387 pass, 6 fail
(F-402); at 0.3.0, 8, with F-401 (2).
- **Layers 2 to 4:** no failures. Frame decoding goes through
  `decode_lsf`, `decode_stream` and `decode_packet`, and whole
  transmissions through `Receiver`.
- **Layer 5:** transmit only. `phy.modulate` gives the shaped baseband in
  the symbols' own unit. The harness measured 1.0009 units per symbol unit
  and no symbol errors on both encode vectors, so at 800 Hz per unit it is
  at the spec's deviation. Receive is skipped: the README leaves symbol
  timing recovery to the caller.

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
  way to address broadcast is `Address::Broadcast`.
- **Against spec 2.2.0 (2026-12-09):** m17rt does not conform. Failing
  vectors: every `callsign/encode/reject-*` except `reject-ten-chars` and
  `reject-hash-nine` (the adapter refuses more than 9 bytes),
  `broadcast-all`, `broadcast-all-lowercase`, every `hash-*` encode and
  decode, and `callsign/decode/reserved-40-9`.
  - `#A` and `#a` give `0x000000000001` (A); `#ABC` `0x000000001311`;
    `#........` `0x05F5E0FFFFFF` (........).
  - Blank input, `#` and `# ` give `0x000000000000`; `@ALLX` gives
    `0x00000017BCE1`.
  - Hash addresses decode to `Address::Reserved(value)`, with no text.

## MMDVMHost (F-601 to F-607)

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
- **Spec:** 2.1.1 did not state the start state (F-002). 2.2.0 does,
  in Appendix C: the shift register holds all zeros before the first bit.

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
  sequence, and in a Data or Voice+Data stream silence is wrong data. Spec
  2.2.0's "Lost Frames" covers this case: a receiver "shall not present a
  substitute frame as a received frame (e.g. to a relay, recorder or data
  consumer)". The Internet Interface draft is not part of 2.2.0, and is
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

## F-607: MMDVMHost callsign encoding differs from spec 2.2.0

- **Vectors:** every `callsign/encode/reject-*`, `broadcast-all`,
  `broadcast-all-lowercase`, `lowercase`, `hash-lowercase`;
  `callsign/decode/reserved-40-9`. The other `hash-*` encodes and decodes
  pass.
- **Seen (2026-12-09), through `CM17Utils`:**
  - `@ALL` gives " ALL" (`0x0000000C0328`), `@all` `0x000000000000`.
  - Lowercase and other characters outside the alphabet encode as spaces:
    `n0call` gives `0x000000000438`, `#a` `0xEE6B28000000`, `N0CALL!`
    N0CALL, `A@B` "A B".
  - Blank input gives `0x000000000000`; `#` and `# ` give
    `0xEE6B28000000`, which decodes as `#`.
  - Long input is truncated: `ABCDEFGHIJ` gives ABCDEFGHI
    (`0x36DCE8624B11`), `#ABCDEFGHI` gives `#ABCDEFGH` (`0xEFA327624B11`).
- **Spec 2.2.0:** A.1 no longer maps "any invalid character" to space; A.2
  requires rejection of characters outside the alphabet, of blank
  callsigns and of callsigns over nine characters (eight after `#`),
  conversion of lowercase, and `@ALL` for BROADCAST; A.3 makes
  `0xEE6B28000000` Reserved.
- **Reading:** the spec.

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
