// SPDX-License-Identifier: GPL-2.0-only
//
// Thin wrappers over MMDVMHost's public M17 classes (see shim.h). No M17
// processing is done here.
#include "shim.h"

#include <cstring>
#include <string>
#include <vector>

#include "Golay24128.h"
#include "M17CRC.h"
#include "M17Convolution.h"
#include "M17Utils.h"

void mh_crc16(const uint8_t* data, size_t n, uint8_t* crc) {
	std::vector<unsigned char> buf(n + 2, 0);
	if (n > 0)
		std::memcpy(buf.data(), data, n);
	CM17CRC::encodeCRC16(buf.data(), (unsigned int)(n + 2));
	crc[0] = buf[n];
	crc[1] = buf[n + 1];
}

uint32_t mh_golay_encode(uint32_t data) { return CGolay24128::encode24128(data); }

int mh_golay_decode(uint32_t code, uint32_t* out) {
	unsigned int o = 0;
	bool r = CGolay24128::decode24128(code, o);
	*out = o;
	return r ? 1 : 0;
}

void mh_callsign_encode(const char* callsign, uint8_t* address) {
	CM17Utils::encodeCallsign(std::string(callsign), address);
}

void mh_callsign_decode(const uint8_t* address, char* out, size_t size) {
	std::string s;
	CM17Utils::decodeCallsign(address, s);
	std::strncpy(out, s.c_str(), size - 1);
	out[size - 1] = 0;
}

unsigned int mh_conv_decode(int pattern, const uint8_t* in, uint8_t* out) {
	CM17Convolution c;
	switch (pattern) {
	case 1: return c.decodeLinkSetup(in, out);
	case 2: return c.decodeData(in, out);
	default: return c.decodePacket(in, out);
	}
}

void mh_conv_encode(int pattern, const uint8_t* in, uint8_t* out) {
	CM17Convolution c;
	switch (pattern) {
	case 1: c.encodeLinkSetup(in, out); break;
	case 2: c.encodeData(in, out); break;
	default: c.encodePacket(in, out); break;
	}
}
