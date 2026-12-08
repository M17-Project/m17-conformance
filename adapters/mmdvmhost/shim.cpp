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

// --- CM17Control session ----------------------------------------------------

#include <arpa/inet.h>
#include <fcntl.h>
#include <sys/socket.h>
#include <unistd.h>

#include "M17Control.h"
#include "M17Network.h"
#include "RSSIInterpolator.h"

// M17Control.cpp refers to this global, which MMDVMHost's main program
// defines. The adapter is never in listen-only mode.
bool g_listenOnly = false;

struct mh_session {
	int                gw;      // the stand-in gateway's socket
	sockaddr_in        host;    // MMDVMHost's network port
	CM17Network*       network;
	CRSSIInterpolator* rssi;
	CM17Control*       control;
};

static int bindLocal(unsigned short port, unsigned short* bound) {
	int fd = socket(AF_INET, SOCK_DGRAM, 0);
	if (fd < 0)
		return -1;
	sockaddr_in a{};
	a.sin_family = AF_INET;
	a.sin_port = htons(port);
	a.sin_addr.s_addr = htonl(INADDR_LOOPBACK);
	socklen_t l = sizeof a;
	if (bind(fd, (sockaddr*)&a, sizeof a) != 0 || getsockname(fd, (sockaddr*)&a, &l) != 0) {
		close(fd);
		return -1;
	}
	*bound = ntohs(a.sin_port);
	return fd;
}

mh_session* mh_open(const char* callsign, unsigned int can) {
	unsigned short gwPort, hostPort;
	int gw = bindLocal(0, &gwPort);
	if (gw < 0)
		return nullptr;
	fcntl(gw, F_SETFL, O_NONBLOCK);
	// A free port for MMDVMHost: bind one, note it, release it.
	int tmp = bindLocal(0, &hostPort);
	if (tmp < 0) {
		close(gw);
		return nullptr;
	}
	close(tmp);
	mh_session* s = new mh_session();
	s->gw = gw;
	s->host.sin_family = AF_INET;
	s->host.sin_port = htons(hostPort);
	s->host.sin_addr.s_addr = htonl(INADDR_LOOPBACK);
	s->network = new CM17Network("127.0.0.1", hostPort, "127.0.0.1", gwPort, false);
	if (!s->network->open()) {
		delete s->network;
		close(gw);
		delete s;
		return nullptr;
	}
	s->network->enable(true);
	s->rssi = new CRSSIInterpolator();
	// selfOnly false and allowEncryption true: accept everything.
	s->control = new CM17Control(callsign, can, false, true, s->network, 180U, false, s->rssi);
	s->control->enable(true);
	return s;
}

void mh_close(mh_session* s) {
	delete s->control;
	s->network->close();
	delete s->network;
	delete s->rssi;
	close(s->gw);
	delete s;
}

int mh_send_net(mh_session* s, const uint8_t* data, size_t len) {
	return sendto(s->gw, data, len, 0, (sockaddr*)&s->host, sizeof s->host) == (ssize_t)len;
}

void mh_pump(mh_session* s, unsigned int ms) {
	for (unsigned int t = 0; t < ms; t += 10) {
		s->network->clock(10);
		s->control->clock(10);
		usleep(1000);
	}
}

unsigned int mh_read_modem(mh_session* s, uint8_t* buf) { return s->control->readModem(buf); }

int mh_recv_net(mh_session* s, uint8_t* buf, size_t cap) {
	ssize_t n = recv(s->gw, buf, cap, 0);
	return n > 0 ? (int)n : 0;
}

int mh_write_modem(mh_session* s, uint8_t tag, const uint8_t* frame) {
	unsigned char b[2 + 48];
	b[0] = tag;
	b[1] = 0;
	std::memcpy(b + 2, frame, 48);
	return s->control->writeModem(b, sizeof b) ? 1 : 0;
}
