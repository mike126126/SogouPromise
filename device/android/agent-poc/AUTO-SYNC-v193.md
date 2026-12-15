# E2 automatic synchronization preview — v0.19.3

This is a device-side candidate based on the accepted v0.19.2 single-record
cloud sync and schema-13 server. No server, PWA, E1 or OEM files are replaced.

- Install only on an already-working v0.19.2-poc E2 with a drained local ASR
  queue, confirmed binding, and verified prior cloud receipt.
- Upgrade preserves the prior binding, recording ledger, test spool and receipt.
  It does not authorize any automatic uploads.
- Explicit `enable` takes a stable catalog baseline in the OEM process, then
  enables automatic sync only for the existing binding. Do not record during
  the initial baseline. Existing history and the single-record test are excluded.
- Newly saved eligible Chinese shorthand recordings with confirmed local ASR
  are staged using the original recognition WAV and local transcript, in separate
  private per-record directories. No cloud ASR fallback.
- The queue has at most 8 pending records / 256 MiB, 128 total record identities,
  a 64 MiB per-audio limit, a 4 MiB transcript limit and 128 MiB free-space reserve.
  Capacity refusal retains original data; a verified receipt allows only private
  staging copies to be reclaimed.
- Existing recording/power guard, UID checks, binding pin, TLS transport,
  server-confirmed offsets and digest/receipt checks remain mandatory.
  Pending work uses bounded exponential backoff; retry scheduling occurs only
  when pending, on save, resume, or safe power recovery. Android deep sleep
  may defer handler work until wake.
- `disable` stops authorization and cancels active automatic network work;
  the private queue and receipts remain. Re-enable on the same binding resumes.
  A binding replacement must fail closed; queue migration is not implemented.
- No historical backfill, MP3-first policy, cloud ASR selection, deletion or
  result propagation, unlimited ledger, or speaker diarization in this preview.
  Do not treat automated tests as E2 real-device validation.

Installer: `bash install-auto-sync-test.sh install`, then
`bash install-auto-sync-test.sh enable`. Use `inspect` to read per-record states
and `disable` to stop automatic sync. Keep the recorder idle during install
and initial enable, and back up important recordings before any update.

Acceptance: retain the prior record/receipt; create two short recordings,
confirm both audio and local transcript appear exactly once in PWA; create a
third offline, reboot/reconnect and confirm it resumes; start a recording
during transfer and confirm capture remains intact, with upload deferred.
