package krypta

import "encoding/binary"

// Trudge's parameters: 2^trudgeBits pool entries of 16 bytes, and as many
// data-dependent steps after one full sweep.
const (
	trudgeBits  = 24
	trudgeSteps = 1 << trudgeBits
)

// Trudge fills out with a key derived from a passphrase, making each
// guess cost 256 MiB of memory and many seconds of work. It is OUR OWN
// construction, no standard, for keys of low value (TRUDGE.t); where a
// high-value secret is at stake use Argon2id.
//
// It is meant to run once per machine, its answer kept under file
// permissions. The salt is a public name of whoever the key is for, never
// empty: it keeps one guess from serving against everyone.
func Trudge(salt, passphrase, out []byte) {
	trudge(trudgeBits, trudgeSteps, salt, passphrase, out)
}

// trudge is Trudge with open parameters, bits from 1 to 24, which only
// the tests vary: both are hashed into the pool, so another choice is
// another function.
func trudge(bits, steps int, salt, passphrase, out []byte) {
	entries := 1 << bits
	pool := make([]byte, entries*16)

	// Fill: one squeeze over the parameters and the inputs, each input
	// after its length.
	pre := make([]byte, 0, 13+len(salt)+len(passphrase))
	pre = append(pre, byte(bits))
	pre = binary.LittleEndian.AppendUint32(pre, uint32(steps))
	pre = binary.LittleEndian.AppendUint32(pre, uint32(len(salt)))
	pre = append(pre, salt...)
	pre = binary.LittleEndian.AppendUint32(pre, uint32(len(passphrase)))
	pre = append(pre, passphrase...)
	under(protocolTrdg, "fill").XOF(pre, pool)

	// current is a COPY of the last entry: aliasing the pool would derive
	// other keys (TRUDGE.t).
	var current [16]byte
	copy(current[:], pool[(entries-1)*16:])
	mixx := under(protocolTrdg, "mixx")
	var buf [32]byte
	mix := func(pos int) {
		entry := pool[pos*16 : pos*16+16]
		copy(buf[:16], entry)
		copy(buf[16:], current[:])
		mixx.XOF(buf[:], current[:])
		copy(entry, current[:])
	}

	// Sweep: every entry once, in order, at addresses that tell nothing.
	for i := range entries {
		mix(i)
	}
	// Walk: at addresses the state chooses, writing back what it mixes,
	// which is what makes the memory have to be held.
	for range steps {
		mix(int(uint32(current[0])<<16|uint32(current[1])<<8|uint32(current[2])) & (entries - 1))
	}
	under(protocolTrdg, "outp").XOF(current[:], out)
}
