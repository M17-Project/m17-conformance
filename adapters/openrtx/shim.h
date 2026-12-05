// SPDX-License-Identifier: GPL-3.0-or-later
//
// C interface to the OpenRTX M17 classes, for cgo. Each function only calls
// OpenRTX code and moves bytes; see shim.cpp.
#ifndef ORTX_SHIM_H
#define ORTX_SHIM_H

#include <stddef.h>
#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

#define ORTX_MAX_FRAMES 1024
#define ORTX_MAX_PACKET 1024

// Frame types, in the order of M17::FrameType.
enum { ORTX_PREAMBLE, ORTX_LINK_SETUP, ORTX_STREAM, ORTX_PACKET, ORTX_EOT, ORTX_UNKNOWN };

// Results of M17::PacketDeframer::pushFrame, in the order of DeframerResult;
// ORTX_PKT_NONE means no packet frame was seen.
enum { ORTX_PKT_IN_PROGRESS, ORTX_PKT_COMPLETE, ORTX_PKT_ERR_CRC, ORTX_PKT_ERR_OVERFLOW,
       ORTX_PKT_ERR_SEQUENCE, ORTX_PKT_ERR_INVALID_FRAME, ORTX_PKT_NONE };

uint16_t ortx_crc(const uint8_t *data, size_t len);
void ortx_callsign_encode(const char *in, uint8_t out[6]);
void ortx_callsign_decode(const uint8_t in[6], char out[32]);

// lsf: dst, src, type and meta (28 bytes). Writes the frame and the 30-byte
// LSF with the CRC that LinkSetupFrame::updateCrc() computed.
void ortx_lsf_encode(const uint8_t lsf[28], uint8_t frame[48], uint8_t lsf_out[30]);

// fn is the 16-bit field: bit 15 is the end-of-stream flag.
void ortx_stream_encode(const uint8_t lsf[30], int lich_cnt, uint16_t fn,
                        const uint8_t payload[16], uint8_t lich[12],
                        uint8_t punctured[34], uint8_t combined[46],
                        uint8_t interleaved[46], uint8_t frame[48]);
void ortx_packet_frame_encode(const uint8_t chunk[25], int eof, int counter, uint8_t frame[48]);
void ortx_eot(uint8_t frame[48]);
size_t ortx_sms_format(const char *msg, size_t len, uint8_t *buf, size_t size);

// Splits data into packet frames with M17::PacketFramer and encodes each.
// chunks get the 26 framed bytes (25 data bytes and the metadata byte).
// Returns the number of frames, or -1 if init() failed or max was reached.
int ortx_packet_encode(const uint8_t *data, size_t len, uint8_t (*frames)[48],
                       uint8_t (*chunks)[26], int max);

// M17::byteToSymbols over a whole frame.
void ortx_symbols(const uint8_t frame[48], int8_t symbols[192]);

typedef struct {
	int frames;                 // frames passed to FrameDecoder
	int types[6];               // count of each FrameType
	int locks;                  // demodulator locks acquired
	int lsf_seen;               // a Link Setup Frame was decoded
	int lsf_ok;                 // a valid LSF was found (LinkSetupFrame::valid())
	uint8_t lsf[30];            // the first valid LSF, or the last one seen
	int lsf_stream_frame;       // stream frame index at which a valid LSF first
	                            // appeared from a stream frame, or -1
	int nfn;
	uint16_t fns[ORTX_MAX_FRAMES];
	uint8_t payloads[ORTX_MAX_FRAMES][16];
	int packet_result;          // last DeframerResult, or ORTX_PKT_NONE
	int packet_frames;
	uint8_t packet[ORTX_MAX_PACKET];
	size_t packet_len;
	uint8_t chunk[25];          // the last packet frame decoded
	int chunk_eof;
	int chunk_counter;
	int last_type;
	int repeats;                // stream frames identical to the one before
	                            // (frame number and payload): a diagnostic
} ortx_rx_result;

// Receivers. Each takes a fresh FrameDecoder.
// Whole frames as bytes (including sync), as hard bits.
void ortx_rx_frames(const uint8_t (*frames)[48], int n, ortx_rx_result *r);
// Frame-aligned symbols (n a multiple of 192), as hard bits.
void ortx_rx_symbols(const int8_t *symbols, size_t n, ortx_rx_result *r);
// Baseband, s16 at 24 kHz, through M17::Demodulator.
void ortx_rx_baseband(const int16_t *samples, size_t n, int invert, ortx_rx_result *r);

// Transmitter: M17::Modulator, which writes to its fixed output file on a
// PLATFORM_LINUX build. lsf is 30 bytes. Returns 0, or -1 if start() failed.
int ortx_tx_stream(const uint8_t lsf[30], const uint8_t (*payloads)[16], int n);
int ortx_tx_packet(const uint8_t lsf[30], const uint8_t *data, size_t len);

#ifdef __cplusplus
}
#endif

#endif
