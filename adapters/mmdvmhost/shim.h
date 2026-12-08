// SPDX-License-Identifier: GPL-2.0-only
//
// C entry points over MMDVMHost's M17 classes, for cgo. Written from the
// MMDVMHost headers at the pinned commit (PROVENANCE.md).
#ifndef MH_SHIM_H
#define MH_SHIM_H

#include <stddef.h>
#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

// CM17CRC::encodeCRC16 over a buffer of n data bytes followed by two bytes
// for the CRC; the CRC is copied to crc[0..1].
void mh_crc16(const uint8_t* data, size_t n, uint8_t* crc);

uint32_t mh_golay_encode(uint32_t data);
// Returns CGolay24128::decode24128's result; *out gets its output.
int mh_golay_decode(uint32_t code, uint32_t* out);

void mh_callsign_encode(const char* callsign, uint8_t* address);
// Writes at most size-1 characters and a terminating NUL.
void mh_callsign_decode(const uint8_t* address, char* out, size_t size);

// pattern 1, 2 or 3: CM17Convolution::decodeLinkSetup, decodeData or
// decodePacket. Returns the decoder's return value.
unsigned int mh_conv_decode(int pattern, const uint8_t* in, uint8_t* out);
// encodeLinkSetup, encodeData or encodePacket.
void mh_conv_encode(int pattern, const uint8_t* in, uint8_t* out);

// A CM17Control with a real CM17Network talking UDP on localhost to a
// socket the shim holds, standing in for M17Gateway.
typedef struct mh_session mh_session;
// callsign is the station's own callsign, can its Channel Access Number.
// Returns NULL on failure.
mh_session* mh_open(const char* callsign, unsigned int can);
void mh_close(mh_session* s);
// Sends a datagram from the gateway socket to MMDVMHost.
int mh_send_net(mh_session* s, const uint8_t* data, size_t len);
// Runs CM17Control and CM17Network clocks for about ms milliseconds.
void mh_pump(mh_session* s, unsigned int ms);
// Next frame for the modem (CM17Control::readModem); 0 when none.
unsigned int mh_read_modem(mh_session* s, uint8_t* buf);
// Next datagram MMDVMHost sent to the gateway; 0 when none.
int mh_recv_net(mh_session* s, uint8_t* buf, size_t cap);
// CM17Control::writeModem with tag, a zero byte, then the 48-byte frame.
int mh_write_modem(mh_session* s, uint8_t tag, const uint8_t* frame);

#ifdef __cplusplus
}
#endif

#endif
