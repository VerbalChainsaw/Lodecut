---
name: lodecut-vision
description: "Reduce visual-token use during screenshot, UI or scene QA: compare preserved screenshots, use exact delta crops/atlases or a budgeted overview, and retain originals."
---

Use the local Lodecut executable for file-backed visual evidence before calling Read or attaching an image. Do not use these commands to alter the user's deliverable. Keep an unchanged source and the previous screenshot as separate files. A host that returns an image inline has already sent it; Lodecut cannot unsend it.

- New image/layout: use `vision info IMAGE`, then `vision budget IMAGE NEW.png 512 high` or `... 512 standard` to write a proportional overview under an approximate Claude patch budget. For 1.6.2, use `vision preview IMAGE NEW.png 1280` instead. If the original already fits, read it directly.
- Repeated screenshot: `vision diff BEFORE AFTER`. If byte-identical and you still have the reference in context, report unchanged rather than sending another image. Decoded equality is weaker when metadata/orientation matters; never infer equality from filenames or similar screenshots.
- Changed screenshot: `vision diff BEFORE AFTER NEW.png 32` creates an exact crop or, for sparse scattered changes, a smaller exact changed-tile atlas with a source coordinate map. Open only the result if it suffices. For full-screen changes or no profitable crop, use a budgeted overview or original. Atlas coordinates are not click coordinates.
- Fine text, pixel alignment, OCR, exact comparison, ambiguous changes: `vision crop IMAGE NEW.png X Y WIDTH HEIGHT` or the full original. Do not use a downscaled overview to certify tiny text, exact positions, or final visual acceptance.

New `diff` and `budget` require 1.6.3-dev.1 or successor. Use the explicit approved local helper if installed; stable 1.6.2 still supports info/preview/crop. PNG/JPEG input, new PNG output only; no model/network, no overwrite, no hidden cache or automatic image suppression. Other models and billing may use different estimates.
