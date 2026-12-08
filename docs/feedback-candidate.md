# Stage C feedback candidate — 2026-12-07

- AI web setup/settings: one supported ASR model and one text-processing model
  for proofreading, summaries, chapters, quotes and tasks. `text_model` is the new
  API field. Legacy requests with identical `proofread` and `summary` still work;
  previously saved distinct models are unchanged unless explicitly saved again.
- China SiliconFlow price snapshot: recommended free ASR
  `XingChenAGI/XingChenASR-Diarize-V3.0`, recommended free text model
  `Qwen/Qwen3.5-4B`. Availability is checked against the authenticated catalog.
  Price is not a field of the model list API; other prices may be unverified,
  and the provider can change them:
  https://www.siliconflow.cn/pricing
  https://api-docs.siliconflow.cn/docs/api/models-get
  No paid model is automatically selected or substituted.
- Existing iOS home icon unchanged. Native Apple startup images for common
  portrait and landscape iPhone/iPad pixel sizes use the existing E1 device
  photo on white; no separate in-app splash. New full-bleed manifest icon
  filenames avoid reusing the old Android maskable asset. Existing OS icon
  caches may require removing/reinstalling the PWA (check unsynced local imports
  and draft backups first).
- Pairing opens the rear camera first. Native BarcodeDetector or, where
  unavailable, a bounded JPEG frame sent to the authenticated same-origin QR
  decoder; fallback is manual E1P2 text or album photo. No third-party scanning
  or saved camera frames.
- Candidate Agent 0.11.0-public-https preserves the UI11 loopback protocol,
  recording guard and queue. DNS public HTTPS uses normal certificate/hostname
  verification and embedded Mozilla CA roots, not an ignored TLS error.
  Private-IP preview retains its explicit provisioned CA.

## Updating an already installed UI11 + ClockFix E1

Download and extract the private GitHub Actions candidate artifact
(`SogouPromise-linux-candidate`). Replace the server executable with the
correct Linux architecture as before, preserving its data directory. Configure
storage before attempting device pairing and confirm the site uses a trusted
HTTPS certificate. On Mac, connect only the E1 over USB, return the recorder
to the idle screen, then run the supplied script in the extracted directory:

```sh
bash upgrade-agent.sh
```

The script verifies the candidate SHA256, E1 architecture, existing runtime
and idle state, stages the new Agent, preserves and verifies the existing
binary, and atomically replaces only `/userdata/e1-ui-preview-v11/e1-agent`.
It does not modify firmware, UI, persistent state/queue or recording files,
and does not forcibly stop/reboot the recorder. Restart normally when idle.
For multiple devices, set `E1_SERIAL` explicitly; `ADB` can override the
platform-tools path. The backup path and SHA256 are printed on success.

After reboot, set the HTTPS origin on the device, open its pairing QR then
scan from the PWA. A new device pairing / real recording upload is a live
acceptance check, not implied by automated tests. Keep the previous Agent
backup and server data until this acceptance passes.
