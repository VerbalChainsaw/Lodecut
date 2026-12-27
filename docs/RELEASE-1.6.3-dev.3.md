# Lodecut 1.6.3-dev.3 (development candidate)

* Exact interleaved repeated lines: each original unique line is visible, repeated lines use compact ordered references, complete output is retained and validated before replacement. Compound inspection prefers this fact-preserving route before a selective excerpt.
* The Claude opportunity map separates actual raw decisions (small, machine format, source/diff, stderr, host edit, private, unclassified, already viewed, ineligible or no approved view). Historical receipts remain compatible.
* Native recovery uses immutable content-addressed gzip objects. Repeated exact content reuses the verified object, updates last-use metadata, and remains subject to retention. A corrupt regular object may be replaced only with newly verified exact producer bytes; nonregular and changed-while-opening objects fail raw. Fallback recall enforces expiry too.
* On-demand `lodecut storage` reports per-store objects, stored bytes, pending attempts and expiry. `storage --verify` additionally reads and checks native object hashes, reports corruption with a nonzero exit, and does not prune or touch payload age. Legacy SQLite objects are counted, not verified.

See [proof and limits](evidence/storage-compound-dev3.md). Stable 1.6.2 remains separate. This does not claim savings on private, incomplete, machine-facing, or failed results or on provider-billed context.
