Subject: libm17: please document the error return values in m17.h

Hi Wojciech,

I've been running libm17 (master, 49c3010, 1.4.3) against a set of M17
conformance test vectors, using only the public API in `m17.h`. Decoding
looks good. One request about documentation.

Two decoders report an uncorrectable Golay word with a special value, but
neither value is documented in `m17.h` or the README, so a caller has to
discover them by experiment:

1. **`golay24_sdecode`** returns `0xFFFF` when the codeword has 4 bit errors
   (I tried 60 random words with random 4-error patterns: `0xFFFF` every
   time). Correctable words return their 12-bit data, so the value is
   unambiguous. A caller who masks the result to 12 bits, as I first did,
   gets `0xFFF`, which is a valid data word.

2. **`decode_str_frame`** (and presumably `decode_str_frame_ctx`) sets
   `*lich_cnt` to 255 and fills `lich[]` with zeros when a LICH Golay word
   can't be corrected. FN and payload are still decoded correctly.
   A receiver that rebuilds the LSF from the LICH needs to know to check
   for `lich_cnt > 5`; otherwise it may use 255 as a chunk index.

A few other functions now return `int8_t` in 1.4.3 with no description of
the values: `decode_LICH`, `extract_LICH`, `gen_frame` and `gen_frame_i8`,
`set_LSF`, `set_LSF_meta_ecd`.

Would you be willing to add a line to each declaration saying what a
failure looks like? Something like:

```c
// Returns the 12 data bits, or 0xFFFF if the word is uncorrectable.
uint16_t golay24_sdecode(const uint16_t codeword[24]);

// On an uncorrectable LICH, *lich_cnt is set to 255 and lich[] to zeros.
uint32_t decode_str_frame(...);
```

(If you'd rather, named constants such as `M17_GOLAY_UNCORRECTABLE` and
`M17_LICH_CNT_INVALID` would make caller code self-explanatory.)

A minimal reproduction, using only the public API:

```c
#include <stdio.h>
#include <stdint.h>
#include "m17.h"

static uint16_t decode(uint32_t cw)
{
	uint16_t soft[24];
	for (int i = 0; i < 24; i++)
		soft[i] = ((cw >> (23 - i)) & 1) ? 0xFFFF : 0x0000;
	return golay24_sdecode(soft);
}

int main(void)
{
	printf("0xFFF clean      -> 0x%03X\n", decode(golay24_encode(0xFFF)));
	printf("0x000 + 4 errors -> 0x%04X\n", decode(golay24_encode(0x000) ^ 0xA40080));
	printf("0xA5C + 4 errors -> 0x%04X\n", decode(golay24_encode(0xA5C) ^ 0x828020));
	return 0;
}
```

Output with 49c3010:

```
0xFFF clean      -> 0xFFF
0x000 + 4 errors -> 0xFFFF
0xA5C + 4 errors -> 0xFFFF
```

Thanks,
Jim N1ADJ
