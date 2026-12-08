#!/usr/bin/env python3
"""Read-only release screening. Never emit matching credential contents."""
import collections
import re
import subprocess
import sys

def git(*args):
    return subprocess.check_output(["git", *args])

# High-signal secret patterns; this is a screening pass, not proof of absence.
PATTERNS = {
    "private-key": rb"-----BEGIN (?:RSA |EC |OPENSSH |DSA |ENCRYPTED )?PRIVATE KEY-----",
    "github-token": rb"\b(?:gh[pousr]_[A-Za-z0-9]{30,}|github_pat_[A-Za-z0-9_]{70,})\b",
    "aws-access-key": rb"\b(?:AKIA|ASIA)[A-Z0-9]{16}\b",
    "tencent-secret-id": rb"\bAKID[A-Za-z0-9]{28,}\b",
    "api-key": rb"\bsk-[A-Za-z0-9_-]{24,}\b",
    "jwt-like": rb"\beyJ[A-Za-z0-9_-]{12,}\.[A-Za-z0-9_-]{15,}\.[A-Za-z0-9_-]{20,}\b",
    "url-auth": rb"(?:postgres(?:ql)?|mysql|redis|https?)://[A-Za-z0-9._%+-]{2,}:[A-Za-z0-9._%+!@#$^-]{8,}@",
    "possible-secret-assignment": rb"(?i)(?:secret[_-]?key|api[_-]?key|access[_-]?key|password|token)\s*[:=]\s*[\"'][A-Za-z0-9+/=_-]{24,}[\"']",
}
PATTERNS = {key: re.compile(value) for key, value in PATTERNS.items()}
KNOWN_UNCLEARED_BLOBS = {
    "20e7325a043fca5821fd18b0364da5e19a74f93d": "historical-third-party-product-image",
}
sensitive_path = re.compile(r"(?i)(?:^|/)(?:\.env(?:\..+)?|SogouE1(?:\..+)?|fixed-identity\.json|fixture-config\.json|managed\.json|binding\.json)$|\.(?:key|p12|db|sqlite(?:-wal|-shm)?|wav|mp3|flac|m4a|elf|img|bin|original|patched|log|tar\.gz|zip)$")
raw_media = re.compile(r"^assets/readme/(?:IMG_|ScreenShot_|iVBOR)")
media = re.compile(r"(?i)\.(?:png|jpe?g|webp|gif|mp4|mov|avi|pdf)$")
issues = collections.Counter()
review_media = 0
blobs = 0
text_blobs = 0
paths = set()
seen = set()
def report(kind, oid, path):
    marker = (kind, oid, path)
    if marker in seen:
        return
    seen.add(marker)
    issues[kind] += 1
    # Do not expose matched contents, usernames, filenames, URLs, or credentials.
    # An administrator can look up the blob privately by SHA.
    print(f"REVIEW {kind}: object={oid[:12] or 'path-history'}")

objects = []
for line in git("rev-list", "--objects", "--all").decode("utf-8", "replace").splitlines():
    oid, _, path = line.partition(" ")
    objects.append((oid, path))
    if path:
        paths.add(path)
# Collect paths across history as well (rev-list records only one name per blob).
for line in git("log", "--all", "--format=", "--name-only", "--no-renames", "-z").split(b"\0"):
    path = line.decode("utf-8", "replace").strip()
    if path:
        paths.add(path)
for path in sorted(paths):
    if raw_media.search(path):
        issues["historical-raw-review-media"] += 1
    if sensitive_path.search(path) and not path.endswith(".env.example"):
        issues["historical-sensitive-file-path"] += 1
    if path.lower().endswith(".pem") and path != "device/agent/public_roots.pem":
        issues["historical-private-pem-path"] += 1

# A bounded one-stream traversal of every reachable blob, not just HEAD.
p = subprocess.Popen(["git", "cat-file", "--batch"], stdin=subprocess.PIPE, stdout=subprocess.PIPE)
try:
    for oid, path in objects:
        if not p.stdin or not p.stdout:
            raise RuntimeError("git cat-file unavailable")
        p.stdin.write((oid + "\n").encode())
        p.stdin.flush()
        header = p.stdout.readline().split()
        if len(header) != 3:
            raise RuntimeError("incomplete git object")
        size = int(header[2])
        data = p.stdout.read(size)
        if len(data) != size or p.stdout.read(1) != b"\n":
            raise RuntimeError("truncated git object")
        if header[1] != b"blob":
            if header[1] == b"commit":
                for kind, pattern in PATTERNS.items():
                    if pattern.search(data):
                        report("commit-" + kind, oid, "")
            continue
        blobs += 1
        if oid in KNOWN_UNCLEARED_BLOBS:
            report(KNOWN_UNCLEARED_BLOBS[oid], oid, path)
        if media.search(path):
            review_media += 1
            continue
        # Binary contents require distinct review; recognizable private keys
        # and credentials remain checked in the text/fixture corpus.
        if b"\x00" in data[:8192]:
            report("non-media-binary-review", oid, path)
            continue
        text_blobs += 1
        for kind, pattern in PATTERNS.items():
            if pattern.search(data):
                # Exact reviewed synthetic fixture only; any edit/new occurrence is screened again.
                if (kind == "possible-secret-assignment"
                        and oid == "0caf2857cbd55bc04f730b49f51b37866506194a"
                        and path == "device/agent/transport_selftest.go"):
                    continue
                report(kind, oid, path)
finally:
    if p.stdin:
        p.stdin.close()
    if p.stdout:
        p.stdout.close()
    p.wait()

print(f"Reachable objects={len(objects)}; blobs={blobs}; text={text_blobs}; media={review_media}; historical paths={len(paths)}")
for key, value in sorted(issues.items()):
    print(f"{key}: {value}")
print("Manual gates remain: media (including metadata/audio), trademark, OEM delta inserts, third-party rights, old Actions logs/artifacts, live credential rotation and device acceptance.")
if issues:
    print("BLOCKED: Findings require private verification before public visibility.")
    sys.exit(1)
print("Automated screening found no configured indicators. Manual gates still required.")
