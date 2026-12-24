---
name: lodecut-vision
description: "Reduce visual token use during screenshot, UI or scene QA using local image previews and detail crops; preserve the original."
---

For broad composition, layout or scene checks, inspect a small preview first instead of a full-resolution image. Do not resize a source in place, alter user deliverables or use a preview for exact pixel alignment, OCR, fine texture, click coordinates or final visual acceptance.

Use the installed Lodecut executable (Windows Claude: `$HOME/.claude/lodecut-output/lodecut.exe`; native Unix: `~/.claude/lodecut-output/lodecut`; other profiles use their existing Lodecut executable).

- `vision info IMAGE` reports dimensions and an approximate Claude visual-token comparison, without a model call.
- `vision preview IMAGE NEW.png 1280` writes a proportional overview, with the original unchanged. Skip the preview if the original is already small. Use a unique temporary output path.
- `vision crop IMAGE NEW.png X Y WIDTH HEIGHT` takes an unscaled crop in source-pixel coordinates. Use it for detail, tiny text or precise visual comparisons; read the full original when the task warrants it.
- Open only the needed preview/crop using Read. Do not open both out of habit; escalate to the original if detail is ambiguous. Never suppress new or changed visual evidence to save tokens.

PNG/JPEG input, PNG output; no provider calls; approximations are not billing. Other formats or failures use normal Read. When comparing multiple revisions, use matching framing. Preserve the original and the user's visual acceptance criteria.
