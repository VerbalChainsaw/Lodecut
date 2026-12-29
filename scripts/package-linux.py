"""Package native Linux/macOS Core binaries with executable mode."""
import argparse
import hashlib
import re
from pathlib import Path
import tarfile

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("binary", type=Path)
parser.add_argument("sha256")
parser.add_argument("--platform", choices=("linux","macos"), default="linux")
parser.add_argument("--arch", choices=("x64","arm64"), default="x64")
parser.add_argument("--output", type=Path, default=Path("outputs/builds"))
args = parser.parse_args()
root = Path(__file__).resolve().parent.parent
def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()
if digest(args.binary) != args.sha256.lower():
    raise SystemExit("Qualified binary digest mismatch")
header = args.binary.read_bytes()[:20]
if args.platform == "linux":
    machine = {"x64": b"\x3e\x00", "arm64": b"\xb7\x00"}[args.arch]
    valid = header[:6] == b"\x7fELF\x02\x01" and header[18:20] == machine
else:
    cpu = {"x64": 0x01000007, "arm64": 0x0100000c}[args.arch]
    valid = header[:4] == b"\xcf\xfa\xed\xfe" and int.from_bytes(header[4:8], "little") == cpu
if not valid:
    raise SystemExit(f"Binary does not match requested {args.platform} {args.arch}")
args.output.mkdir(parents=True, exist_ok=True)
version = (root / "src/version.txt").read_text(encoding="utf-8").strip()
if not re.fullmatch(r"\d+\.\d+\.\d+(?:-dev\.\d+)?", version):
    raise SystemExit("Invalid source version")
archive = args.output / f"Lodecut-v{version}-core-{args.platform}-{args.arch}.tar.gz"
names = ["LICENSE", "README.md", "THIRD_PARTY.md", "docs/INDEX.md",
         "docs/INSTALLATION.md", "docs/FEATURES.md", "docs/RUNBOOK.md",
         "docs/EVIDENCE.md", "docs/RESEARCH.md", "docs/RELEASE-1.6.3.md","src/version.txt","docs/evidence/root-repair-20261227.md","docs/RELEASE-1.6.3-dev.5.md","docs/evidence/retrieval-curve-dev5.md","docs/evidence/native-model-comparison-20261227.md","docs/RELEASE-1.6.3-dev.4.md","docs/evidence/standalone-targets-dev4.md","docs/evidence/native-candidate-platforms-dev4.md","docs/evidence/native-paired-deepseek-20261227.md","docs/RELEASE-1.6.3-dev.3.md", "docs/evidence/storage-compound-dev3.md", "docs/RELEASE-1.6.3-dev.2.md", "docs/evidence/focus-accuracy-dev2.md", "docs/RELEASE-1.6.3-dev.1.md", "docs/ROADMAP-SUPERIORITY-20261227.md", "docs/evidence/vision-retrieval-dev1.md", "skills/lodecut-vision/SKILL.md", "skills/lodecut-focus/SKILL.md", "docs/RELEASE-1.6.2.md", "docs/RELEASE-1.6.1.md", "docs/RELEASE-1.6.0.md", "docs/COMPLETION-20261227.md",
         "docs/DECISIONS-EVERYWHERE.md", "docs/evidence/everywhere-apps.md", "docs/evidence/portable-metrics.md", "docs/evidence/everywhere-final-hardening.md",
         "notices/GO-LICENSE", "notices/GO-PATENTS"]
release_note = f"docs/RELEASE-{version}.md"
if release_note not in names:
    names.append(release_note)
def mode(info):
    info.uid = info.gid = 0
    info.uname = info.gname = ""
    info.mode = 0o755 if info.name == "lodecut" else 0o644
    return info
with tarfile.open(archive, "w:gz") as tar:
    tar.add(args.binary, arcname="lodecut", filter=mode)
    for name in names:
        tar.add(root / name, arcname=name, filter=mode)
with tarfile.open(archive) as tar:
    assert hashlib.sha256(tar.extractfile("lodecut").read()).hexdigest() == args.sha256.lower()
sidecar = archive.with_suffix(archive.suffix + ".sha256")
# Bytes, so that Windows writes no CRLF, which breaks sha256sum -c.
sidecar.write_bytes(f"{digest(archive)}  {archive.name}\n".encode("ascii"))
print(sidecar.read_text(), end="")
