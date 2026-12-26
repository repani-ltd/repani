// Package krypta holds every cryptographic construction Repani's code
// uses. No other package encrypts, hashes, derives a key or draws a
// random number by any other means; DESIGN.t names the exceptions, says
// which constructions are a published standard and which are our own, and
// defines each to the byte.
//
//	Derive         keys, ids, hashes and MACs           Ascon-CXOF128, standard
//	Seal, Open     encryption under a private key       Ascon-AEAD128, standard,
//	                                                    its nonce and key derived
//	                                                    our way
//	SealSIV,       encryption whose tag commits to the  OUR OWN, for
//	OpenSIV        content though the key is known      quietcasting alone
//	Trudge         a key from a passphrase              OUR OWN
//	Random, Equal  random bytes; comparison in constant time
//
// Every use names its protocol and its purpose, four lower-case ASCII
// letters or digits each, and the pair, "prea-tokn", is the customization
// string Ascon-CXOF128 runs under. So two uses of different names share
// nothing, whatever their inputs. A name of another form is a mistake in
// the program, and panics.
//
// krypta separates purposes, never the fields inside one input: a caller
// joining fields into data keeps them apart itself, by fixed lengths or
// by writing each one's length before it.
//
// krypta.js is the same in JavaScript, but for Trudge, and is held to the
// same vectors.
package krypta

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/binary"
	"errors"
	"math"

	"repani.com/krypta/internal/ascon"
)

// JS holds krypta.js at its root, so a server serves it from the package
// that owns it.
//
//go:embed krypta.js
var JS embed.FS

const (
	// KeySize is the size of every key, in bytes.
	KeySize = 16
	// Overhead is how much longer Seal's answer is than the message: a
	// nonce and a tag of 16 bytes each.
	Overhead = ascon.NonceSize + ascon.TagSize
	// SIVTagSize is the size of SealSIV's tag, all it adds.
	SIVTagSize = 12
)

// ErrOpen is the one answer to anything that does not open: another key,
// protocol or header, a byte changed, or too short to be sealed at all.
var ErrOpen = errors.New("krypta: does not open")

// The purposes krypta gives its own derivations, which Derive refuses a
// caller, and Trudge's protocol, refused likewise.
const (
	purposeNonce  = "nonc" // Seal's nonce
	purposeEncr   = "encr" // Seal's encryption key
	purposeAuth   = "auth" // SealSIV's tag
	purposeStream = "strm" // SealSIV's keystream
	protocolTrdg  = "trdg"
)

// Derive fills out with Ascon-CXOF128 over data under protocol and
// purpose: a key, an id, a hash, or a MAC when data begins with a key. A
// shorter out is the beginning of a longer one.
func Derive(protocol, purpose string, data, out []byte) {
	switch purpose {
	case purposeNonce, purposeEncr, purposeAuth, purposeStream:
		panic("krypta: purpose " + purpose + " is krypta's own")
	}
	if protocol == protocolTrdg {
		panic("krypta: protocol " + protocol + " is krypta's own")
	}
	under(protocol, purpose).XOF(data, out)
}

// Seal encrypts message under key and binds header to it, with
// Ascon-AEAD128. The header travels beside the answer, in the clear; Open
// needs the same one. Equal protocol, key, header and message give an
// equal answer, which is all an observer learns: a caller that must hide
// a repetition puts something new in the header, a time or a count.
func Seal(protocol string, key [KeySize]byte, header, message []byte) []byte {
	var nonce [ascon.NonceSize]byte
	under(protocol, purposeNonce).XOF(framed(key, header, message), nonce[:])
	encr := encryptionKey(protocol, key)
	out := make([]byte, 0, len(message)+Overhead)
	return ascon.Seal(append(out, nonce[:]...), &encr, &nonce, message, header)
}

// Open answers the message Seal was given, or ErrOpen.
func Open(protocol string, key [KeySize]byte, header, sealed []byte) ([]byte, error) {
	encr := encryptionKey(protocol, key)
	if len(sealed) < Overhead {
		return nil, ErrOpen
	}
	nonce := [ascon.NonceSize]byte(sealed)
	message, err := ascon.Open(&encr, &nonce, sealed[ascon.NonceSize:], header)
	if err != nil {
		return nil, ErrOpen
	}
	return message, nil
}

func encryptionKey(protocol string, key [KeySize]byte) (encr [KeySize]byte) {
	under(protocol, purposeEncr).XOF(key[:], encr[:])
	return encr
}

// SealSIV encrypts value under key and binds header to it, answering the
// encrypted value and then its tag. It is OUR OWN construction, no
// standard, and is quietcasting's: there the key may be known to everyone,
// and the tag must name one content even so, being a hash of it. With a
// private key use Seal.
func SealSIV(protocol string, key [KeySize]byte, header, value []byte) []byte {
	tag := sivTag(protocol, key, header, value)
	out := make([]byte, 0, len(value)+SIVTagSize)
	out = append(out, value...)
	sivStream(protocol, key, header, tag, out)
	return append(out, tag[:]...)
}

// OpenSIV answers the value SealSIV was given, or ErrOpen.
func OpenSIV(protocol string, key [KeySize]byte, header, sealed []byte) ([]byte, error) {
	checkLabel(protocol, purposeAuth)
	if len(sealed) < SIVTagSize {
		return nil, ErrOpen
	}
	n := len(sealed) - SIVTagSize
	tag := [SIVTagSize]byte(sealed[n:])
	value := append(make([]byte, 0, n), sealed[:n]...)
	sivStream(protocol, key, header, tag, value)
	want := sivTag(protocol, key, header, value)
	if !Equal(want[:], tag[:]) {
		clear(value)
		return nil, ErrOpen
	}
	return value, nil
}

func sivTag(protocol string, key [KeySize]byte, header, value []byte) (tag [SIVTagSize]byte) {
	under(protocol, purposeAuth).XOF(framed(key, header, value), tag[:])
	return tag
}

// sivStream XORs the keystream of header and tag into b.
func sivStream(protocol string, key [KeySize]byte, header []byte, tag [SIVTagSize]byte, b []byte) {
	stream := make([]byte, len(b))
	under(protocol, purposeStream).XOF(framed(key, header, tag[:]), stream)
	subtle.XORBytes(b, b, stream)
}

// framed is key, the header's length, header and rest: the length keeps a
// header's end from being taken for the rest's beginning.
func framed(key [KeySize]byte, header, rest []byte) []byte {
	if uint64(len(header)) > math.MaxUint32 {
		panic("krypta: header longer than 32 bits can count")
	}
	b := make([]byte, 0, KeySize+4+len(header)+len(rest))
	b = append(b, key[:]...)
	b = binary.LittleEndian.AppendUint32(b, uint32(len(header)))
	b = append(b, header...)
	return append(b, rest...)
}

// Random fills out from the operating system's generator. It never fails:
// without a generator the program ends (crypto/rand).
func Random(out []byte) {
	rand.Read(out)
}

// Equal reports whether a and b are the same bytes, in a time that tells
// nothing of where they differ. Their lengths are not hidden.
func Equal(a, b []byte) bool {
	return subtle.ConstantTimeCompare(a, b) == 1
}

// under is Ascon-CXOF128 under a protocol's purpose.
func under(protocol, purpose string) ascon.Custom {
	checkLabel(protocol, purpose)
	return ascon.Customize([]byte(protocol + "-" + purpose))
}

func checkLabel(protocol, purpose string) {
	if !four(protocol) || !four(purpose) {
		panic("krypta: label " + protocol + "-" + purpose + " is not four and four lower-case letters or digits")
	}
}

func four(s string) bool {
	if len(s) != 4 {
		return false
	}
	for i := range len(s) {
		if c := s[i]; (c < 'a' || c > 'z') && (c < '0' || c > '9') {
			return false
		}
	}
	return true
}
