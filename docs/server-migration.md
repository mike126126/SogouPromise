# Server origin migration (E1, E2; S1 future)

Migration is not re-pairing. Stop the original server after its data has been
copied consistently; retain the database, master key, device credentials and
storage objects. Enter the destination HTTPS origin on the device. Verify the
original bearer and known local recording receipts against the destination.
Never send audio, transcripts or new enrollment requests during verification.
Keep device ID, token, record IDs, history baseline, upload progress, deletion
state, sync policy and receipts. Use a recoverable on-device transaction.
An incomplete transaction rolls back before the agent opens its queues.
A mismatch refuses migration. Do not use the normal change-server action.

E1 retains the current generation and rewrites only origin in managed.json and
the existing generation queue. Android E2 (and later S1) must retain its
binding/ledger and update all origin-derived authorization fingerprints
together. The common transaction and verification code is OEM independent.

A device can verify its retained evidence, not prove equality of all cloud-only
history or AI data with an offline source. The original server snapshot and
storage must be kept intact. Real-device validation: compare device IDs,
historical library count, completed receipts, pending offsets, baseline and
settings before/after; then record a new sample and test one offline pending
record. Do not use historical upload as a migration step.
