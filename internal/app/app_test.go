package app

import (
	"testing"
)

func TestParse(t *testing.T) {
	get := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	n, e, s, x, err := parse(get(map[string]string{"from": "Ada Obi <ada@example.com>", "subject": "Hi", "body-plain": "Text"}))
	if err != nil || n != "Ada Obi" || e != "ada@example.com" || s != "Hi" || x != "Text" {
		t.Error(n, e, s, x, err)
	}
	for _, m := range []map[string]string{{"from": "nobody", "text": "x"}, {"email": "a@b.co"}, {"email": "a@b.co\r\nBcc: c@d.co", "text": "x"}} {
		if _, _, _, _, err := parse(get(m)); err == nil {
			t.Error("accepted", m)
		}
	}
}

func TestNorm(t *testing.T) {
	if norm("Re: AW: re:  Table ") != "table" || norm("Reply needed") != "reply needed" {
		t.Error(norm("Re: AW: re:  Table "))
	}
}

func TestWanted(t *testing.T) {
	if !wanted("", "x") || !wanted("urgent, broken", "It is BROKEN") || wanted("urgent", "calm") || !wanted(" , ", "x") {
		t.Error("filter")
	}
}

func TestStems(t *testing.T) {
	a := stems("Repairs and deliveries")
	if !a["repair"] || !a["deliver"] || !stems("delivery repair")["deliver"] || len(a) != 2 {
		t.Error(a)
	}
}

func TestFill(t *testing.T) {
	th := Row{"name": "Ada Obi", "subject": "Table {facts}"}
	if s := fill("Hi {name},\n\n{facts}\n\nBye {subject}", th, ""); s != "Hi Ada,\n\nBye Table {facts}" {
		t.Errorf("%q", s)
	}
}

func TestAllowed(t *testing.T) {
	a := allowed(Row{"starts": "message", "may_reply": int64(0), "may_task": int64(1), "hook": ""})
	if a["reply"] || !a["task"] || a["call"] || a["report"] {
		t.Error(a)
	}
}
