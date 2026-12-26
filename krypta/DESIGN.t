KRYPTA -- EVERY CRYPTOGRAPHIC CONSTRUCTION, IN ONE PLACE
.date 2026-12-26
.by Pavlos Christoforou
.rights All rights reserved © repani.com
.rem The design of repani.com/krypta and, in Constructions, the normative
.rem definition of each function to the byte, from which testdata/reference.py
.rem was written. The package comment is the usage. TRUDGE.t is Trudge's own
.rem document.

Krypta (κρύπτη, a hidden vault) holds every cryptographic construction that code
under repani.com uses. No other package encrypts, hashes, derives a key or draws
a random number by any other means. So there is one thing to verify, and a
protocol's review asks only whether it uses krypta rightly.

It came of finding, on 2026-12-26, that kv encrypted with a construction of our
own, copied from a protocol that had reason for it into one that had none, and
that no review had said so. The rule since: the published standard, unless a
reason against it is written down; and what is ours is called ours, first.

# What is standard and what is ours

.fmt 16L 9L *L
^function | status | what it is
Derive | standard | Ascon-CXOF128 (NIST SP 800-232) under a label. As a MAC, with a key at the head of the data, the use is ours: known to be sound for a sponge, but NIST has not published it for Ascon
Seal, Open | standard, with a part of ours | Ascon-AEAD128 (NIST SP 800-232). Ours is where its nonce and its key come from: both are derived with Ascon-CXOF128, the nonce from the message, the pattern called a synthetic nonce
SealSIV, OpenSIV | OUR OWN | the SIV pattern built on Ascon-CXOF128. NIST specifies the hash, not this use of it. No outside review
Trudge | OUR OWN | a memory-hard function of a passphrase on Ascon-CXOF128. One review by agents, no published analysis
Random | standard | the operating system's generator
Equal | standard | comparison in constant time
.end

# Labels

Every use names a PROTOCOL and a PURPOSE, each exactly four lower-case ASCII
letters or digits. The two joined by a hyphen, nine bytes such as prea-tokn, are
the LABEL: the customization string Ascon-CXOF128 absorbs apart from its input
and framed by its own length. So two uses under different labels share nothing,
whatever their inputs.

.item ONE FORM, checked in one place that no caller can go round. The point is
uniformity: a label that drifts in style is a sign of code that has drifted. A
wrong form panics in Go and throws in JavaScript, since a label is a constant of
the program.
.item THE FORM IS ALL KRYPTA CHECKS. It holds no list of protocols: a label well
formed but misspelt is caught by its protocol's own test, which holds the code
to the closed list its document gives.
.item A LABEL SEPARATES PURPOSES, NOT FIELDS. A caller that joins fields into
one input keeps them apart itself, by fixed lengths or by writing each length
before its field.
.item KRYPTA'S OWN are the purposes "nonc", "encr", "auth" and "strm" under any
protocol, and the protocol trdg. Derive refuses them, so no caller can make the
key or the nonce that Seal uses.

# Constructions

|| joins bytes. u32 is four bytes, little-endian. CXOF(L, X, n) is n bytes of
Ascon-CXOF128 over X under the customization string L. P is the protocol and K a
key; every key is 16 bytes. HEADER may be empty and is at most 2^32 - 1 bytes.

.pre
FRAMED(K, HEADER, X) = K || u32(len HEADER) || HEADER || X
.end

## Derive

.pre
Derive(P, purpose, DATA, n) = CXOF(P-purpose, DATA, n)
.end

A key, an id or a hash; and a MAC when DATA begins with a key, which a sponge
such as this allows as it stands.

## Seal

.pre
NONCE  = CXOF(P-"nonc", FRAMED(K, HEADER, MESSAGE), 16)
ENCR   = CXOF(P-"encr", K, 16)
SEALED = NONCE || Ascon-AEAD128(ENCR, NONCE, HEADER, MESSAGE)
.end

Ascon-AEAD128's answer is the ciphertext and then its 16-byte tag, so SEALED is
32 bytes longer than MESSAGE. HEADER is its associated data. Open uses the nonce
it is given and does not derive it again: the tag alone decides.

.item WHY THE NONCE IS DERIVED. A nonce must never serve two messages under one
key. Drawn at random it rests on a good generator each time, which a small board
may lack; counted, on state that survives a restart. Derived, it repeats only
when header and message both do, and then the answer is the same bytes and says
only that. A caller for whom even that is too much puts a time or a count in the
header.
.item WHY THE HEADER'S LENGTH IS IN IT. Header ab with message c, and header a
with message bc, are the same bytes joined; without the length they would share
one nonce for two messages, the one thing that must not happen.
.item WHAT IT COSTS. Sealing reads the message twice, opening once. On one core
of a 2017 laptop 65,536 bytes seal in 0.82 ms and open in 0.19 ms.
.item HOW FAR IT GOES. SP 800-232 allows 2^54 bytes under one key. Two messages
would come to share a 128-bit nonce by chance only near 2^64 of them.

## SealSIV

.pre
TAG    = CXOF(P-"auth", FRAMED(K, HEADER, VALUE), 12)
STREAM = CXOF(P-"strm", FRAMED(K, HEADER, TAG), len VALUE)
SEALED = (VALUE XOR STREAM) || TAG
.end

OpenSIV makes STREAM from the tag it is given, recovers VALUE, makes TAG again
and answers VALUE only if the two are equal.

.item WHY IT EXISTS. quietcasting has a key known to everyone, for what is said
to everyone, and a manifest that lists each packet by its tag. There the tag
must name one content even against someone who holds the key. A hash does; the
tag of an AEAD is made to stop those who lack the key and promises nothing about
those who have it. And its packet has 12 bytes for all of this, where Seal adds
32.
.item HOW FAR IT GOES. Finding another value for a GIVEN tag takes about 2^96
tries, less the number of tags one would be glad to match. Making TWO values
that share a tag takes only about 2^48, for whoever holds the key: within reach
of a determined party. So whoever chooses a value may keep a second one with the
same tag, and a protocol must not take the tag as proof that its author has only
one.
.item NOBODY ELSE USES IT. With a private key use Seal.

## Random and Equal

Random is the operating system's generator: crypto/rand in Go, which ends the
program rather than answer without one, and crypto.getRandomValues in a browser.
Equal does not hide a difference in length.

# Go and JavaScript

krypta.go and krypta.js are one definition twice, but for Trudge, which no page
uses and which would hold 256 MiB of a page's memory.

.item GO. The Ascon code is krypta/internal/ascon, which the compiler refuses to
every package outside krypta. So the primitives cannot be reached, only the
constructions. It runs in time that does not depend on its data.
.item JAVASCRIPT. krypta.js exports the functions and nothing of Ascon. Its
arithmetic is on BigInt, whose time does depend on its data and which no page
can help: code running in the same browser could in principle measure it.
.item KEYS IN MEMORY are not wiped. Neither language promises that a wipe is the
only copy.

# How it is held

.item The official known-answer vectors of Ascon-CXOF128 and Ascon-AEAD128, 1089
of each, in Go and in Chrome; in Go each ciphertext is also refused with any one
of its bytes changed.
.item testdata/krypta.json, 601 vectors of krypta's own constructions, made not
by either implementation but by testdata/reference.py: written from this
document, on the Ascon designers' own Python. Go and Chrome are both held to it.
.item Refusals: another protocol, key or header, every bit changed, every
shorter length, and every wrong form of a label.

# The exceptions

Cryptography stays outside krypta only where someone else decides it:

.item signing requests to S3, which Amazon defines on SHA-256 (ginko's
kiban/export);
.item checking a model file against the SHA-256 its publisher gives (ginko's
hosa/model);
.item the Ed25519 signatures of a transparency log, from golang.org/x/mod
(repani-lab's qsl);
.item TLS, and signing in at someone else's identity provider.

Hashes that are not cryptographic, for a table or a checksum on a wire, are not
cryptography.

# Decided

.fmt 10L *L
^date | decision
2026-12-24 | Labels of one strict form, protocol-purpose, four and four, everywhere; a function that takes the two in place of a bare CXOF.
2026-12-26 | One package for all of it, named krypta, in the public module; Ascon internal to it; nothing outside does cryptography but the exceptions listed.
2026-12-26 | Encryption is Ascon-AEAD128. kv's own SIV goes. quietcasting keeps it, for the reason under SealSIV.
2026-12-26 | The nonce is derived, not random; the header's length is in it.
2026-12-26 | Every key is 16 bytes: Ascon's strength is 128 bits whatever the key.
2026-12-26 | krypta checks a label's form and keeps no list of protocols.
2026-12-26 | Trudge comes inside, marked as our own, and moves to labels in place, against its rule that a change is a new version: nobody had used it.
2026-12-26 | Plain Ascon-XOF128 goes: nothing is hashed without a label.
.end
