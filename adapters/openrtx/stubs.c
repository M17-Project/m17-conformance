// SPDX-License-Identifier: GPL-3.0-or-later
//
// No-op stand-ins for the seven OpenRTX core audio functions that the M17
// demodulator and modulator reference for their radio-facing methods. The
// interface survey (PROVENANCE.md) found that a host build needs only these
// symbols, and that Demodulator::sample() does not call them. They are
// platform plumbing, not M17 processing. Their declarations are in headers
// this project does not read, so they are defined here by name only and
// return zero.
int audioPath_request(void) { return 0; }
int audioPath_release(void) { return 0; }
int audioPath_getStatus(void) { return 0; }
int audioStream_start(void) { return 0; }
int audioStream_stop(void) { return 0; }
int audioStream_terminate(void) { return 0; }
int inputStream_getData(void) { return 0; }
