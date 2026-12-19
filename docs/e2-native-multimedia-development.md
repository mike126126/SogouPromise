# E2 native multimedia restoration — development notes

Scope approved 2026-12-19. Existing E1 behavior stays unchanged.

- Native detail: remove the temporary transcript overlay only after the original sentence/paragraph/image adapter path is verified. Use the existing native recording, image and playback components, preserving the original picture indicator.
- Prior guard module provides evidence of OEM Sentence constructor, RecordDetailModel, sentence DAO and getResultSession, not proof of a safe write path for this firmware. Never ship its binary or copied OEM code. Prefer in-memory projection; if persistence is required, verify exact transaction and session/image ownership before mutation.
- OEM confirmed filenames: YYYYMMDD_HHMMSS_mmm_doc.jpg (independent document) and YYYYMMDD_HHMMSS_mmm_rec.jpg (recording attachment), alongside audio in the original date directory. Never infer document grouping or recording ownership from a date/time filename. Read OEM relationships. Preserve original relative path, bytes and filename.
- Independent document: manual Extract Text starts upload/OCR; save/return alone does not. Multi-page OEM document order, single document summary/title, original OCR retained, no templates. Three independent deletion choices.
- Recording attachment: associate with real OEM recording progress and session ID. Never synthesize missing timestamps; current ASR checkpoints provide window-level, not word-level alignment.
- Device content API uses only bound device authorization; template choice is shared with PWA. Device UI consumption and image ingestion are separate, uncompleted tasks.

## Read-only interface audit

On the connected E2 with recording stopped, run:

    python3 device/android/tools/e2-native-audit.py --saved --metadata > ~/Desktop/E2-native-audit.txt

Only share the text report; no APK, database or personal media is required. Reuses the previously extracted Research and Code ZIPs in Downloads. The API 27 VDEX 010 contains four standard DEX files; the system APK itself may be DEX-stripped. APKs are inspected locally in a temporary directory and not uploaded. The database audit requests only schema using sqlite3 -readonly. A missing schema is reported, not silently replaced by a writable query.

## OEM audit results

Firmware version 1.0.2021-01-27-1146, versionCode 15; four VDEX files inspected. Media path verified as /storage/emulated/0/YYYY.MM/MM.DD, using _doc.jpg and _rec.jpg together. The schema-only sqlite3 command was unavailable.

Native detail has RecordDetailAdapter.setData, TYPE_PIC, RecordDetailModel.getParagraph, RecordDetailFragment.markChangeGetParagraph, and fullTextParagraphs/picList. PicGroup exposes groupId/sessionId/picNums; PicInfo exposes groupId/picId/picPath/markTime. PicInfoDao.getPicListInternal and PicGroupDao.getGroupBySessionIdInternal are confirmed signatures. The precise units and sentinel semantics of markTime and page ordering still require verification; do not infer them from filenames.

Experimental native projection replaces the old ScrollView fallback in the development branch. It uses only confirmed local ASR interval data; native paragraphs and picture assembly are triggered in-memory. Editing projected sentences is disabled through the native subtitle listener. Build success does not establish real-device rendering or safety of all native callbacks; do not release this build until both photo and non-photo details have been verified. Existing true native sentences are not overwritten.

## 0.19.12 multimedia preview

- Companion audio: only current-binding, completed v192/v193 receipts, exact OEM companion paths, SHA-256 and server admission. Quick sync prefers MP3, original WAV is conditional on backup_original; a WAV primary may acquire MP3 without rewriting identity or transcript. No claim is made for unrecognized historic records. The preview's existing 64 MiB file and 128-record queue limits remain.
- Companion reconciliation runs on resume/save with at most three attempts per receipt per event; it terminates when the event's work is exhausted. Policy changes are observed on the next eligible reconciliation.
- Photo placement: server checks native marks against original filename clocks and recording duration; only a unique plausible unit is accepted. Cross-check offsets are estimates; OEM mark unit is not asserted as a firmware-wide fact. Unknown images stay in original order.
- Fusion: one combined summary from transcript, original OCR and visual descriptions, separate from retained template-specific summaries. Long-source fallback is explicitly labeled; no silent truncation. Editing the transcript marks prior fusion stale.
- Acceptance still requires the actual E2, including both quick-sync modes, interrupted uploads, legacy receipt recovery, two photos with known playback positions, native UI rendering, OCR/fusion with configured real providers, and unchanged audio/transcript hashes. Do not deploy to production without acceptance.
