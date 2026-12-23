"""Package a qualified native Linux x64 Core binary with executable mode."""
import argparse
import hashlib
from pathlib import Path
import tarfile

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("binary", type=Path)
parser.add_argument("sha256")
parser.add_argument("--output", type=Path, default=Path("outputs/builds"))
args = parser.parse_args()
root = Path(__file__).resolve().parent.parent
def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()
if digest(args.binary) != args.sha256.lower():
    raise SystemExit("Qualified binary digest mismatch")
header = args.binary.read_bytes()[:20]
if header[:6] != b"\x7fELF\x02\x01" or header[18:20] != b"\x3e\x00":
    raise SystemExit("Expected Linux x86-64 ELF binary")
args.output.mkdir(parents=True, exist_ok=True)
archive = args.output / "Lodecut-v1.5.0-core-linux-x64.tar.gz"
names = ["LICENSE", "README.md", "THIRD_PARTY.md", "docs/INDEX.md",
         "docs/INSTALLATION.md", "docs/FEATURES.md", "docs/RUNBOOK.md",
         "docs/EVIDENCE.md", "docs/RESEARCH.md", "docs/RELEASE-1.5.0.md",
         "notices/GO-LICENSE", "notices/GO-PATENTS"]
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
sidecar.write_text(f"{digest(archive)}  {archive.name}\n", encoding="ascii")
print(sidecar.read_text(), end="")
