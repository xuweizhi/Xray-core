package vless

import (
	"bytes"
	"crypto/tls"
	"testing"
)

func TestReadBuffers(t *testing.T) {
	type conn struct {
		input    bytes.Reader
		rawInput bytes.Buffer
	}
	c := new(conn)
	i, r, ok := ReadBuffers(c)
	if !ok || i != &c.input || r != &c.rawInput {
		t.Fatal("incorrect connection buffers")
	}
	if _, _, ok := ReadBuffers(new(tls.Conn)); !ok {
		t.Fatal("unsupported TLS connection")
	}
	for _, c := range []any{nil, (*conn)(nil), new(int), &struct {
		input    string
		rawInput bytes.Buffer
	}{}} {
		if _, _, ok := ReadBuffers(c); ok {
			t.Fatalf("accepted unexpected layout %T", c)
		}
	}
}
