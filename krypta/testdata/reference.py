"""reference.py makes krypta.json, the vectors krypta.go and krypta.js are held to.

It writes every construction of DESIGN.t again, from the document, on the
Ascon designers' own Python (https://github.com/meichlseder/pyascon), so
neither implementation judges itself. Run it by hand, the directory
holding their ascon.py given first:

    python3 reference.py PYASCON_DIR > krypta.json
"""
import json
import sys

sys.path.insert(0, sys.argv[1])
import ascon  # noqa: E402


def cxof(protocol, purpose, data, n):
    label = (protocol + "-" + purpose).encode()
    return bytes(ascon.ascon_hash(data, "Ascon-CXOF128", n, label))


def u32(n):
    return n.to_bytes(4, "little")


def framed(key, header, rest):
    return key + u32(len(header)) + header + rest


def seal(protocol, key, header, message):
    nonce = cxof(protocol, "nonc", framed(key, header, message), 16)
    encr = cxof(protocol, "encr", key, 16)
    return nonce + bytes(ascon.ascon_encrypt(encr, nonce, header, message, "Ascon-AEAD128"))


def seal_siv(protocol, key, header, value):
    tag = cxof(protocol, "auth", framed(key, header, value), 12)
    stream = cxof(protocol, "strm", framed(key, header, tag), len(value))
    return bytes(a ^ b for a, b in zip(value, stream)) + tag


def trudge(bits, steps, salt, passphrase, n):
    entries = 1 << bits
    pre = bytes([bits]) + u32(steps) + u32(len(salt)) + salt + u32(len(passphrase)) + passphrase
    fill = cxof("trdg", "fill", pre, entries * 16)
    pool = [fill[i * 16:i * 16 + 16] for i in range(entries)]
    current = pool[entries - 1]

    def mix(pos, current):
        pool[pos] = cxof("trdg", "mixx", pool[pos] + current, 16)
        return pool[pos]

    for i in range(entries):
        current = mix(i, current)
    for _ in range(steps):
        current = mix(int.from_bytes(current[:3], "big") % entries, current)
    return cxof("trdg", "outp", current, n)


def text(n, start=0):
    return bytes((start + i * 7) % 256 for i in range(n))


def main():
    key, other = text(16, 1), text(16, 99)
    lengths = [0, 1, 7, 8, 9, 15, 16, 17, 31, 32, 33, 238, 1000]
    out = {"derive": [], "seal": [], "siv": [], "trudge": []}
    for protocol, purpose in [("test", "hash"), ("test", "name"), ("te01", "hash"), ("0000", "9z9z")]:
        for n in lengths:
            for size in (0, 1, 16, 45):
                data = text(n)
                out["derive"].append({"protocol": protocol, "purpose": purpose, "data": data.hex(),
                                      "out": cxof(protocol, purpose, data, size).hex()})
    for name, fn in (("seal", seal), ("siv", seal_siv)):
        for protocol, k in (("test", key), ("te01", key), ("test", other)):
            for h in (0, 1, 5, 16, 43):
                for m in lengths:
                    header, message = text(h, 3), text(m, 5)
                    out[name].append({"protocol": protocol, "key": k.hex(), "header": header.hex(),
                                      "message": message.hex(), "sealed": fn(protocol, k, header, message).hex()})
    for salt, passphrase in ((b"W1AW", b"1234 19910713 CQCQ"), (b"EA5XYZ", b"1234 19910713 CQCQ"), (b"", b"")):
        out["trudge"].append({"bits": 10, "steps": 1024, "salt": salt.hex(), "passphrase": passphrase.hex(),
                              "out": trudge(10, 1024, salt, passphrase, 32).hex()})
    print("{")
    for i, (name, rows) in enumerate(out.items()):
        print(f'"{name}": [')
        print(",\n".join(json.dumps(r) for r in rows))
        print("]" + ("," if i < len(out) - 1 else ""))
    print("}")


main()
