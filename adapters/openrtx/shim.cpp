// SPDX-License-Identifier: GPL-3.0-or-later
//
// C wrappers over the OpenRTX M17 classes. Written from the OpenRTX M17
// headers only (openrtx/include/protocols/M17/*.hpp and core/crc.h at the
// pinned commit; PROVENANCE.md). Every M17 step is OpenRTX's own: this file
// copies bytes in and out, converts hard bits to OpenRTX soft bits with its
// softBit() helper, and calls the classes in the order the headers describe.
#include "shim.h"

#include <cstring>
#include <string>
#include <vector>

#include "core/crc.h"
#include "protocols/M17/Callsign.hpp"
#include "protocols/M17/Constants.hpp"
#include "protocols/M17/Datatypes.hpp"
#include "protocols/M17/Decorrelator.hpp"
#include "protocols/M17/Demodulator.hpp"
#include "protocols/M17/FrameDecoder.hpp"
#include "protocols/M17/FrameEncoder.hpp"
#include "protocols/M17/Interleaver.hpp"
#include "protocols/M17/LinkSetupFrame.hpp"
#include "protocols/M17/Modulator.hpp"
#include "protocols/M17/PacketDeframer.hpp"
#include "protocols/M17/PacketFrame.hpp"
#include "protocols/M17/PacketFramer.hpp"
#include "protocols/M17/SmsPacket.hpp"
#include "protocols/M17/StreamFrame.hpp"
#include "protocols/M17/Utils.hpp"

using namespace M17;

// LinkSetupFrame has no setter for raw bytes. Its only data member is the
// packed 30-byte struct the header shows (dst, src, type, meta, crc), which
// getData() points at; this loads it.
static void loadLsf(LinkSetupFrame &l, const uint8_t *raw, size_t n)
{
	l.clear();
	std::memcpy(const_cast<uint8_t *>(l.getData()), raw, n);
}

static softFrame_t toSoft(const frame_t &f)
{
	softFrame_t s;
	for (size_t i = 0; i < s.size(); i++)
		s[i] = softBit(getBit(f, i), 1, 1);
	return s;
}

extern "C" {

uint16_t ortx_crc(const uint8_t *data, size_t len) { return crc_m17(data, len); }

void ortx_callsign_encode(const char *in, uint8_t out[6])
{
	call_t c = Callsign(in);
	std::memcpy(out, c.data(), 6);
}

void ortx_callsign_decode(const uint8_t in[6], char out[32])
{
	call_t c;
	std::memcpy(c.data(), in, 6);
	std::string s = Callsign(c);
	std::strncpy(out, s.c_str(), 31);
	out[31] = 0;
}

void ortx_lsf_encode(const uint8_t lsf[28], uint8_t frame[48], uint8_t lsf_out[30])
{
	LinkSetupFrame l;
	loadLsf(l, lsf, 28);
	l.updateCrc();
	FrameEncoder enc;
	frame_t f;
	enc.encodeLsf(l, f);
	std::memcpy(frame, f.data(), 48);
	std::memcpy(lsf_out, l.getData(), 30);
}

void ortx_stream_encode(const uint8_t lsf[30], int lich_cnt, uint16_t fn,
                        const uint8_t payload[16], uint8_t lich[12],
                        uint8_t punctured[34], uint8_t combined[46],
                        uint8_t interleaved[46], uint8_t frame[48])
{
	LinkSetupFrame l;
	loadLsf(l, lsf, 30);
	lich_t seg;
	l.generateLichSegment(seg, (uint8_t)lich_cnt);

	StreamFrame sf;
	sf.setFrameNumber(fn & 0x7FFF);
	if (fn & 0x8000)
		sf.lastFrame();
	std::memcpy(sf.data(), payload, 16);
	FrameEncoder enc;
	std::array<uint8_t, 34> p;
	enc.encodeStreamPayload(sf, p);

	std::array<uint8_t, 46> c;
	std::memcpy(c.data(), seg.data(), 12);
	std::memcpy(c.data() + 12, p.data(), 34);
	std::array<uint8_t, 46> il = c;
	interleave(il);
	std::array<uint8_t, 46> r = il;
	decorrelate(r);

	std::memcpy(lich, seg.data(), 12);
	std::memcpy(punctured, p.data(), 34);
	std::memcpy(combined, c.data(), 46);
	std::memcpy(interleaved, il.data(), 46);
	std::memcpy(frame, STREAM_SYNC_WORD.data(), 2);
	std::memcpy(frame + 2, r.data(), 46);
}

void ortx_packet_frame_encode(const uint8_t chunk[25], int eof, int counter, uint8_t frame[48])
{
	PacketFrame pf;
	std::memcpy(pf.data(), chunk, PacketFrame::DATA_SIZE);
	pf.setEof(eof != 0);
	pf.setCounter((uint8_t)counter);
	FrameEncoder enc;
	frame_t f;
	enc.encodePacketFrame(pf, f);
	std::memcpy(frame, f.data(), 48);
}

void ortx_eot(uint8_t frame[48])
{
	FrameEncoder enc;
	frame_t f;
	enc.encodeEotFrame(f);
	std::memcpy(frame, f.data(), 48);
}

size_t ortx_sms_format(const char *msg, size_t len, uint8_t *buf, size_t size)
{
	return smsPacket_format(msg, len, buf, size);
}

int ortx_packet_encode(const uint8_t *data, size_t len, uint8_t (*frames)[48],
                       uint8_t (*chunks)[26], int max)
{
	std::string copy(reinterpret_cast<const char *>(data), len);
	PacketFramer pk;
	if (!pk.init(reinterpret_cast<uint8_t *>(&copy[0]), len))
		return -1;
	FrameEncoder enc;
	PacketFrame pf;
	int n = 0;
	for (bool last = false; !last; n++) {
		if (n == max)
			return -1;
		last = pk.nextFrame(pf); // true for the EOF frame (header)
		frame_t f;
		enc.encodePacketFrame(pf, f);
		std::memcpy(frames[n], f.data(), 48);
		std::memcpy(chunks[n], pf.data(), PacketFrame::DATA_SIZE);
		chunks[n][25] = (uint8_t)((pf.isEof() ? 0x80 : 0) | (pf.getCounter() << 2));
	}
	return n;
}

void ortx_symbols(const uint8_t frame[48], int8_t symbols[192])
{
	for (int i = 0; i < 48; i++) {
		std::array<int8_t, 4> s = byteToSymbols(frame[i]);
		for (int j = 0; j < 4; j++)
			symbols[4 * i + j] = s[j];
	}
}

} // extern "C"

// rx follows the radio's receive loop as the interface survey describes it:
// reset the FrameDecoder when a new lock is acquired, decode frames only
// while locked, and collect what the decoder reports.
struct rx {
	FrameDecoder dec;
	PacketDeframer deframer;
	uint8_t pktbuf[ORTX_MAX_PACKET];
	ortx_rx_result *r;
	int streamFrames = 0;

	explicit rx(ortx_rx_result *res) : r(res)
	{
		std::memset(r, 0, sizeof(*r));
		r->lsf_stream_frame = -1;
		r->packet_result = ORTX_PKT_NONE;
		r->last_type = -1;
		dec.reset();
		deframer.init(pktbuf, sizeof(pktbuf));
	}

	void checkLsf(bool fromStream)
	{
		LinkSetupFrame l = dec.getLsf();
		if (r->lsf_ok || !l.valid())
			return;
		r->lsf_ok = 1;
		std::memcpy(r->lsf, l.getData(), 30);
		if (fromStream)
			r->lsf_stream_frame = streamFrames - 1;
	}

	void decode(const softFrame_t &soft)
	{
		FrameType t = dec.decodeFrame(soft);
		int ti = (int)t;
		r->frames++;
		if (ti >= 0 && ti < 6)
			r->types[ti]++;
		r->last_type = ti;
		switch (t) {
		case FrameType::LINK_SETUP: {
			r->lsf_seen = 1;
			if (!r->lsf_ok) {
				LinkSetupFrame l = dec.getLsf();
				std::memcpy(r->lsf, l.getData(), 30);
			}
			checkLsf(false);
			break;
		}
		case FrameType::STREAM: {
			streamFrames++;
			StreamFrame sf = dec.getStreamFrame();
			if (r->nfn < ORTX_MAX_FRAMES) {
				r->fns[r->nfn] = sf.getFrameNumber();
				std::memcpy(r->payloads[r->nfn], sf.data(), 16);
				if (r->nfn > 0 && r->fns[r->nfn] == r->fns[r->nfn - 1] &&
				    std::memcmp(r->payloads[r->nfn], r->payloads[r->nfn - 1], 16) == 0)
					r->repeats++;
				r->nfn++;
			}
			checkLsf(true);
			break;
		}
		case FrameType::PACKET: {
			const PacketFrame &pf = dec.getPacketFrame();
			std::memcpy(r->chunk, pf.data(), 25);
			r->chunk_eof = pf.isEof();
			r->chunk_counter = pf.getCounter();
			r->packet_frames++;
			DeframerResult res = deframer.pushFrame(pf);
			r->packet_result = (int)res;
			if (res == DeframerResult::COMPLETE) {
				r->packet_len = deframer.length();
				std::memcpy(r->packet, deframer.data(), r->packet_len);
			}
			break;
		}
		default:
			break;
		}
	}
};

extern "C" {

void ortx_rx_frames(const uint8_t (*frames)[48], int n, ortx_rx_result *res)
{
	rx x(res);
	for (int i = 0; i < n; i++) {
		frame_t f;
		std::memcpy(f.data(), frames[i], 48);
		x.decode(toSoft(f));
	}
}

void ortx_rx_symbols(const int8_t *symbols, size_t n, ortx_rx_result *res)
{
	rx x(res);
	for (size_t off = 0; off + FRAME_SYMBOLS <= n; off += FRAME_SYMBOLS) {
		frame_t f;
		f.fill(0);
		for (size_t i = 0; i < FRAME_SYMBOLS; i++)
			setSymbol(f, i, symbols[off + i]);
		x.decode(toSoft(f));
	}
}

void ortx_rx_baseband(const int16_t *samples, size_t n, int invert, ortx_rx_result *res)
{
	rx x(res);
	Demodulator d;
	d.init();
	bool wasLocked = false;
	// Two frames of silence after the input let the last frame through the
	// demodulator's filters, as a radio would keep listening.
	const size_t tail = 2 * FRAME_SYMBOLS * 24000 / SYMBOL_RATE;
	for (size_t i = 0; i < n + tail; i++) {
		int16_t s = i < n ? samples[i] : 0;
		if (!d.sample(s, invert != 0))
			continue;
		const softFrame_t &soft = d.getSoftFrame();
		if (!d.isLocked()) {
			wasLocked = false;
			continue;
		}
		if (!wasLocked) {
			x.dec.reset();
			x.deframer.flush();
			res->locks++;
			wasLocked = true;
		}
		x.decode(soft);
	}
	d.terminate();
}

// On a PLATFORM_LINUX build, start() opens no audio path or stream, and
// stop()/terminate() release IDs that were never assigned (the survey's
// flagged issue; FINDINGS.md, OpenRTX section). Here those calls reach the
// no-op stubs in stubs.c. init() comes before start() so the modulator's
// state is set rather than left as whatever the stack held.
static int txSend(const std::vector<frame_t> &frames)
{
	Modulator m;
	m.init();
	if (!m.start()) {
		m.terminate();
		return -1;
	}
	m.sendPreamble();
	for (const frame_t &f : frames)
		m.sendFrame(f);
	m.stop();
	m.terminate();
	return 0;
}

int ortx_tx_stream(const uint8_t lsf[30], const uint8_t (*payloads)[16], int n)
{
	LinkSetupFrame l;
	loadLsf(l, lsf, 30);
	FrameEncoder enc;
	std::vector<frame_t> frames;
	frame_t f;
	enc.encodeLsf(l, f);
	frames.push_back(f);
	for (int i = 0; i < n; i++) {
		payload_t p;
		std::memcpy(p.data(), payloads[i], 16);
		enc.encodeStreamFrame(p, f, i == n - 1);
		frames.push_back(f);
	}
	enc.encodeEotFrame(f);
	frames.push_back(f);
	return txSend(frames);
}

int ortx_tx_packet(const uint8_t lsf[30], const uint8_t *data, size_t len)
{
	LinkSetupFrame l;
	loadLsf(l, lsf, 30);
	FrameEncoder enc;
	std::vector<frame_t> frames;
	frame_t f;
	enc.encodeLsf(l, f);
	frames.push_back(f);
	std::string copy(reinterpret_cast<const char *>(data), len);
	PacketFramer pk;
	if (!pk.init(reinterpret_cast<uint8_t *>(&copy[0]), len))
		return -1;
	PacketFrame pf;
	for (bool last = false; !last;) {
		last = pk.nextFrame(pf);
		enc.encodePacketFrame(pf, f);
		frames.push_back(f);
	}
	enc.encodeEotFrame(f);
	frames.push_back(f);
	return txSend(frames);
}

} // extern "C"
