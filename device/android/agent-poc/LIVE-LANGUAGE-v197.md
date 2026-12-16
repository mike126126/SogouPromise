# E2 v0.19.7 language recovery preview
APK only; existing Agent v0.19.3 unchanged. v0.19.6 latches failure and worker
state for a session ID and accepts any zh prefix (including Cantonese).
New generation on observed source-language changes, before active() gating.
Each generation has its own state and callbacks; previous native worker must
release the existing exclusive lease before a new one starts. No changes to
PCM acquisition, recording files, saved-file ASR or cloud sync. No promise of
gap-free text across switches: only existing recording audio is authoritative.
Observe OEM switchLanguage and task PCM, plus changes to the session language
field. No automatic infinite restart after a genuine native failure.
Only exact Mandarin aliases are enabled. Seller E2 guard lists zh/en/ja/ko/fr/
ru/de/es/th local packs; no Cantonese entry. Inventory actual installed .awb
paths on install/inspect; do not assume other models or feed Cantonese into
Mandarin. Non-Mandarin saved-file recognition and mixed-language persistence
are not implemented here. Real device test: Mandarin -> Cantonese -> Mandarin
with Wi-Fi off in a single recording, verify audio, captions, cleanup and sync.
