# Android sync experiment — v0.19.1

This is a device-only staging test, not an enabled cloud upload feature.

- E2 bridge and agent retain the existing OEM recorder, recording guards, binding and ledger.
- The installer opts in to one new Chinese shorthand recording and waits for a fresh OEM catalog baseline. Pre-upgrade sessions are excluded. The original recording and the confirmed local ASR result must match the source and normalized digests in the existing job metadata.
- The bridge sends at most 64 MiB of original recognition WAV and 4 MiB of UTF-8 transcript through an independent abstract Unix socket. Both peers verify the expected UID. The agent receives into its own private directory and verifies both digests before publishing a single ready directory. No original file or OEM database is changed. The receiver requires an additional 128 MiB free space at admission.
- The manifest pins the recording identity, engine, device and a fingerprint of the binding. Exact retransmission is idempotent. An interrupted or corrupt transfer cannot publish a ready directory. Unpublished directories are discarded after agent restart. Published data is not removed automatically in this test.
- There is no automatic HTTP audio upload in this build. Existing pairing status requests may still contact the configured server. No cloud ASR or AI requests are made for this test recording. The staged WAV is the recognition source, not necessarily the OEM playback asset or a lossless music recording.
- The one-slot, 64 MiB staging test deliberately does not implement the production upload scheduler, history backfill, title/creation metadata, MP3-first policy, cloud-engine handoff, deletion propagation, or speaker diarization.

Next gate: implement a durable multi-record scheduler with explicit sync settings, correct source/playback metadata and bounded disk quotas; ensure binding changes cancel active network work, use a fail-closed live OEM recording/power permit, resume from verified server offsets, and do not fall back to legacy registration. Validate on a compatible test server before deploying to the existing server. Retain original audio and recording functionality regardless of network result.
