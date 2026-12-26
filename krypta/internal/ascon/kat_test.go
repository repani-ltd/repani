package ascon

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"os"
	"strings"
	"testing"
)

// Official reference KAT files, copied verbatim from ascon/ascon-c
// (NIST SP 800-232). See testdata/SOURCE.t for provenance.
const (
	cxofKATFile = "testdata/LWC_CXOF_KAT_128_512.txt"
	aeadKATFile = "testdata/LWC_AEAD_KAT_128_128.txt"
)

// katRecord is one blank-line-delimited block of "Field = HEX" lines.
type katRecord map[string]string

// parseKAT reads the NIST LWC KAT format: records separated by blank
// lines, each record a set of "Name = value" lines where value is hex
// (possibly empty).
func parseKAT(t *testing.T, path string) []katRecord {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open KAT file %s: %v", path, err)
	}
	defer f.Close()

	var out []katRecord
	cur := katRecord{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20) // vectors run to ~1 KiB hex lines
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			if len(cur) > 0 {
				out = append(out, cur)
				cur = katRecord{}
			}
			continue
		}
		name, val, ok := strings.Cut(line, "=")
		if !ok {
			t.Fatalf("%s: malformed line %q", path, line)
		}
		cur[strings.TrimSpace(name)] = strings.TrimSpace(val)
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("scan %s: %v", path, err)
	}
	if len(cur) > 0 {
		out = append(out, cur)
	}
	return out
}

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatalf("hex decode %q: %v", s, err)
	}
	return b
}

// TestCXOF_ReferenceKAT runs every official Ascon-CXOF128 vector.
func TestCXOF_ReferenceKAT(t *testing.T) {
	vecs := parseKAT(t, cxofKATFile)
	if len(vecs) != 1089 {
		t.Fatalf("%d vectors in %s, want 1089", len(vecs), cxofKATFile)
	}
	for _, v := range vecs {
		z := mustHex(t, v["Z"])
		msg := mustHex(t, v["Msg"])
		want := mustHex(t, v["MD"])
		got := make([]byte, len(want))
		Customize(z).XOF(msg, got)
		if !bytes.Equal(got, want) {
			t.Fatalf("CXOF count=%s (zlen=%d msglen=%d):\n got  %x\n want %x",
				v["Count"], len(z), len(msg), got, want)
		}
	}
	t.Logf("verified %d Ascon-CXOF128 vectors", len(vecs))
}

// TestAEAD_ReferenceKAT runs every official Ascon-AEAD128 vector: sealed,
// opened, and refused with any one byte of ciphertext or tag changed.
func TestAEAD_ReferenceKAT(t *testing.T) {
	vecs := parseKAT(t, aeadKATFile)
	if len(vecs) != 1089 {
		t.Fatalf("%d vectors in %s, want 1089", len(vecs), aeadKATFile)
	}
	for _, v := range vecs {
		key := [KeySize]byte(mustHex(t, v["Key"]))
		nonce := [NonceSize]byte(mustHex(t, v["Nonce"]))
		pt, ad, want := mustHex(t, v["PT"]), mustHex(t, v["AD"]), mustHex(t, v["CT"])
		got := Seal(nil, &key, &nonce, pt, ad)
		if !bytes.Equal(got, want) {
			t.Fatalf("Seal count=%s:\n got  %x\n want %x", v["Count"], got, want)
		}
		opened, err := Open(&key, &nonce, got, ad)
		if err != nil || !bytes.Equal(opened, pt) {
			t.Fatalf("Open count=%s: %x, %v", v["Count"], opened, err)
		}
		for i := range got {
			got[i] ^= 0x40
			if p, err := Open(&key, &nonce, got, ad); err != ErrOpen || p != nil {
				t.Fatalf("Open count=%s with byte %d changed: %x, %v", v["Count"], i, p, err)
			}
			got[i] ^= 0x40
		}
	}
}

func TestLimits(t *testing.T) {
	var key [KeySize]byte
	var nonce [NonceSize]byte
	if _, err := Open(&key, &nonce, make([]byte, TagSize-1), nil); err != ErrOpen {
		t.Errorf("a ciphertext shorter than a tag: %v", err)
	}
	Customize(make([]byte, MaxCustom))
	defer func() {
		if recover() == nil {
			t.Error("a customization string of 257 bytes was taken")
		}
	}()
	Customize(make([]byte, MaxCustom+1))
}
