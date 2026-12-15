# E2 v0.19.4 offline live caption UI preview

Device-side APK only. Agent protocol/binary remains v0.19.3-poc. Server unchanged.
The supplied OEM dex trace identifies MainFragment.showContentLay at 0x021f:
a false NetWorkExKt.isNetWorkAvailable result selects a branch that hides
record_text_listView. A true result still checks whether the ASR engine stopped.
LongEngineTask.init creates the engine before reading actual network availability.

The hook alters only a false result in the exact synchronous main-thread
showContentLay scope, with a caller check. It never modifies the Android
connectivity APIs, engine configuration, engine status, token or account,
recording paths, cloud queue or upload transport. Inlining or hidden stack frames
may prevent interception; a hook-installed log is not proof of a successful bypass.

Acceptance: test with Wi-Fi disabled before recording, verify changing live
captions while speaking, stop and verify playback, restore network and verify
automatic upload. Also test normal online recording and music mode.
If the gate-applied log exists but no live captions appear, investigate the
engine's actual callbacks rather than globally forcing network availability.
