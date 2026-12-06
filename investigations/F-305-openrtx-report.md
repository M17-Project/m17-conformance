Title: M17 FrameDecoder returns STREAM for a stream frame it could not decode; getStreamFrame() repeats the previous frame

**Version:** OpenRTX master `95f7c420`, M17 protocol code built for the
host (`-DPLATFORM_LINUX`), macOS arm64, Apple clang.

**Summary**

When a frame carries the stream sync word but its contents can't be decoded,
`FrameDecoder::decodeFrame()` still returns `FrameType::STREAM`, and
`getStreamFrame()` still holds the previous frame. A caller following the
documented pattern ("decodeFrame, then getStreamFrame on STREAM") gets the
last frame again: same frame number, same payload. If no stream frame has
been decoded yet, it gets a cleared frame (FN 0, all-zero payload). The API
gives no way to tell a failed frame from a new one.

**Minimal reproduction** (public M17 classes only, no baseband): encode an
LSF and four stream frames with `FrameEncoder`, corrupt the third frame
heavily after its sync word, and decode each with `FrameDecoder`:

```cpp
#include <cstdio>
#include "protocols/M17/FrameEncoder.hpp"
#include "protocols/M17/FrameDecoder.hpp"
#include "protocols/M17/LinkSetupFrame.hpp"
#include "protocols/M17/Callsign.hpp"
#include "protocols/M17/Utils.hpp"
using namespace M17;

static softFrame_t soft(const frame_t &f)
{
    softFrame_t s;
    for (size_t i = 0; i < s.size(); i++)
        s[i] = getBit(f, i) ? 0xFFFF : 0x0000;
    return s;
}

int main()
{
    LinkSetupFrame lsf;
    lsf.setSource(Callsign("N0CALL"));
    FrameEncoder enc;
    FrameDecoder dec;
    frame_t f;
    enc.encodeLsf(lsf, f);
    dec.decodeFrame(soft(f));
    for (int i = 0; i < 4; i++) {
        payload_t p;
        p.fill(0x10 * (i + 1));
        enc.encodeStreamFrame(p, f, false);
        softFrame_t s = soft(f);
        if (i == 2) // corrupt every third bit after the sync word
            for (size_t b = 16; b < s.size(); b += 3)
                s[b] ^= 0xFFFF;
        FrameType t = dec.decodeFrame(s);
        StreamFrame sf = dec.getStreamFrame();
        printf("sent FN %d: type %d, getStreamFrame FN %d payload %02x\n",
               i, (int)t, sf.getFrameNumber(), sf[0]);
    }
}
```

Output:

```
sent FN 0: type 2, getStreamFrame FN 0 payload 10
sent FN 1: type 2, getStreamFrame FN 1 payload 20
sent FN 2: type 2, getStreamFrame FN 1 payload 20   <- frame 1 again
sent FN 3: type 2, getStreamFrame FN 3 payload 40
```

Built against the M17 sources plus `core/crc.c` and `core/dsp.cpp`, with
`-DPLATFORM_LINUX` and no-op stubs for the seven core audio functions the
demodulator and modulator reference.

**Where it shows up on air**

We found this with baseband test signals (24 kHz, fed through
`Demodulator::sample()` with the same pattern as the radio: reset the decoder
on a new lock, decode only while locked):

- **Symbol clock off by +2000 ppm** (12-frame voice stream): frame numbers
  0, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1. Ten frames are copies of frame 1.
- **Symbol clock off by −2000 ppm:** 0, 0, 0, 0, 7, 7, 9, 9, then the last
  frame. Five copies.
- **Inverted packet transmission:** the inverted LSF sync word is the stream
  sync word. The decoder reports two stream frames with FN 0 and all-zero
  payloads from a transmission that contains no stream frames.

Clean signals, ±1000 ppm, frequency offsets up to ±2 kHz and deviation
from ×0.8 to ×1.2 all decode correctly. ±2000 ppm is beyond what a real
radio should produce. The issue is what happens when a frame fails, not the
lock range.

**Why it matters**

A receiver on a weak or marginal signal plays the previous voice frame
again, or a frame that was never sent, instead of treating it as lost. For
data, the payload is delivered as if it had arrived. A repeated FN is a hint,
but callers can't depend on it: a cleared frame has FN 0, and the
first repeats look like valid frames.

**Suggestion**

Give the caller a way to know the stream frame wasn't decoded: return a
different `FrameType` (for example `UNKNOWN`), or add a validity flag or
error count that `getStreamFrame()`'s caller can check. We haven't read the
implementation, so we can't say where the decision is made.
`FrameDecoder.hpp` declares `MAX_STREAM_BIT_ERRORS`, which may be the
relevant threshold.

The test signals can be sent if useful (raw float32 in Hz of deviation, or
converted to s16 at 24 kHz).
