# E1 UI 2.0 — native component development branch

Status: **native entry integration and local candidate builder implemented; not an installable device release**. The original installer, manifest, delta recipes, recording engines, agent and main branch remain unchanged.

## Native integration contract

Use the verified user-owned original executable and the existing delta builder. Do not distribute OEM QML, the original executable, or a rebuilt executable in the public repository. Do not disable slot-size, source hash, compressed-block hash, final executable hash or recovery checks. The exact OEM hash currently accepted by the builder is d21daad748015a655560fa13779e8d70442ba80c0b5b37f8c0d6b824ce332800.

The new standalone QML components import QtQuick 2.9. Desktop.qml exposes:
- recordState (0 recording, 1 paused, 2 idle), durationText, clockText, modeText, dbText, level (normalized 0–1), angle, directionAvailable, statusComponent: bind to actual OEM values. Preserve OEM mode-specific radar (including 180°) behavior during integration.
- appendLevel(v): call from the existing measured amplitude stream at a bounded rate, not an additional microphone session. This is a rolling amplitude waveform, not FFT. If no measured standby stream is available, keep the static grey idle illustration. No simulated recorded audio.
- confirmMark(): call only on a successful native Mark event, using the original persistence logic. The visual marker is not a replacement for the saved mark.
- transcriptText / transcriptStatus: bind to the existing real-time transcription pipeline. Do not generate simulated words in production.
- openNativePage(key): route to verified original/native or project pages and preserve stack arguments. On return, preserve the launcher offset.
- showPower(): intercept the native long-press prompt only after checking the original signal. powerRequested("shutdown"|"reboot") requests the OEM save/close sequence; host MUST reject action while recording/saving if it cannot establish successful save. No shell power command is supplied by this component. No action from the UI alone.
- closePower(): dismiss the power UI; must not invoke shutdown.

### Route inventory (21 launcher keys)
Existing targets to verify against rebuilt QML before wiring (filenames in current patch manifest):
- files: MyRecordsPage / existing file list route
- mode: SettingModePage
- noise: SettingNoisePage
- recordSettings: RecordSettingPage
- memo: MemoPage
- wifi: WifiPage
- bluetooth: BtSettingPage
- binding, sync, queue, history, server: existing MultiterminalSync / CloudPanel routes and actions; verify correct mode and navigation, avoid automatic historical upload
- general: GeneralSettingPage
- storage: LocalStorage
- brightness: BrightnessSetting
- sound: SpeakerSettingsPage (verify exact intended OEM sound settings)
- date: DandTSetting
- about: new two-entry page; aboutDevice -> AboutThisPage; aboutProject -> AboutUsPage
- music, translate, internal: local placeholder pages only

Before removing the old device-settings route, inventory the actual native submenu entries; ensure no existing setting is orphaned. Do not expose unsupported standalone functions.

## Device integration gate

1. Reconstruct existing QML locally using the exact original, with the current manifest checks. Inspect OEM event names, stack routes and recording/Mark/power signals. No guessed native calls.
2. Integrate components through the existing runtime component loader and installer manifests. Generate and verify new delta hashes and compressed slots. Keep originals and rollback.
3. Run Qt Quick tests with a matching runtime. The development container does not provide a working QML runner; these components are not yet runtime-tested. Verify actual 320×320 geometry, typography, icons and input performance.
4. Run existing installer tests and new gesture tests. Build a branch-only candidate, not a public release.
5. On real E1: confirm idle/record/pause/resume/stop, actual file and Mark persistence, 180/360° direction visualization, MP3/WAV behavior, offline and cloud sync, 21 routes, native power safety, recovery. Check no added audio capture, no recording drops or UI lockup, and check CPU/memory.
6. Only after acceptance consider merge/release. No changes to agent/server/recorded data are required for this visual redesign.

## Local candidate build (developer-only)

The uploaded OEM was verified on the development host: 8,540,880 bytes, AArch64, exact original hash. The isolated two-resource replacement test retained the 494-resource tree and 492 unchanged resources. Home uses an uncompressed 1,069-byte slot (1,068 bytes used); power uses a compressed 818-byte slot (525 bytes used). This is not a complete stable-baseline build or device-runtime test.

```sh
python3 device/ui/v2/build_candidate.py --oem "$HOME/Downloads/SogouE1.original" --output-dir "$HOME/Downloads/e1-ui-v2-candidate"
```

The builder first reconstructs the exact existing release from its checked recipes, then changes only the two previously unmodified slots, verifies every other resource, and emits a private binary and build-receipt.json. Keep all reconstructed binaries private. The receipt is suitable for reporting the actual final digest. The normal installer intentionally does not accept this developer candidate; no manual ADB push or boot override is authorized by this build.

The power menu is deliberately conservative while recording: the user must stop and wait for the existing native save event, then select shutdown/reboot. A missing or inaccessible native power method fails closed. Native 180-degree and music-mode rendering, exact timer and real preview behavior, and Qt 5.9-era QML compatibility remain to be verified on target.
