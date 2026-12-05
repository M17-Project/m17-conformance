Subject: libm17: golay24_sdecode doesn't flag some 4-error words (results 0xF00-0xFFF)

Hi Wojciech,

A follow-up to my note about the `0xFFFF` return value. With the
conformance harness now reading that value as "uncorrectable", two of the
M17 conformance vectors still fail against libm17 master (49c3010, 1.4.3):
`golay/decode/fff-4err-1` and `fff-4err-2`. Both are the codeword for data
`0xFFF` with 4 bit errors, and `golay24_sdecode` returns `0x0FFF` instead
of `0xFFFF`.

So I ran every error pattern on every data word through the public API
(hard inputs: `0x0000` and `0xFFFF` soft bits):

- **0 to 3 errors:** all 9,424,896 patterns decode correctly.
- **4 errors:** of 43,524,096 patterns, 43,440,528 return `0xFFFF`. The
  other 83,568 (0.19%) return a data word with no flag: 69,640 of them a
  *different* word from the one sent.
- **Every unflagged result is between `0xF00` and `0xFFF`.** No 4-error
  pattern that decodes to anything else escapes the flag. Data `0xFFF`
  itself is never flagged: all 10,626 of its 4-error patterns return
  `0x0FFF`.

A hard-decision word with 4 errors sits at distance 4 from six codewords,
so a decoder can't choose among them; returning one without the flag means
a wrong LICH chunk can be accepted as good. The M17 spec doesn't define
Golay decoder behaviour, so this is about the library's own flag rather
than spec conformance. The `0xF00`-`0xFFF` pattern looks like the
uncorrectable check and the top four data bits interact somewhere, but I
haven't read the source, so that's only a guess from outside.

Two examples (24-bit words, data first):

| Sent data | Codeword | Error pattern | Received | Returned | Codeword of returned data |
| --- | --- | --- | --- | --- | --- |
| `0x000` | `000000` | `004805` | `004805` | `0x0F04` | `F04805` (distance 4) |
| `0xA5C` | `A5CAB2` | `000498` | `A5CE2A` | `0x0FFC` | `FFCE2A` (distance 4) |

Reproduction (public API only; takes about 20 seconds):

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
	long flagged = 0, same = 0, other = 0, outside_f = 0;

	printf("0x000 + err 004805 -> 0x%04X\n", decode(golay24_encode(0x000) ^ 0x004805));
	printf("0xA5C + err 000498 -> 0x%04X\n", decode(golay24_encode(0xA5C) ^ 0x000498));

	for (uint16_t data = 0; data < 4096; data++) {
		uint32_t cw = golay24_encode(data);
		for (int a = 0; a < 24; a++)
		for (int b = a + 1; b < 24; b++)
		for (int c = b + 1; c < 24; c++)
		for (int d = c + 1; d < 24; d++) {
			uint16_t r = decode(cw ^ (1u << a) ^ (1u << b) ^ (1u << c) ^ (1u << d));
			if (r == 0xFFFF)
				flagged++;
			else {
				if (r == data) same++; else other++;
				if (r < 0xF00) outside_f++;
			}
		}
	}
	printf("4 errors: flagged %ld, unflagged same data %ld, unflagged other data %ld\n",
		flagged, same, other);
	printf("unflagged results below 0xF00: %ld\n", outside_f);
	return 0;
}
```

Output with 49c3010:

```
0x000 + err 004805 -> 0x0F04
0xA5C + err 000498 -> 0x0FFC
4 errors: flagged 43440528, unflagged same data 13928, unflagged other data 69640
unflagged results below 0xF00: 0
```

Thanks,
Jim N1ADJ
