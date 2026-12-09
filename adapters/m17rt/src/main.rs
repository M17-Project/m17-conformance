//! m17-conformance adapter for m17rt's `m17core` crate
//! (https://github.com/thombles/m17rt).
//!
//! Protocol (README.md, "Writing an adapter"): the harness starts this
//! program once per vector, writes one JSON request to stdin and reads one
//! JSON response from stdout.
//!
//! ```text
//! request:  {"protocol": 1, "id": "...", "op": "...", "mode": "...", "inputs": {...}}
//! response: {"outputs": {...}} or {"unsupported": "reason"} or {"error": "message"}
//! ```
//!
//! With `-info` it prints `{"implementation": "...", "version": "..."}`.
//!
//! The adapter only calls m17core's public API, learned from the README and
//! `cargo doc` (CLAUDE.md). m17core exposes the CRC, addresses, the modem
//! (samples to frames and back) and the TNC; its coding steps are internal,
//! so Layers 2 to 4 are reached only through baseband. Ops it has no
//! function for are unsupported rather than reimplemented here.
//!
//! Baseband: `SoftDemodulator` takes i16 samples and `SoftModulator` writes
//! them, at 48 kHz (the rate of m17app's `.rrc` files). m17rt states no
//! deviation for those samples, so receive input is scaled by `-scale`
//! (i16 units per Hz) and transmit output is reported in "s16".

use std::io::Read;

use m17core::address::{decode_address, encode_address, Address, Callsign};
use m17core::crc::m17_crc;
use m17core::kiss::{KissBuffer, KissFrame, PORT_PACKET_FULL};
use m17core::modem::{
    Demodulator, ModulatorAction, Modulator, SoftDemodulator, SoftModulator,
};
use m17core::protocol::{Frame, LichCollection, LsfFrame, StreamFrame};
use m17core::tnc::SoftTnc;
use serde_json::{json, Map, Value};

const RATE: u32 = 48000;
// i16 units per Hz of deviation for receive input: the level of m17rt's own
// transmitter, 3739 s16 per symbol unit as the harness measured it on
// baseband/encode/voice, over 800 Hz per unit (spec 2.2.0 §1.2).
const DEFAULT_SCALE: f64 = 3739.0 / 800.0;

enum Fail {
    Unsupported(String),
    Error(String),
}

type Res = Result<Map<String, Value>, Fail>;

fn err<T>(s: impl Into<String>) -> Result<T, Fail> {
    Err(Fail::Error(s.into()))
}

fn unsupported<T>(s: impl Into<String>) -> Result<T, Fail> {
    Err(Fail::Unsupported(s.into()))
}

// --- vector format helpers ---------------------------------------------------

fn input<'a>(inp: &'a Value, key: &str) -> Result<&'a Value, Fail> {
    inp.get(key).ok_or_else(|| Fail::Error(format!("missing input {key}")))
}

fn bits_of(v: &Value) -> Result<Vec<u8>, Fail> {
    let hex = v["hex"].as_str().ok_or(Fail::Error("bits without hex".into()))?;
    let n = v["bits"].as_u64().ok_or(Fail::Error("bits without length".into()))? as usize;
    let raw = from_hex(hex)?;
    if raw.len() * 8 < n {
        return err("hex shorter than bits");
    }
    Ok((0..n).map(|i| raw[i / 8] >> (7 - i % 8) & 1).collect())
}

fn pack(bits: &[u8]) -> Vec<u8> {
    let mut out = vec![0u8; bits.len().div_ceil(8)];
    for (i, b) in bits.iter().enumerate() {
        out[i / 8] |= (b & 1) << (7 - i % 8);
    }
    out
}

fn in_bytes(inp: &Value, key: &str) -> Result<Vec<u8>, Fail> {
    Ok(pack(&bits_of(input(inp, key)?)?))
}

fn from_hex(s: &str) -> Result<Vec<u8>, Fail> {
    if s.len() % 2 != 0 {
        return err("odd hex length");
    }
    (0..s.len())
        .step_by(2)
        .map(|i| u8::from_str_radix(&s[i..i + 2], 16).map_err(|e| Fail::Error(e.to_string())))
        .collect()
}

fn to_hex(b: &[u8]) -> String {
    b.iter().map(|x| format!("{x:02x}")).collect()
}

fn bytes_out(b: &[u8]) -> Value {
    json!({"hex": to_hex(b), "bits": 8 * b.len()})
}

fn obj(v: Value) -> Map<String, Value> {
    match v {
        Value::Object(m) => m,
        _ => Map::new(),
    }
}

// --- Layer 1 -------------------------------------------------------------------

fn op_crc16(inp: &Value) -> Res {
    let d = in_bytes(inp, "data")?;
    Ok(obj(json!({"crc": bytes_out(&m17_crc(&d).to_be_bytes())})))
}

fn op_callsign_encode(inp: &Value) -> Res {
    let s = input(inp, "callsign")?.as_str().unwrap_or("");
    // m17core's Callsign is 9 ASCII bytes, space-filled; it cannot hold more.
    if s.len() > 9 || !s.is_ascii() {
        return Ok(obj(json!({"rejected": "m17core's Callsign holds 9 ASCII bytes"})));
    }
    let mut c = [b' '; 9];
    c[..s.len()].copy_from_slice(s.as_bytes());
    let a = encode_address(&Address::Callsign(Callsign(c)));
    Ok(obj(json!({"address": bytes_out(&a)})))
}

fn op_callsign_decode(inp: &Value) -> Res {
    let a = in_bytes(inp, "address")?;
    let mut e = [0u8; 6];
    e.copy_from_slice(&a[..6]);
    Ok(obj(match decode_address(e) {
        Address::Broadcast => json!({"category": "broadcast"}),
        Address::Invalid => json!({"category": "reserved", "m17rt_variant": "Invalid"}),
        Address::Reserved(v) => json!({"category": "extended", "m17rt_variant": "Reserved", "m17rt_value": v}),
        Address::Callsign(Callsign(c)) => {
            // Callsign is space-filled to 9 bytes (its doc); the vectors'
            // text has no trailing spaces (F-009).
            let s = String::from_utf8_lossy(&c).trim_end_matches(' ').to_string();
            json!({"category": "standard", "callsign": s})
        }
    }))
}

// --- baseband: receive -------------------------------------------------------

#[derive(Default)]
struct Rx {
    lsf: Option<[u8; 30]>,
    lsf_from_lich: Option<usize>,
    lich: Option<LichCollection>,
    stream_frames: usize,
    fns: Vec<u64>,
    payloads: Vec<Value>,
    packet_seen: bool,
    packet: Option<Vec<u8>>,
    fec_errors: Vec<u64>,
}

impl Rx {
    fn frame(&mut self, f: &Frame, errors: u8) {
        self.fec_errors.push(errors as u64);
        match f {
            Frame::Lsf(l) => {
                if self.lsf.is_none() && l.check_crc() == 0 {
                    self.lsf = Some(l.0);
                }
            }
            Frame::Stream(s) => {
                self.stream_frames += 1;
                self.fns.push(s.frame_number as u64 & 0x7FFF | if s.end_of_stream { 0x8000 } else { 0 });
                self.payloads.push(bytes_out(&s.stream_data));
                let lc = self.lich.get_or_insert_with(LichCollection::new);
                lc.set_segment(s.lich_idx, s.lich_part);
                if self.lsf.is_none() {
                    if let Some(b) = lc.try_assemble() {
                        if LsfFrame(b).check_crc() == 0 {
                            self.lsf = Some(b);
                            self.lsf_from_lich = Some(self.stream_frames - 1);
                        }
                    }
                }
            }
            Frame::Packet(_) => self.packet_seen = true,
        }
    }

    fn outputs(&self) -> Map<String, Value> {
        let mut o = Map::new();
        o.insert("lsf_crc_ok".into(), json!(self.lsf.is_some()));
        if let Some(l) = self.lsf {
            o.insert("lsf".into(), bytes_out(&l));
        }
        if let Some(n) = self.lsf_from_lich {
            o.insert("lsf_complete_frame".into(), json!(n));
        }
        if self.stream_frames > 0 {
            o.insert("fns".into(), json!(self.fns));
            o.insert("payloads".into(), json!(self.payloads));
            o.insert("eos".into(), json!(self.fns.iter().any(|f| f & 0x8000 != 0)));
        }
        if self.packet_seen || self.packet.is_some() {
            // The TNC hands the host only a whole packet, so a failed CRC
            // and a missing frame look the same from here (as go-m17).
            o.insert("packet_crc_ok".into(), json!(self.packet.is_some()));
            if let Some(p) = &self.packet {
                o.insert("packet_complete".into(), json!(true));
                o.insert("packet_data".into(), bytes_out(&p[..p.len().saturating_sub(2)]));
            }
        }
        o.insert("m17rt_fec_errors".into(), json!(self.fec_errors));
        o
    }
}

/// Reads KISS frames from the TNC; a full-mode packet frame (port 1) is the
/// 30-byte LSF followed by the packet with its type prefix and CRC
/// (`KissFrame::new_full_packet`'s doc).
fn drain_kiss(tnc: &mut SoftTnc, kb: &mut KissBuffer, rx: &mut Rx) {
    loop {
        let n = tnc.read_kiss(kb.buf_remaining());
        if n == 0 {
            break;
        }
        kb.did_write(n);
    }
    while let Some(f) = kb.next_frame() {
        if f.port() == Ok(PORT_PACKET_FULL) {
            let mut buf = [0u8; 2048];
            if let Ok(n) = f.decode_payload(&mut buf) {
                if n > 30 && rx.packet.is_none() {
                    rx.packet = Some(buf[30..n].to_vec());
                }
            }
        }
    }
}

fn op_baseband_decode(inp: &Value, req: &Value, scale: f64) -> Res {
    if is_bert(req) {
        return unsupported("m17core's demodulator has no BERT frame type");
    }
    let rate = input(inp, "sample_rate")?.as_u64().unwrap_or(0);
    if rate != RATE as u64 {
        return unsupported(format!("SoftDemodulator takes {RATE} Hz samples, not {rate}"));
    }
    if input(inp, "unit")?.as_str() != Some("hz") {
        return err("unit is not hz");
    }
    let path = input(inp, "samples_file")?.as_str().unwrap_or("");
    let b = std::fs::read(path).map_err(|e| Fail::Error(e.to_string()))?;
    let mut demod = SoftDemodulator::new();
    let mut tnc = SoftTnc::new();
    let mut kb = KissBuffer::new();
    let mut rx = Rx::default();
    let mut clipped = 0u64;
    // Then a second of silence, so frames still in the demodulator come out.
    let n = b.len() / 4;
    for i in 0..n + RATE as usize {
        let y = if i < n {
            f32::from_le_bytes([b[4 * i], b[4 * i + 1], b[4 * i + 2], b[4 * i + 3]]) as f64
        } else {
            0.0
        };
        let v = (y * scale).round();
        if !(-32768.0..=32767.0).contains(&v) {
            clipped += 1;
        }
        tnc.set_now(i as u64);
        if let Some((f, e)) = demod.demod(v.clamp(-32768.0, 32767.0) as i16) {
            rx.frame(&f, e);
            tnc.handle_frame(f);
            drain_kiss(&mut tnc, &mut kb, &mut rx);
        }
    }
    let mut o = rx.outputs();
    o.insert("m17rt_scale".into(), json!(scale));
    if clipped > 0 {
        o.insert("m17rt_clipped_samples".into(), json!(clipped));
    }
    Ok(o)
}

fn is_bert(req: &Value) -> bool {
    req["mode"].as_str() == Some("bert")
        || req["inputs"]["mode"].as_str() == Some("bert")
        || req["id"].as_str().is_some_and(|s| s.contains("/bert-") || s.ends_with("/bert"))
}

// --- baseband: transmit ------------------------------------------------------

fn op_baseband_encode(inp: &Value) -> Res {
    let mode = input(inp, "mode")?.as_str().unwrap_or("");
    let path = input(inp, "output_file")?.as_str().unwrap_or("").to_string();
    let mut tnc = SoftTnc::new();
    let mut kiss: Vec<KissFrame> = Vec::new();
    match mode {
        "bert" => return unsupported("m17core's modulator has no BERT frame type"),
        "packet" => {
            let lsf = in_bytes(inp, "lsf")?;
            let mut p = in_bytes(inp, "data")?;
            p.extend_from_slice(&m17_crc(&p).to_be_bytes());
            kiss.push(KissFrame::new_full_packet(&lsf, &p).map_err(|e| Fail::Error(format!("{e:?}")))?);
        }
        "stream" => {
            let lsf = in_bytes(inp, "lsf")?;
            kiss.push(KissFrame::new_stream_setup(&lsf).map_err(|e| Fail::Error(format!("{e:?}")))?);
            let payloads = input(inp, "payloads")?.as_array().cloned().unwrap_or_default();
            for (i, p) in payloads.iter().enumerate() {
                let data = pack(&bits_of(p)?);
                let idx = (i % 6) as u8;
                let mut part = [0u8; 5];
                part.copy_from_slice(&lsf[idx as usize * 5..idx as usize * 5 + 5]);
                let mut sd = [0u8; 16];
                sd.copy_from_slice(&data[..16]);
                let sf = StreamFrame {
                    lich_idx: idx,
                    lich_part: part,
                    frame_number: i as u16,
                    end_of_stream: i + 1 == payloads.len(),
                    stream_data: sd,
                };
                kiss.push(KissFrame::new_stream_data(&sf).map_err(|e| Fail::Error(format!("{e:?}")))?);
            }
        }
        _ => return err(format!("unknown mode {mode:?}")),
    }
    // A simulated sound card: it plays BLOCK samples per step from a buffer
    // of CAPACITY. Stream frames go to the TNC one per 40 ms of output once
    // the transmission has started, as m17core's README asks.
    const CAPACITY: usize = 9600;
    const BLOCK: usize = 480;
    let mut m = SoftModulator::new();
    let mut out: Vec<i16> = Vec::new();
    let mut pending = 0usize;
    let mut now = 0u64;
    let mut started = false;
    let mut next = 0usize;
    let mut since_frame = 0usize;
    let mut buf = vec![0i16; CAPACITY];
    let first = if mode == "stream" { 2 } else { kiss.len() };
    for k in &kiss[..first] {
        tnc.write_kiss(k.as_bytes());
    }
    next = next.max(first);
    for _ in 0..(RATE as usize * 60 / BLOCK) {
        tnc.set_now(now);
        tnc.set_data_carrier_detect(false);
        m.update_output_buffer(pending, CAPACITY, 0);
        'run: while let Some(a) = m.run() {
            match a {
                ModulatorAction::GetNextFrame => m.provide_next_frame(tnc.read_tx_frame()),
                ModulatorAction::ReadOutput => loop {
                    let room = CAPACITY - pending;
                    if room == 0 {
                        // The card's buffer is full: let it play first.
                        break 'run;
                    }
                    let n = m.read_output_samples(&mut buf[..room]);
                    if n == 0 {
                        break;
                    }
                    if started || tnc.ptt() {
                        out.extend_from_slice(&buf[..n]);
                    }
                    pending += n;
                },
                ModulatorAction::TransmissionWillEnd(n) => tnc.set_tx_end_time(n),
                ModulatorAction::SetIdle(_) => {}
            }
        }
        if tnc.ptt() {
            started = true;
        }
        let played = pending.min(BLOCK);
        pending -= played;
        now += BLOCK as u64;
        if started {
            since_frame += BLOCK;
            if next < kiss.len() && since_frame >= RATE as usize / 25 {
                tnc.write_kiss(kiss[next].as_bytes());
                next += 1;
                since_frame = 0;
            }
            if !tnc.ptt() && next == kiss.len() && pending == 0 {
                break;
            }
        }
    }
    if !started {
        return err("the TNC never keyed the transmitter");
    }
    let mut bytes = Vec::with_capacity(4 * out.len());
    for s in &out {
        bytes.extend_from_slice(&(*s as f32).to_le_bytes());
    }
    std::fs::write(&path, bytes).map_err(|e| Fail::Error(e.to_string()))?;
    Ok(obj(json!({"sample_rate": RATE, "unit": "s16", "samples": out.len()})))
}

// --- dispatch ------------------------------------------------------------------

fn handle(req: &Value, scale: f64) -> Res {
    let op = req["op"].as_str().unwrap_or("");
    let inp = &req["inputs"];
    match op {
        "crc16" => op_crc16(inp),
        "callsign_encode" => op_callsign_encode(inp),
        "callsign_decode" => op_callsign_decode(inp),
        "baseband_decode" => op_baseband_decode(inp, req, scale),
        "baseband_encode" => op_baseband_encode(inp),
        "golay24_encode" | "golay24_decode" | "conv_encode" | "puncture" | "viterbi_decode"
        | "interleave" | "deinterleave" | "randomize" | "derandomize" | "bits_to_symbols"
        | "symbols_to_bits" | "preamble" | "eot" | "lsf_encode" | "lsf_decode"
        | "stream_encode" | "stream_decode" | "packet_frame_encode" | "packet_frame_decode" => {
            unsupported("m17core's coding steps are internal to its modem")
        }
        "packet_encode" | "packet_decode" | "tx_encode" | "tx_decode" => {
            unsupported("m17core's modem works on samples, not symbols")
        }
        "data_type_specifier" | "sms_encode" => {
            unsupported("m17core has no packet type encoder for arbitrary values")
        }
        "prbs9" | "bert_encode" | "bert_receive" | "bert_frame_encode" | "bert_frame_decode" => {
            unsupported("m17core has no BERT mode")
        }
        _ => unsupported(format!("op {op} not implemented by this adapter")),
    }
}

fn main() {
    let args: Vec<String> = std::env::args().skip(1).collect();
    let mut scale = DEFAULT_SCALE;
    for (i, a) in args.iter().enumerate() {
        if a == "-scale" {
            if let Some(v) = args.get(i + 1).and_then(|s| s.parse().ok()) {
                scale = v;
            }
        }
    }
    if args.iter().any(|a| a == "-info") {
        let commit = option_env!("M17RT_COMMIT").unwrap_or("3fde2966");
        println!("{}", json!({"implementation": "github.com/thombles/m17rt", "version": format!("m17core@{commit}")}));
        return;
    }
    let mut s = String::new();
    let res = match std::io::stdin().read_to_string(&mut s) {
        Err(e) => json!({"error": format!("bad request: {e}")}),
        Ok(_) => match serde_json::from_str::<Value>(&s) {
            Err(e) => json!({"error": format!("bad request: {e}")}),
            Ok(req) => match handle(&req, scale) {
                Ok(o) => json!({"outputs": o}),
                Err(Fail::Unsupported(u)) => json!({"unsupported": u}),
                Err(Fail::Error(e)) => json!({"error": e}),
            },
        },
    };
    println!("{res}");
}
