package main

import (
	"strings"
	"testing"

	"github.com/M17-Project/m17-conformance/internal/vector"
)

func TestJudgeNoWrongData(t *testing.T) {
	b := func(h string) map[string]any { return map[string]any{"hex": h, "bits": 8 * len(h) / 2} }
	v := &vector.Vector{
		DecoderExpectation: "no_wrong_data",
		Stages:             []string{"lsf", "lsf_crc_ok", "fns", "payloads", "eos"},
		Expected: map[string]any{
			"lsf":        b("aa55"),
			"lsf_crc_ok": true,
			"fns":        []any{0, 1, 2},
			"payloads":   []any{b("10"), b("20"), b("30")},
			"eos":        true,
		},
	}
	for _, c := range []struct {
		name string
		out  map[string]any
		pass bool
		msg  string
	}{
		{"complete", map[string]any{"lsf": b("aa55"), "lsf_crc_ok": true, "fns": []any{0, 1, 2},
			"payloads": []any{b("10"), b("20"), b("30")}, "eos": true}, true, "complete"},
		{"nothing", map[string]any{"lsf_crc_ok": false}, true, "not delivered: fns, payloads, lsf, eos"},
		{"late entry", map[string]any{"lsf": b("aa55"), "lsf_crc_ok": true, "fns": []any{1, 2},
			"payloads": []any{b("20"), b("30")}, "eos": true}, true, "fns+payloads 2 of 3"},
		{"gap", map[string]any{"fns": []any{0, 2}, "payloads": []any{b("10"), b("30")}}, true, "2 of 3"},
		{"repeat", map[string]any{"fns": []any{0, 1, 1}, "payloads": []any{b("10"), b("20"), b("20")}}, false, "item 2"},
		{"cleared frame", map[string]any{"fns": []any{0, 0}, "payloads": []any{b("00"), b("00")}}, false, "item 0"},
		{"out of order", map[string]any{"fns": []any{1, 0}, "payloads": []any{b("20"), b("10")}}, false, "item 1"},
		{"wrong payload", map[string]any{"fns": []any{0}, "payloads": []any{b("11")}}, false, "item 0"},
		{"lists differ", map[string]any{"fns": []any{0, 1}, "payloads": []any{b("10")}}, false, "items"},
		{"wrong lsf", map[string]any{"lsf": b("aa54")}, false, `"lsf"`},
		{"eos not sent", nil, false, ""},
	} {
		vv := v
		if c.name == "eos not sent" {
			cp := *v
			cp.Expected = map[string]any{}
			for k, x := range v.Expected {
				cp.Expected[k] = x
			}
			cp.Expected["eos"] = false
			vv = &cp
			c.out = map[string]any{"eos": true}
			c.msg = "true, but"
		}
		r := judge(vv, c.out, Result{})
		if (r.Status == Pass) != c.pass || !strings.Contains(r.Message, c.msg) {
			t.Errorf("%s: %s %q, want pass=%v and %q", c.name, r.Status, r.Message, c.pass, c.msg)
		}
	}

	// In a voice-only stream (TYPE 0x0005) a repeat of the previous item is
	// concealment (spec 2.2.0 §3.2.4, F-305); elsewhere it is wrong data.
	lsf := func(typ string) map[string]any { return b(strings.Repeat("00", 12) + typ + strings.Repeat("00", 16)) }
	for _, c := range []struct {
		name, typ string
		out       map[string]any
		pass      bool
		msg       string
	}{
		{"voice repeat", "0005", map[string]any{"fns": []any{0, 1, 1, 2}, "payloads": []any{b("10"), b("20"), b("20"), b("30")}},
			true, "complete; concealment: fns+payloads 1 repeated"},
		{"voice repeat after gap", "0005", map[string]any{"fns": []any{0, 0, 2}, "payloads": []any{b("10"), b("10"), b("30")}},
			true, "2 of 3; concealment: fns+payloads 1 repeated"},
		{"voice cleared start", "0005", map[string]any{"fns": []any{0, 0}, "payloads": []any{b("00"), b("00")}}, false, "item 0"},
		{"voice repeat of a different fn", "0005", map[string]any{"fns": []any{0, 1}, "payloads": []any{b("10"), b("10")}}, false, "item 1"},
		{"voice+data repeat", "0007", map[string]any{"fns": []any{0, 0}, "payloads": []any{b("10"), b("10")}}, false, "item 1"},
		{"data repeat", "0003", map[string]any{"fns": []any{0, 0}, "payloads": []any{b("10"), b("10")}}, false, "item 1"},
	} {
		vv := &vector.Vector{
			DecoderExpectation: "no_wrong_data",
			Stages:             []string{"lsf", "fns", "payloads"},
			Expected:           map[string]any{"lsf": lsf(c.typ), "fns": []any{0, 1, 2}, "payloads": []any{b("10"), b("20"), b("30")}},
		}
		c.out["lsf"] = lsf(c.typ)
		r := judge(vv, c.out, Result{})
		if (r.Status == Pass) != c.pass || !strings.Contains(r.Message, c.msg) {
			t.Errorf("%s: %s %q, want pass=%v and %q", c.name, r.Status, r.Message, c.pass, c.msg)
		}
	}

	// A packet transmission expects no stream frames and says so.
	pk := &vector.Vector{
		DecoderExpectation: "no_wrong_data",
		Stages:             []string{"packet_data", "fns", "payloads"},
		Expected:           map[string]any{"packet_data": b("01"), "fns": []any{}, "payloads": []any{}},
	}
	if r := judge(pk, map[string]any{"fns": []any{0}, "payloads": []any{b("00")}}, Result{}); r.Status != Fail {
		t.Errorf("stream frame from a packet transmission: %s %q", r.Status, r.Message)
	}
	if r := judge(pk, map[string]any{"packet_data": b("01")}, Result{}); r.Status != Pass || r.Message != "no wrong data; complete" {
		t.Errorf("packet only: %s %q", r.Status, r.Message)
	}
	// Likewise a stream expects no packet.
	st := &vector.Vector{
		DecoderExpectation: "no_wrong_data",
		Stages:             []string{"eos", "packet_complete"},
		Expected:           map[string]any{"eos": true, "packet_complete": false},
	}
	if r := judge(st, map[string]any{"eos": true, "packet_complete": true}, Result{}); r.Status != Fail {
		t.Errorf("packet from a stream: %s %q", r.Status, r.Message)
	}
	if r := judge(st, map[string]any{"eos": true}, Result{}); r.Message != "no wrong data; complete" {
		t.Errorf("stream only: %s %q", r.Status, r.Message)
	}
}
