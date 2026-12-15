# E2 v0.19.6: live caption hint polish
APK-only upgrade from 0.19.5, Go Agent 0.19.3 unchanged. Keep the user-verified
PCM tap, local Butterfly calls, bounded queue, mutual exclusion, and original
caption rendering. Only add read-only UI state observation and hint text.
Replace the exact OEM network/stopped hints (resources 0x7f120608/0x7f120601
from the original VDEX) when visible on MainFragment. Do not fake connectivity,
force an engine start or override unrelated settings or modes. The original
caption window wins once it receives results; don't reveal a hidden hint.
Pause uses the existing state=3 transition when a supported session is known;
pause/resume continuity and actual OEM layout are device acceptance tests.
The UI policy has 12 host-side cases. Verify startup, silence, speech,
pause/resume, stop, normal recording, playback, and auto sync on E2.
