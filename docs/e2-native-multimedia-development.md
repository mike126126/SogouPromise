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
