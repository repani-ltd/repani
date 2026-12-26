ASCON KNOWN-ANSWER TEST VECTORS
.rem Provenance only.

The official known-answer vectors of Ascon-AEAD128 and Ascon-CXOF128 (NIST SP
800-232), copied verbatim from the designers' reference repository:

.pre
  https://github.com/ascon/ascon-c

  LWC_AEAD_KAT_128_128.txt  crypto_aead/asconaead128/  (1089 vectors)
  LWC_CXOF_KAT_128_512.txt  crypto_cxof/asconcxof128/  (1089 vectors)
.end

kat_test.go runs each against this package, and krypta's js_test.go against
krypta.js. Never edited by hand; refreshed only by copying again.
