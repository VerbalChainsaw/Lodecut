# 1.6.3-dev.1 vision and retrieval proof

Baseline cfd09b3, public 1.6.2. Vision changes were explicitly selected, not an automatic provider interception. Tests used preserved local fixture screenshots and actual native Windows x64 and WSL Linux x64 binaries; no provider/model call.

## Vision

| Input/check | Observed result |
|---|---|
| Controlled 3840×2160 screenshot; official Claude high resolution estimate | 4,784 visual patches; standard tier 1,560. |
| Byte-identical separate files | No PNG emitted, Windows ~15 ms / WSL ~4 ms. Reference must still be in agent context before skipping another read. |
| Same decoded RGBA pixels, changed encoded metadata | No PNG emitted; explicitly identified metadata difference, not byte identity. |
| Exactly 512 changed pixels in 32×16 region | Source x120/y240; padded exact 64×48 crop at x104/y224. 4,784 → 6 estimated high-tier patches; Windows and Linux PNG SHA identical. Windows independently compared every decoded crop pixel to the source. |
| Two changed pixels in opposite corners; full-screen bounding box | Exact two-dirty-tile atlas, 520×260, 4,784 → 190 patches plus coordinate-map text. Source coordinates 0,0 256×256 and 3584,2048 256×112 mapped to atlas 0,0 and 260,0. Windows independently compared both tiles pixel-for-pixel, WSL PNG SHA identical. |
| Full-screen changes | No small misleading crop created. Suggest actual full image or overview. |
| Target budget 512 (standard or high) | Exact output 840×473, 510 patches; native Windows/WSL PNG hashes identical. Already fitting image creates no copy. |
| Separate source/reference, differing resolution, overwrite | Same-file refusal; geometry mismatch reported; existing crop protected; original SHA unchanged. |

A captured demo application screenshot 2400×1350 (JPEG) inspected locally at the 512-patch budget produced 840×472 (510 patches), before estimate 4,214: **87.9% estimated visual-patch reduction** if that preview alone is sent. Original JPEG 345,129 bytes, derived PNG 331,869 bytes: the patch reduction is not the transport-byte reduction. The demo contained non-personal sample content; neither image was sent to an external model.

RGBA comparisons operate on decoded pixels, not EXIF orientation, perceptual resemblance or hidden metadata. Exact crop/atlas omits unchanged areas only and preserves both originals. A visual regression affecting the entire image appropriately remains expensive. These fixtures are not organic session billing. [Anthropic visual geometry](https://platform.claude.com/docs/en/build-with-claude/vision).

## Retrieval

Reproduced stable 1.6.2 with an actual retained terminal output: 400 repeated build records plus a long Unicode-prefixed line with a unique diagnostic near its end. Cross-output lexical about, exact find, regex grep, and single-output about found the correct line but clipped away its matched diagnostic. The first-match fact needed a second exact-line recovery call. This was a UI/presentation problem, not hallucinated content or a lost retained original.

Candidate changes anchor excerpts at matching terms, note omitted prefix and suffix bytes and retain exact source line IDs. On both Windows and WSL the unique fact was visible in all four first responses, valid UTF-8, full recovery byte-exact. On Windows the old cross-output about response was 455 bytes plus 1,440 bytes for the necessary exact-line retrieval; new one-response 491 bytes (about 74.1% fewer response bytes for this known-fact task, excluding command/call enveloping). Old and new exact originals match their independently run producers. WSL candidate about result also 491 bytes. Partial/output-unavailable conditions are indicated separately rather than described as fully scanned. Existing complete-search response wording retained.

`go vet`, targeted unchanged About/Saved/Snapshot existing checks, and the three actual legacy Recall checks using the verified pinned optional engine passed. The first legacy attempt without that fixture failed because the engine was unavailable, not because of a product regression; it passed using the exact pinned file. No full broad suite, extra CI job or paid provider call.

## Deployment boundary

Candidate source and optional helper are distinct from stable 1.6.2. No claim of automatic interception of inline images or removal of images already sent. Existing stable native hooks are not silently replaced by this development binary. Use only the vision subcommand in the side-by-side local helper before uploading a file-backed image; use the developer candidate for explicit retrieval qualification.

Local development helper installed side-by-side on Windows and native WSL. Windows Claude and Codex optional file-backed vision skill and native WSL Codex skill now point to that explicit helper for vision only; installed file readback and final executable SHA verified. Stable managed adapters remain 1.6.2. Actual agent selection/loading requires a fresh session or skill reload; no authenticated model call or forced native interception. Only the new documented local command was invoked to prove the final installed exact crop.
