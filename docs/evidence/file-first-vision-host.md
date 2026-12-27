# Real file-first image capture-to-view qualification

Dev.4 installed native helper; actual desktop Electron demo navigation in an isolated profile, not a seeded mock, with an existing Playwright runner saving five full-resolution PNGs to disk and emitting only text manifests. No UI capture sent inline, no desktop focus stolen, no model/provider requests from the app. No screenshots or user-specific UI metadata are included in this repository.

Measured the actual attached-computer image-view tool output for the same current source image, parsing the transmitted PNG header and base64 payload length, and emitting each image block to the observing model. This is the actual tool boundary, not an assumption about another client's resizing, model-internal vision preprocessing or billing.

| Actual delivered view | Dimensions | Image blocks | Image bytes | Approx high-tier Claude patches |
| --- | --- | ---: | ---: | ---: |
| Ordinary full view (same source) | 2400×1350 | 1 | 1,158,642 | 4,214 |
| Budgeted current overview | 840×472 | 1 | 217,901 | 510 |
| Exact selected-region detail | 912×620 | 1 | 180,201 | 759 |
| Overview + detail | two views above | 2 | 398,102 | 1,269 |

The observer identified the unchanged room and selected catalog subtab at budget resolution. The exact detail then confirmed the model names, one precise download size and slow/fit warning; full source inspection corroborated them. The two-image route delivered 65.6% fewer image payload bytes, 69.9% fewer estimated high-tier patches, even with the extra detail. No claim about provider token accounting. Small labels that could not be read confidently from the overview require exact crops.

A real repeated capture (same UI state, not a synthetic pixel change) differed by 24 out of 3,240,000 pixels (0.000741%). The helper mapped the exact bounding box x=160 y=689 width=20 height=46 and emitted a padded 84×110 crop, actually delivered as one 7,481-byte block (12 estimated high-tier patches). The observer saw the changed-region search-control edge. Do not describe this repeat as identical. Separate byte-identical files then correctly produced no new image, and no image block was requested for the identical repeat. The previous image must actually remain available; in fresh context, send a current budgeted overview instead. A fresh independent agent context was not simulated or claimed.

No stable-hook changes, no provider calls. Source images are preserved in the user's existing audit evidence, and no images or personal paths are copied into the public project. This does not assert the installed Playwright MCP's named-capture behavior or native Codex image resizing; the direct file-first capture path bypasses that ambiguity.
