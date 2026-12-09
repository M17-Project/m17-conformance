"""m17-conformance adapter for pyM17 (https://github.com/M17-Project/pyM17).

Protocol (README.md, "Writing an adapter"): the harness starts this program
once per vector, writes one JSON request to stdin and reads one JSON response
from stdout.

    request:  {"protocol": 1, "id": "...", "op": "...", "mode": "...", "inputs": {...}}
    response: {"outputs": {...}} or {"unsupported": "reason"} or {"error": "message"}

With -info it prints {"implementation": "...", "version": "..."} instead.

The adapter only calls pyM17's public API, learned from its README and pydoc
output (CLAUDE.md). Where the library has no function for a step, the op is
unsupported rather than reimplemented here, so a pass means pyM17 produced
the output. The one exception, as in the go-m17 adapter, is mapping between
dibits and symbols through the library's exported SYMBOL_MAP, which the
vectors' bit form of a frame needs.

pyM17 is AGPL-3.0, and this adapter imports it, so this directory is
AGPL-3.0-or-later (LICENSE). The harness only runs it as a process.
"""

import json
import sys
from importlib import metadata

import m17
from m17 import callsign, fec, packet, phy
from m17 import lsf as L


class Unsupported(Exception):
    pass


# --- vector format helpers ---------------------------------------------------


def in_bits(inputs, key):
    b = inputs[key]
    raw = bytes.fromhex(b["hex"])
    return [(raw[i // 8] >> (7 - i % 8)) & 1 for i in range(b["bits"])]


def pack(bits):
    out = bytearray((len(bits) + 7) // 8)
    for i, v in enumerate(bits):
        out[i // 8] |= (v & 1) << (7 - i % 8)
    return bytes(out)


def in_bytes(inputs, key):
    return pack(in_bits(inputs, key))


def bits_out(bits):
    return {"hex": pack(bits).hex(), "bits": len(bits)}


def bytes_out(b):
    return {"hex": bytes(b).hex(), "bits": 8 * len(b)}


def uint_out(v, n):
    return bits_out([(v >> (n - 1 - i)) & 1 for i in range(n)])


def unpack(b, n):
    return [(b[i // 8] >> (7 - i % 8)) & 1 for i in range(n)]


def soft(bits):
    return [0xFFFF if b else 0 for b in bits]


# SYMBOL_MAP is indexed by dibit value (pydoc: SYMBOL_MAP = (1, 3, -1, -3)).
def bits_to_syms(bits):
    return [phy.SYMBOL_MAP[bits[i] << 1 | bits[i + 1]] for i in range(0, len(bits) - 1, 2)]


def syms_to_bits(syms):
    out = []
    for s in syms:
        d = phy.SYMBOL_MAP.index(s)
        out += [d >> 1, d & 1]
    return out


def payload_syms(frame_bits):
    """The 184 payload symbols of a 384-bit frame (sync word first)."""
    return bits_to_syms(frame_bits[16:])


PATTERNS = {"P1": fec.P1, "P2": fec.P2, "P3": fec.P3}


def lsf_from_bytes(b):
    return L.LSF.from_bytes(bytes(b))


def full_lsf(lsd):
    """LSF bytes from the 28 bytes before the CRC, with the library's CRC."""
    return lsd + m17.crc16(lsd).to_bytes(2, "big")


def with_crc(data):
    return data + m17.crc16(data).to_bytes(2, "big")


# --- ops -----------------------------------------------------------------------


def op_crc16(inp):
    return {"crc": uint_out(m17.crc16(in_bytes(inp, "data")), 16)}


def op_callsign_encode(inp):
    try:
        return {"address": bytes_out(callsign.callsign_to_bytes(inp["callsign"]))}
    except ValueError as e:
        return {"rejected": str(e)}


def op_callsign_decode(inp):
    a = in_bytes(inp, "address")
    cs = callsign.callsign_from_bytes(a)
    # pyM17: "@ALL" is broadcast, "" is 0 and the reserved range, and a
    # leading "#" marks its hash (extended) range.
    if cs == "@ALL":
        return {"category": "broadcast"}
    if cs == "":
        return {"category": "reserved"}
    if cs.startswith("#"):
        return {"category": "extended", "callsign": cs}
    return {"category": "standard", "callsign": cs}


def op_golay24_encode(inp):
    v = 0
    for b in in_bits(inp, "data"):
        v = v << 1 | b
    return {"codeword": uint_out(fec.golay24_encode(v), 24)}


def op_golay24_decode(inp):
    d = fec.golay24_soft_decode(soft(in_bits(inp, "codeword")))
    if d is None:
        return {"uncorrectable": True}
    return {"data": uint_out(d, 12), "uncorrectable": False}


def conv(bits, pattern=(1,), out_len=None):
    n = len(bits)
    if out_len is None:
        out_len = 2 * (n + 4)
    return fec.conv_encode(pack(bits), n, pattern, out_len)


def op_conv_encode(inp):
    return {"type2": bits_out(conv(in_bits(inp, "type1")))}


def op_viterbi_decode(inp):
    t3 = in_bits(inp, "type3")
    n = inp["type1_bits"]
    out, metric = fec.viterbi_decode(soft(t3), PATTERNS[inp["pattern"]])
    # pydoc: the output starts with 4 zero bits and the data begins at bit 8.
    return {"type1": bits_out(unpack(out[1:], n)), "pym17_metric": metric}


def op_bits_to_symbols(inp):
    return {"symbols": bits_to_syms(in_bits(inp, "bits"))}


def op_preamble(inp):
    return {"symbols": list(phy.preamble(bert=inp.get("next_sync") == "bert"))}


def op_eot(inp):
    return {"symbols": list(phy.eot())}


def op_lsf_encode(inp):
    lsd = b"".join(in_bytes(inp, k) for k in ("dst", "src", "type", "meta"))
    crc = m17.crc16(lsd)
    lsf_bytes = lsd + crc.to_bytes(2, "big")
    type1 = unpack(lsf_bytes, 240)
    syms = list(m17.lsf_frame(lsf_from_bytes(lsf_bytes)))
    return {
        "crc": uint_out(crc, 16),
        "type1": bits_out(type1),
        "type2": bits_out(conv(type1)),
        "type3": bits_out(conv(type1, fec.P1, 368)),
        "frame": bits_out(syms_to_bits(syms)),
        "symbols": syms,
    }


def op_lsf_decode(inp):
    f = m17.decode_lsf(payload_syms(in_bits(inp, "frame")))
    d = bytes(f.data)
    return {
        "type1": bytes_out(d),
        "dst": bytes_out(d[0:6]),
        "src": bytes_out(d[6:12]),
        "type": bytes_out(d[12:14]),
        "meta": bytes_out(d[14:28]),
        "crc": bytes_out(d[28:30]),
        "crc_ok": bool(f.crc_ok),
        "pym17_metric": f.metric,
    }


def op_stream_encode(inp):
    lsf_bytes = in_bytes(inp, "lsf")
    cnt = inp["lich_cnt"]
    fn_bits = in_bits(inp, "fn")
    fn = int.from_bytes(pack(fn_bits), "big")
    payload = in_bytes(inp, "payload")
    l = lsf_from_bytes(lsf_bytes)
    lich = l.lich(cnt)
    type1 = fn_bits + unpack(payload, 128)
    syms = list(m17.stream_frame(l, fn & 0x7FFF, payload, last=bool(fn & 0x8000), lich_counter=cnt))
    return {
        "lich": bytes_out(lich),
        "lich_encoded": bits_out(fec.encode_lich(lich)),
        "type1": bits_out(type1),
        "type2": bits_out(conv(type1)),
        "type3": bits_out(conv(type1, fec.P2, 272)),
        "frame": bits_out(syms_to_bits(syms)),
        "symbols": syms,
    }


def op_stream_decode(inp):
    f = m17.decode_stream(payload_syms(in_bits(inp, "frame")))
    fn = (f.fn & 0x7FFF) | (0x8000 if f.last else 0)
    out = {
        "fn": uint_out(fn, 16),
        "payload": bytes_out(f.payload),
        "type1": bytes_out(fn.to_bytes(2, "big") + bytes(f.payload)),
        "lich_ok": f.lich_counter is not None,
        "pym17_metric": f.metric,
    }
    if f.lich_counter is not None:
        chunk = bytes(f.lich)
        out["lich_chunk"] = bytes_out(chunk)
        out["lich_cnt"] = f.lich_counter
        out["lich"] = bytes_out(chunk + bytes([f.lich_counter << 5]))
    return out


def op_data_type_specifier(inp):
    try:
        p = packet.build_packet(inp["value"], b"")
    except ValueError as e:
        return {"rejected": str(e)}
    return {"bytes": bytes_out(p[:-2])}  # protocol, empty data, CRC


def op_data_type_specifier_decode(inp):
    r = packet.decode_protocol(in_bytes(inp, "bytes"))
    if r is None:
        return {"rejected": "decode_protocol returned None"}
    return {"value": r[0], "length": r[1]}


def op_sms_encode(inp):
    return {"data": bytes_out(m17.sms(inp["text"])[:-2])}  # without the CRC


def packet_frames_syms(data):
    """Packet frames of Application Packet Data plus the library's CRC."""
    out = []
    for chunk, counter, last in packet.split_packet(with_crc(data)):
        out.append(list(m17.packet_frame(chunk, counter, last)))
    return out


def op_packet_encode(inp):
    data = in_bytes(inp, "data")
    return {
        "crc": uint_out(m17.crc16(data), 16),
        "frames": [bits_out(syms_to_bits(s)) for s in packet_frames_syms(data)],
    }


def op_packet_frame_encode(inp):
    syms = list(m17.packet_frame(in_bytes(inp, "chunk"), inp["counter"], bool(inp["eof"])))
    return {"frame": bits_out(syms_to_bits(syms)), "symbols": syms}


def op_packet_frame_decode(inp):
    f = m17.decode_packet(payload_syms(in_bits(inp, "frame")))
    return {
        "chunk": bytes_out(f.data),
        "eof": bool(f.last),
        "counter": f.counter,
        "pym17_metric": f.metric,
    }


def packet_data(p):
    # Packet(protocol, data): the receiver splits off the data type specifier.
    return packet.encode_protocol(p.protocol) + bytes(p.data)


def op_packet_decode(inp):
    asm = packet.PacketAssembler()
    pk = None
    for fb in [in_bits({"f": f}, "f") for f in inp["frames"]]:
        r = asm.add(m17.decode_packet(payload_syms(fb)))
        if r is not None:
            pk = r
    if pk is None:
        return {"complete": False}
    return {"complete": True, "crc_ok": bool(pk.crc_ok), "data": bytes_out(packet_data(pk))}


def is_bert(req):
    return req.get("mode") == "bert" or "/bert-" in req.get("id", "") or "bert" in req.get("id", "").split("/")[-1]


def op_tx_encode(inp, req):
    mode = inp.get("mode", req.get("mode"))
    if mode == "bert":
        raise Unsupported("pyM17 has no PRBS9 generator; bert_frame() takes the data")
    l = lsf_from_bytes(in_bytes(inp, "lsf"))
    if mode == "packet":
        syms = m17.encode_packet(l, with_crc(in_bytes(inp, "data")))
    elif mode == "stream":
        payloads = [pack(in_bits({"p": p}, "p")) for p in inp["payloads"]]
        syms = m17.encode_stream(l, payloads)
    else:
        raise ValueError("unknown mode %r" % mode)
    return {"symbols": list(syms)}


def receive(syms):
    """Feed symbols to pyM17's Receiver a frame at a time and collect events."""
    rx = m17.Receiver()
    out = {}
    lsf = None
    from_lich = None
    stream_frames = 0
    fns, payloads = [], []
    packet_seen = False
    pk = None
    for i in range(0, len(syms), 192):
        for e in rx.feed(syms[i : i + 192]):
            if isinstance(e, m17.LSFFrame):
                if e.crc_ok and lsf is None:
                    lsf = bytes(e.data)
            elif isinstance(e, m17.StreamFrame):
                stream_frames += 1
                fns.append((e.fn & 0x7FFF) | (0x8000 if e.last else 0))
                payloads.append(bytes_out(e.payload))
            elif isinstance(e, m17.PacketFrame):
                packet_seen = True
            elif isinstance(e, m17.Packet):
                pk = e
        if lsf is None and from_lich is None and rx.lsf is not None and stream_frames:
            lsf = rx.lsf.to_bytes()
            from_lich = stream_frames - 1
    out["lsf_crc_ok"] = lsf is not None
    if lsf is not None:
        out["lsf"] = bytes_out(lsf)
    if from_lich is not None:
        out["lsf_complete_frame"] = from_lich
    if stream_frames:
        out["fns"] = fns
        out["payloads"] = payloads
        out["eos"] = any(f & 0x8000 for f in fns)
    if packet_seen or pk is not None:
        out["packet_complete"] = pk is not None
        if pk is not None:
            out["packet_crc_ok"] = bool(pk.crc_ok)
            out["packet_data"] = bytes_out(packet_data(pk))
    return out


def op_tx_decode(inp, req):
    if is_bert(req):
        raise Unsupported("pyM17's receiver has no BERT mode")
    return receive(list(inp["symbols"]))


def op_baseband_encode(inp, req):
    """phy.modulate: symbols upsampled and RRC filtered, sps 10 (48 kHz) or
    5 (24 kHz). Its output is in the symbols' own unit (levels -3 to +3), with
    no stated deviation, so it is reported as unit "symbol"."""
    import struct

    rate = inp.get("sample_rate", 48000)
    if rate not in (48000, 24000):
        raise Unsupported("phy.modulate has the 48 and 24 kHz filters only (sps 10 and 5)")
    syms = op_tx_encode(inp, req)["symbols"]
    y = phy.modulate(syms, sps=rate // 4800)
    with open(inp["output_file"], "wb") as f:
        f.write(struct.pack("<%df" % len(y), *[float(v) for v in y]))
    return {"sample_rate": rate, "unit": "symbol", "samples": len(y)}


SIMPLE = {
    "crc16": op_crc16,
    "callsign_encode": op_callsign_encode,
    "callsign_decode": op_callsign_decode,
    "golay24_encode": op_golay24_encode,
    "golay24_decode": op_golay24_decode,
    "conv_encode": op_conv_encode,
    "viterbi_decode": op_viterbi_decode,
    "bits_to_symbols": op_bits_to_symbols,
    "preamble": op_preamble,
    "eot": op_eot,
    "lsf_encode": op_lsf_encode,
    "lsf_decode": op_lsf_decode,
    "stream_encode": op_stream_encode,
    "stream_decode": op_stream_decode,
    "data_type_specifier": op_data_type_specifier,
    "data_type_specifier_decode": op_data_type_specifier_decode,
    "sms_encode": op_sms_encode,
    "packet_encode": op_packet_encode,
    "packet_frame_encode": op_packet_frame_encode,
    "packet_frame_decode": op_packet_frame_decode,
    "packet_decode": op_packet_decode,
}

WITH_REQ = {
    "tx_encode": op_tx_encode,
    "tx_decode": op_tx_decode,
    "baseband_encode": op_baseband_encode,
}

UNSUPPORTED = {
    "puncture": "pyM17 punctures only inside conv_encode",
    "interleave": "pyM17 interleaves only inside phy.bits_to_symbols, with randomizing and mapping",
    "deinterleave": "pyM17 deinterleaves only inside phy.symbols_to_soft",
    "randomize": "pyM17 randomizes only inside phy.bits_to_symbols",
    "derandomize": "pyM17 derandomizes only inside phy.symbols_to_soft",
    "symbols_to_bits": "pyM17 slices symbols only inside phy.symbols_to_soft, with derandomizing and deinterleaving",
    "baseband_decode": "pyM17 leaves symbol timing recovery to the caller (README)",
    "prbs9": "pyM17 has no PRBS9 generator",
    "bert_encode": "pyM17 has no PRBS9 generator",
    "bert_receive": "pyM17 has no BERT receiver",
    "bert_frame_decode": "pyM17 has no BERT frame decoder",
}


def op_bert_frame_encode(inp):
    syms = list(m17.bert_frame(in_bytes(inp, "type1")))
    return {"frame": bits_out(syms_to_bits(syms)), "symbols": syms}


SIMPLE["bert_frame_encode"] = op_bert_frame_encode


def handle(req):
    op = req.get("op")
    inp = req.get("inputs") or {}
    if op in UNSUPPORTED:
        raise Unsupported(UNSUPPORTED[op])
    if op in SIMPLE:
        return SIMPLE[op](inp)
    if op in WITH_REQ:
        return WITH_REQ[op](inp, req)
    raise Unsupported("op %s not implemented by this adapter" % op)


def main():
    if "-info" in sys.argv[1:]:
        try:
            ver = metadata.version("m17")
        except metadata.PackageNotFoundError:
            ver = "unknown"
        commit = ""
        for a in sys.argv[1:]:
            if a.startswith("-commit="):
                commit = a.split("=", 1)[1]
        if commit:
            ver += "+" + commit[:7]
        json.dump({"implementation": "github.com/M17-Project/pyM17", "version": ver}, sys.stdout)
        print()
        return
    try:
        req = json.load(sys.stdin)
    except Exception as e:
        json.dump({"error": "bad request: %s" % e}, sys.stdout)
        return
    try:
        res = {"outputs": handle(req)}
    except Unsupported as u:
        res = {"unsupported": str(u)}
    except Exception as e:
        res = {"error": "%s: %s" % (type(e).__name__, e)}
    json.dump(res, sys.stdout)
    print()


if __name__ == "__main__":
    main()
