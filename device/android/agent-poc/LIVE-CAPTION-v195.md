# E2 v0.19.5 live caption experiment
APK-only upgrade from 0.19.4. Agent binary/protocol remains 0.19.3-poc.
Replaces the UI-only network override with a scoped PCM tap in the synchronous
LongEngineTask.execute -> DictationProcessManager.feedExtAudio(int,Object,Map)
call. Only the active OEM Session of type Shorthand with Chinese language is
eligible. Unknown state/signatures fail closed. Audio is copied into a bounded
4-second queue (8 entries), then the validated local Butterfly API runs on a
background thread. No audio device is opened, no OEM method is replaced, and no
original recording or database is written. The shared Probe RUNNING lease
prevents concurrent SogouPromise saved-file recognition. Native OEM captions
take precedence when detected. This is a live local fallback, not a guarantee
that the original OEM networking path is disabled. No extra wakelock.
The existing OEM refreshTextView receives local results on the main looper;
the list is revealed only after successful real result delivery. Callback
status, queue overflow and power protection fail closed. A stalled native
call retains the shared lease until return/restart; no forced concurrent
destroy. Full saved-file recognition and cloud sync remain authoritative.
Device-only assumptions needing verification: active Session runtime type,
state=1, matching sessionId/changeSessionId, Chinese locale, input PCM rate,
native callback timing and UI offsets/rendering. Test short recordings in
both Wi-Fi states and then verify playback, saved transcript and cloud sync.
No raw audio or text in diagnostics.
