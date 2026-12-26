package krypta

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// hexBytes is bytes written as hex in the vectors.
type hexBytes []byte

func (h *hexBytes) UnmarshalText(b []byte) error {
	d, err := hex.DecodeString(string(b))
	*h = d
	return err
}

type sealVector struct {
	Protocol                     string
	Key, Header, Message, Sealed hexBytes
}

// vectors is testdata/krypta.json, made by testdata/reference.py on the
// Ascon designers' own implementation, never by this package.
type vectors struct {
	Derive []struct {
		Protocol, Purpose string
		Data, Out         hexBytes
	}
	Seal, SIV []sealVector
	Trudge    []struct {
		Bits, Steps           int
		Salt, Passphrase, Out hexBytes
	}
}

func load(t *testing.T) vectors {
	t.Helper()
	b, err := os.ReadFile("testdata/krypta.json")
	if err != nil {
		t.Fatal(err)
	}
	var v vectors
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Derive) != 208 || len(v.Seal) != 195 || len(v.SIV) != 195 || len(v.Trudge) != 3 {
		t.Fatalf("%d, %d, %d and %d vectors, want 208, 195, 195 and 3", len(v.Derive), len(v.Seal), len(v.SIV), len(v.Trudge))
	}
	return v
}

func TestDerive(t *testing.T) {
	for i, v := range load(t).Derive {
		out := make([]byte, len(v.Out))
		Derive(v.Protocol, v.Purpose, v.Data, out)
		if !bytes.Equal(out, v.Out) {
			t.Fatalf("vector %d: %x, want %x", i, out, v.Out)
		}
	}
}

// construction is Seal and Open, or SealSIV and OpenSIV: what holds of
// one's vectors, refusals and limits holds of the other's.
type construction struct {
	name     string
	seal     func(string, [KeySize]byte, []byte, []byte) []byte
	open     func(string, [KeySize]byte, []byte, []byte) ([]byte, error)
	overhead int
	vectors  func(vectors) []sealVector
}

var constructions = []construction{
	{"Seal", Seal, Open, Overhead, func(v vectors) []sealVector { return v.Seal }},
	{"SealSIV", SealSIV, OpenSIV, SIVTagSize, func(v vectors) []sealVector { return v.SIV }},
}

func TestSeals(t *testing.T) {
	for _, c := range constructions {
		for i, v := range c.vectors(load(t)) {
			key := [KeySize]byte(v.Key)
			sealed := c.seal(v.Protocol, key, v.Header, v.Message)
			if !bytes.Equal(sealed, v.Sealed) {
				t.Fatalf("%s vector %d: %x, want %x", c.name, i, sealed, v.Sealed)
			}
			if len(sealed) != len(v.Message)+c.overhead {
				t.Fatalf("%s vector %d adds %d bytes, want %d", c.name, i, len(sealed)-len(v.Message), c.overhead)
			}
			message, err := c.open(v.Protocol, key, v.Header, sealed)
			if err != nil || !bytes.Equal(message, v.Message) {
				t.Fatalf("%s vector %d opens to %x, %v", c.name, i, message, err)
			}
		}
	}
}

// TestRefusals changes each thing a seal binds, one at a time, down to
// every bit of a sealed message, and every one is refused.
func TestRefusals(t *testing.T) {
	for _, c := range constructions {
		key := [KeySize]byte{1, 2, 3}
		header, message := []byte("header"), []byte("a message of more than sixteen bytes")
		sealed := c.seal("test", key, header, message)
		kept := bytes.Clone(sealed)
		refused := func(what, protocol string, key [KeySize]byte, header, sealed []byte) {
			t.Helper()
			if m, err := c.open(protocol, key, header, sealed); err != ErrOpen || m != nil {
				t.Errorf("%s: %s opens to %q, %v", c.name, what, m, err)
			}
		}
		refused("another protocol", "tes2", key, header, sealed)
		refused("another key", "test", [KeySize]byte{1, 2, 4}, header, sealed)
		refused("another header", "test", key, []byte("Header"), sealed)
		refused("no header", "test", key, nil, sealed)
		for bit := range len(sealed) * 8 {
			sealed[bit/8] ^= 1 << (bit % 8)
			refused("a changed bit", "test", key, header, sealed)
			sealed[bit/8] ^= 1 << (bit % 8)
		}
		for n := range sealed {
			refused("a cut message", "test", key, header, sealed[:n])
		}
		refused("a longer message", "test", key, header, append(bytes.Clone(sealed), 0))
		if !bytes.Equal(sealed, kept) {
			t.Errorf("%s: opening changed what it was given", c.name)
		}
	}
}

// TestFraming: a byte moved from the header to the message is another
// seal, nonce or tag included. Joined without the header's length the two
// would share a nonce under one key.
func TestFraming(t *testing.T) {
	for _, c := range constructions {
		a := c.seal("test", [KeySize]byte{}, []byte("ab"), []byte("c"))
		b := c.seal("test", [KeySize]byte{}, []byte("a"), []byte("bc"))
		if c.name == "Seal" && bytes.Equal(a[:16], b[:16]) {
			t.Error("Seal: one nonce for two messages")
		}
		if c.name == "SealSIV" && bytes.Equal(a[len(a)-SIVTagSize:], b[len(b)-SIVTagSize:]) {
			t.Error("SealSIV: one tag for two values")
		}
	}
}

func panics(f func()) (did bool) {
	defer func() { did = recover() != nil }()
	f()
	return false
}

func TestLabels(t *testing.T) {
	var key [KeySize]byte
	for _, name := range []string{"", "abc", "abcde", "Abcd", "ab-d", "ab d", "αβ", "abc\x00", "abc\n"} {
		for what, f := range map[string]func(){
			"Derive's protocol": func() { Derive(name, "hash", nil, nil) },
			"Derive's purpose":  func() { Derive("test", name, nil, nil) },
			"Seal":              func() { Seal(name, key, nil, nil) },
			"Open":              func() { Open(name, key, nil, nil) },
			"SealSIV":           func() { SealSIV(name, key, nil, nil) },
			"OpenSIV":           func() { OpenSIV(name, key, nil, nil) },
		} {
			if !panics(f) {
				t.Errorf("%s took %q", what, name)
			}
		}
	}
	for _, own := range []string{"nonc", "encr", "auth", "strm"} {
		if !panics(func() { Derive("test", own, nil, nil) }) {
			t.Errorf("Derive took krypta's own purpose %s", own)
		}
	}
	if !panics(func() { Derive("trdg", "hash", nil, nil) }) {
		t.Error("Derive took Trudge's protocol")
	}
}

func TestEqualAndRandom(t *testing.T) {
	if !Equal([]byte("ab"), []byte("ab")) || Equal([]byte("ab"), []byte("ac")) || Equal([]byte("ab"), []byte("a")) || !Equal(nil, []byte{}) {
		t.Error("Equal is wrong")
	}
	a, b := make([]byte, 32), make([]byte, 32)
	Random(a)
	Random(b)
	if bytes.Equal(a, b) || bytes.Equal(a, make([]byte, 32)) {
		t.Error("Random repeats itself")
	}
}

func TestTrudge(t *testing.T) {
	for i, v := range load(t).Trudge {
		out := make([]byte, len(v.Out))
		trudge(v.Bits, v.Steps, v.Salt, v.Passphrase, out)
		if !bytes.Equal(out, v.Out) {
			t.Errorf("vector %d: %x, want %x", i, out, v.Out)
		}
	}
	a, b := make([]byte, 16), make([]byte, 16)
	trudge(10, 1024, []byte("AB"), []byte("CD"), a)
	trudge(10, 1024, []byte("ABC"), []byte("D"), b)
	if bytes.Equal(a, b) {
		t.Error("a byte moved from passphrase to salt keeps the key")
	}
}

// trudgeVector is Trudge itself, too slow for reference.py: this
// package's own answer, which a separate C program written from TRUDGE.t
// gave too (2026-12-26).
const trudgeVector = "4471dac1e15cec5f3a3312fcbbbf72a4be86bf4b3e6b915418d3005f92b4cc02"

func TestTrudgeFull(t *testing.T) {
	if testing.Short() {
		t.Skip("Trudge takes many seconds and 256 MiB")
	}
	out := make([]byte, 32)
	Trudge([]byte("W1AW"), []byte("1234 19910713 CQCQ"), out)
	if got := hex.EncodeToString(out); got != trudgeVector {
		t.Errorf("%s, want %s", got, trudgeVector)
	}
}

// TestDocument holds DESIGN.t to the code: every exported function and
// every label of krypta's own is named there.
func TestDocument(t *testing.T) {
	b, err := os.ReadFile("DESIGN.t")
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"Derive", "Seal", "Open", "SealSIV", "OpenSIV", "Trudge", "Random", "Equal", `"nonc"`, `"encr"`, `"auth"`, `"strm"`} {
		if !strings.Contains(string(b), w) {
			t.Errorf("DESIGN.t does not name %s", w)
		}
	}
}

func BenchmarkSeal(b *testing.B)   { benchSeal(b, Seal) }
func BenchmarkSIV(b *testing.B)    { benchSeal(b, SealSIV) }
func BenchmarkTrudge(b *testing.B) { benchTrudge(b) }

func benchSeal(b *testing.B, seal func(string, [KeySize]byte, []byte, []byte) []byte) {
	m := make([]byte, 65536)
	b.SetBytes(int64(len(m)))
	for b.Loop() {
		seal("test", [KeySize]byte{}, nil, m)
	}
}

func BenchmarkOpen(b *testing.B) {
	sealed := Seal("test", [KeySize]byte{}, nil, make([]byte, 65536))
	b.SetBytes(65536)
	for b.Loop() {
		if _, err := Open("test", [KeySize]byte{}, nil, sealed); err != nil {
			b.Fatal(err)
		}
	}
}

func benchTrudge(b *testing.B) {
	out := make([]byte, 32)
	for b.Loop() {
		Trudge([]byte("W1AW"), []byte("bench"), out)
	}
}
