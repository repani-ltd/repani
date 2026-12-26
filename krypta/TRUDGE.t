TRUDGE -- A SIMPLE MEMORY-HARD KDF
.date 2026-08-25
.by Pavlos Christoforou
.rights All rights reserved © repani.com
.rem Normative specification of krypta's Trudge (krypta/trudge.go), which is OUR
.rem OWN construction. The vectors of its tiny parameters are in
.rem testdata/krypta.json, made by testdata/reference.py. Until 2026-12-26 it
.rem was a package of its own on Ascon-XOF128, trudge1; its keys changed with
.rem the move to krypta's labels, nobody having used it.

Trudge derives keys from low-entropy human input by making each guess cost real
memory and real time: fill a 256 MiB pool from one squeeze of Ascon-CXOF128,
sweep it once end to end, then trudge through it -- 2^24 slow, data-dependent
steps, overwriting the path as you walk it.

Trudge is intended where CACHING the derived key is acceptable: derive once per
machine, cache the output under file permissions, re-derive only on a new or
wiped machine (the recovery-from-memory story). A derivation is deliberately
tens of seconds to minutes -- that cost, paid by the attacker per guess, is the
entire security argument -- so per-login re-derivation is the wrong deployment,
and a caller that cannot cache wants a different tool.

# Goals, in order

.item Simplicity of implementation. The whole function re-implements from this
page in a few dozen lines against any Ascon-CXOF128. Every independent client
(Go, JS, Python, someone's homebrew logger) must derive identical keys forever;
a spec a person can hold in their head is the best defence against that ever
failing. There are no caller-facing parameters to get wrong.
.item One primitive family. Ascon end to end, like everything else in the house.
No second hash function enters the tree.
.item A decent margin, honestly stated. Trudge defends low-value keys (a QSL
registry credential, not a bank vault) against offline guessing by costing the
attacker 256 MiB per parallel guess. It has had one adversarial review and no
published cryptanalysis; where high-value secrets are at stake use Argon2id and
pay its complexity.

# The function

Trudge(salt, passphrase, outlen) -> outlen bytes.

Fixed parameters: pool of n = 2^24 entries of 16 bytes each (256 MiB); one full
sequential sweep; t = 2^24 walk steps. CXOF(L, X, len) is len bytes of
Ascon-CXOF128 (NIST SP 800-232) over X under the customization string L. u32le
is 4 bytes, little-endian; be24 reads 3 bytes big-endian. mix(pos) is the one
operation both phases share:

.pre
  mix(pos):
    current   = CXOF("trdg-mixx", pool[pos] || current, 16)
    pool[pos] = current                  the write-back

  fill:
    pre  = byte(24) || u32le(t)
           || u32le(len salt) || salt
           || u32le(len passphrase) || passphrase
    pool = CXOF("trdg-fill", pre, n*16)  one sequential squeeze

  sweep (data-independent):
    current = COPY of pool[n-1]          never an alias
    for i = 0 .. n-1:  mix(i)

  walk (data-dependent):
    repeat t times:  mix(be24(current[0:3]) mod n)

  output:
    key = CXOF("trdg-outp", current, outlen)
.end

n is a power of two, so mod n is a mask. Outputs of different lengths are
prefix-consistent (one finalizing squeeze read longer), an XOF property callers
may rely on.

# Constraints, from the adversarial review

Each of these is normative because its absence was a finding against the
ancestor design (2026-08-25 review); an implementation that drops one derives
weaker or different keys.

.item Write-back is load-bearing. Without it the pool is a pure function of the
fill stream, and an attacker checkpoints the squeeze (an Ascon state is 40
bytes) instead of holding 256 MiB: about 640 KB and modest recompute stood in
for the whole pool, a factor of about 400,000 in memory. Overwriting the walked
path makes any entry depend on the whole walk history; recomputation becomes
full replay, and the 256 MiB must actually be held.
.item Steps equal pool entries. The ancestor walked 2^20 steps over 2^24
entries; the short walk is what made the checkpoint trade cheap. t = n, scrypt's
discipline.
.item The sweep phase (added 2026-08-25, the Argon2id hybrid in its plainest
form). Its addresses are public, so a cache-timing observer learns nothing
during it, and by the time the secret-dependent walk begins every pool entry has
been mixed with walk state -- the positions the side channel can still see index
a pool the observer cannot reconstruct. It also closes a coverage gap: a random
walk of n steps leaves about 1/e of the pool untouched; the sweep guarantees
every entry is written. Sequential access makes it cheaper than a walk step, so
the total cost rises well under 2x.
.item The salt is mandatory and the encoding length-prefixed. An unsalted
derivation invites rainbow tables and one grinding pass across every user; bare
concatenation lets different (salt, passphrase) pairs collide across the
boundary. Callers derive the salt from a public identity (qsl: the callsign).
.item Current is a copy. The ancestor's current ALIASED the pool's last entry,
silently rewriting it every step; two implementations, one aliasing and one
copying, derive different keys from the same input -- fatal for a deterministic
scheme. Copy is the normative behavior.
.item Parameters live inside the preimage. The pool's size and t are absorbed
before the inputs, so any other choice, the test profile included, is a
different function by construction, never a silent variant. Once a key derived
by Trudge is in use, other parameters are another function under another name.
.item The finalizing hash is fresh. Output is squeezed under a label of its own
over current, so no walk state or pool byte is ever exposed directly, at any
output length.

# Accepted residues

Stated so they are deliberate. The walk phase's addressing is data-dependent, so
a co-resident attacker timing the cache still observes its access pattern; the
sweep blunts this (the observed positions index a pool the observer cannot
reconstruct), but trudge makes no Argon2i-grade claim -- its setting is a client
deriving its own key on its own machine. The fill is one sequential squeeze and
therefore inherently checkpointable in isolation; the write-back, not the fill,
is what carries the memory bound. And the security argument is structural
(scrypt-shaped, reviewed once), not competition-vetted.

# Cost

Honest figures from the Go code, one derivation: 256 MiB resident, 18.6 s
measured on a 2017 Intel laptop (2026-12-26). A step is six permutations, the
state after the label being kept. Scaling by single-thread speed: single-digit
seconds on current hardware, and one to three minutes on the old iron a
deployment must assume (2010-era Intel laptops, Raspberry Pi class) -- paid ONCE
per machine under the caching intention above, with re-derivation only on new or
wiped machines. Implementations SHOULD show progress across the fill, sweep, and
walk phases, because the failure mode on old hardware is a user aborting a
derivation that looks hung, and SHOULD say up front that slowness is the point.
The attacker pays the same 256 MiB and time per guess, per instance; against the
qsl input profile (a realistic 31 bits: one PIN, one date, one four-letter word)
a targeted crack runs to hundreds or thousands of dollars per victim --
garden-shed security, the deliberate choice of a registry whose safety net is
public detection, not prevention.

# Test vectors

The tiny profile, a pool of 2^10 entries and t of 1024, is for bringing an
implementation up; its parameters keep its keys apart from Trudge's. Its vectors
are testdata/krypta.json's. Trudge itself, 32 bytes, in hex:

.pre
  salt "W1AW"    pass "1234 19910713 CQCQ"
    4471dac1e15cec5f3a3312fcbbbf72a4be86bf4b3e6b915418d3005f
    92b4cc02
.end

That one is too slow for the reference to repeat. A separate C program, written
from this document and sharing no code with the Go, gave the same 32 bytes
(2026-12-26).

.width 48
.cols 2
.font sans
