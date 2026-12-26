package ascon

import (
	"crypto/subtle"
	"encoding/binary"
	"errors"
)

// Sizes of Ascon-AEAD128, in bytes (NIST SP 800-232).
const (
	KeySize   = 16
	NonceSize = 16
	TagSize   = 16
)

// MaxCustom is the longest customization string SP 800-232 allows
// Ascon-CXOF128, 2048 bits.
const MaxCustom = 256

const (
	hashRate = 8
	aeadRate = 16

	// Ascon-CXOF128's initial value, read little-endian:
	//   [version=4, 0, (b<<4)|a=0xCC, taglen=0, rate=8, 0, 0]
	cxofIV = 0x0000080000CC0004
	// Ascon-AEAD128's:
	//   [version=1, 0, (b<<4)|a=0x8C, taglen=0x80 0x00, rate=0x10, 0, 0]
	aeadIV = 0x00001000808C0001
)

// ErrOpen is Open's one error: the ciphertext is shorter than a tag, or
// its tag does not verify.
var ErrOpen = errors.New("ascon: ciphertext does not open")

// Custom is Ascon-CXOF128 after it has absorbed a customization string:
// where every hash under that string begins. It is a value, so one is
// used any number of times.
type Custom struct{ s [5]uint64 }

// Customize absorbs the customization string z, at most MaxCustom bytes;
// it panics on more.
func Customize(z []byte) Custom {
	if len(z) > MaxCustom {
		panic("ascon: customization string longer than 256 bytes")
	}
	var c Custom
	c.s[0] = cxofIV
	p12(&c.s)
	// The string is framed by its own bit length, then absorbed as a
	// message is; after it CXOF is XOF.
	c.s[0] ^= uint64(len(z)) * 8
	p12(&c.s)
	absorb(&c.s, z)
	return c
}

// XOF hashes data under c's customization string and fills out, of any
// length. Data and out may overlap.
func (c Custom) XOF(data, out []byte) {
	s := c.s
	absorb(&s, data)
	squeeze(&s, out)
}

// absorb XORs data into the sponge at rate 8 with 10* padding, one p12
// per block, the padded tail included. No heap copy of the input, which
// may be secret, is made.
func absorb(s *[5]uint64, data []byte) {
	for len(data) >= hashRate {
		s[0] ^= binary.LittleEndian.Uint64(data[:hashRate])
		p12(s)
		data = data[hashRate:]
	}
	var buf [hashRate]byte
	copy(buf[:], data)
	buf[len(data)] = 0x01
	s[0] ^= binary.LittleEndian.Uint64(buf[:])
	p12(s)
}

// squeeze fills out from the sponge, 8 bytes per p12, permuting only
// between blocks.
func squeeze(s *[5]uint64, out []byte) {
	var buf [hashRate]byte
	for pos := 0; pos < len(out); {
		binary.LittleEndian.PutUint64(buf[:], s[0])
		pos += copy(out[pos:], buf[:])
		if pos < len(out) {
			p12(s)
		}
	}
}

// Seal encrypts and authenticates plaintext, and authenticates ad, with
// Ascon-AEAD128, and appends the ciphertext and its tag to dst. A nonce
// must never serve two different messages under one key.
func Seal(dst []byte, key *[KeySize]byte, nonce *[NonceSize]byte, plaintext, ad []byte) []byte {
	k0, k1 := load(key[:])
	s := begin(k0, k1, nonce, ad)
	for len(plaintext) >= aeadRate {
		m0, m1 := load(plaintext)
		s[0] ^= m0
		s[1] ^= m1
		dst = store(dst, s[0], s[1])
		p8(&s)
		plaintext = plaintext[aeadRate:]
	}
	m0, m1 := loadTail(plaintext)
	s[0] ^= m0
	s[1] ^= m1
	var last [aeadRate]byte
	store(last[:0], s[0], s[1])
	dst = append(dst, last[:len(plaintext)]...)
	t0, t1 := finish(&s, k0, k1)
	return store(dst, t0, t1)
}

// Open is Seal's inverse: it answers the plaintext of ciphertext, whose
// last 16 bytes are the tag, or ErrOpen and nothing else.
func Open(key *[KeySize]byte, nonce *[NonceSize]byte, ciphertext, ad []byte) ([]byte, error) {
	if len(ciphertext) < TagSize {
		return nil, ErrOpen
	}
	ct, tag := ciphertext[:len(ciphertext)-TagSize], ciphertext[len(ciphertext)-TagSize:]
	k0, k1 := load(key[:])
	s := begin(k0, k1, nonce, ad)
	pt := make([]byte, 0, len(ct))
	for len(ct) >= aeadRate {
		c0, c1 := load(ct)
		pt = store(pt, s[0]^c0, s[1]^c1)
		s[0], s[1] = c0, c1
		p8(&s)
		ct = ct[aeadRate:]
	}
	var last [aeadRate]byte
	store(last[:0], s[0], s[1])
	for i, c := range ct {
		last[i] ^= c
	}
	pt = append(pt, last[:len(ct)]...)
	m0, m1 := loadTail(last[:len(ct)])
	s[0] ^= m0
	s[1] ^= m1
	t0, t1 := finish(&s, k0, k1)
	var want [TagSize]byte
	store(want[:0], t0, t1)
	if subtle.ConstantTimeCompare(want[:], tag) != 1 {
		clear(pt)
		return nil, ErrOpen
	}
	return pt, nil
}

// begin is the state after the key, the nonce and ad.
func begin(k0, k1 uint64, nonce *[NonceSize]byte, ad []byte) [5]uint64 {
	n0, n1 := load(nonce[:])
	s := [5]uint64{aeadIV, k0, k1, n0, n1}
	p12(&s)
	s[3] ^= k0
	s[4] ^= k1
	if len(ad) > 0 {
		for len(ad) >= aeadRate {
			a0, a1 := load(ad)
			s[0] ^= a0
			s[1] ^= a1
			p8(&s)
			ad = ad[aeadRate:]
		}
		a0, a1 := loadTail(ad)
		s[0] ^= a0
		s[1] ^= a1
		p8(&s)
	}
	// The end of ad, empty or not, set apart from the message.
	s[4] ^= 1 << 63
	return s
}

// finish answers the tag.
func finish(s *[5]uint64, k0, k1 uint64) (t0, t1 uint64) {
	s[2] ^= k0
	s[3] ^= k1
	p12(s)
	return s[3] ^ k0, s[4] ^ k1
}

// load reads the first 16 bytes of b as two words.
func load(b []byte) (x0, x1 uint64) {
	return binary.LittleEndian.Uint64(b[:8]), binary.LittleEndian.Uint64(b[8:16])
}

// loadTail reads fewer than 16 bytes with their 10* padding.
func loadTail(b []byte) (x0, x1 uint64) {
	var buf [aeadRate]byte
	copy(buf[:], b)
	buf[len(b)] = 0x01
	return load(buf[:])
}

// store appends two words to b.
func store(b []byte, x0, x1 uint64) []byte {
	return binary.LittleEndian.AppendUint64(binary.LittleEndian.AppendUint64(b, x0), x1)
}
