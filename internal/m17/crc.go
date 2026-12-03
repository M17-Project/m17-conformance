package m17

// CRC16 computes the M17 CRC: polynomial 0x5935, initial value 0xFFFF, no
// input or output reflection and no final XOR.
// Spec 2.1.1 §2.6 "CRC".
//
// Written bit by bit from the polynomial definition, for clarity rather than
// speed.
func CRC16(data []byte) uint16 {
	const poly = 0x5935 // x^16 + x^14 + x^12 + x^11 + x^8 + x^5 + x^4 + x^2 + 1
	crc := uint16(0xFFFF)
	for _, b := range data {
		for i := 7; i >= 0; i-- {
			in := uint16(b>>uint(i)) & 1
			top := crc >> 15
			crc <<= 1
			if top^in == 1 {
				crc ^= poly
			}
		}
	}
	return crc
}
