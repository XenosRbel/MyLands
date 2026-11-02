# MyLands Eight-Race Sprite Audit Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Produce and audit the original building, army, hero, and NPC-monster sprites in the 1,916-row inventory, with four active MyLands races and the remaining races deferred.

**Architecture:** Keep `docs/modernization/art-missing.csv` as the source inventory and make each requested row resolve to one exact reference path and output path. Delegate independent race/class batches to agents while one integrator owns the audit, provenance, and status updates. Generate original WebP/PNG assets at the target paths and use an audit checker plus contact sheets to keep generated, reviewed, accepted, and integrated statuses distinct. Do not add gameplay statistics or runtime entities that are absent from the MyLands pack.

**Tech Stack:** Built-in image generation, WebP/PNG, existing Node client art checks, CSV inventory and task cards in `tasks/mylands/art-batches/`.

**Production ordering:** Task 2 is complete. Remaining buildings (Task 3) and army sprites (Task 4) are independent after the race motifs and audit rows are fixed. They may run in parallel because their target paths do not overlap; the integrator serializes all shared CSV and provenance edits.

**Spec:** [2026-11-01-mylands-race-sprite-audit-design.md](../specs/2026-11-01-mylands-race-sprite-audit-design.md)

## Global Constraints

- All new art is original; do not copy or trace reference sprites.
- Use WebP or PNG for player-visible game art; do not add SVG.
- Mark generated prototypes `GENERATED_PROTOTYPE`; generation does not equal art acceptance.
- Do not change game rules, stats, economy, or names of existing MyLands reference entities.
- Preserve the exact target paths in `docs/modernization/art-missing.csv`.
- Record source, date, generator, and file hash in `docs/art/ASSET_PROVENANCE.md`.
- Keep all eight races in the inventory; generate active race-specific art only for `knights`, `elves`, `demons`, and `undead`.
- Every upgradeable building, including citadels, walls, and gates, gets visually distinct level 1, 2, and 3 art. Do not mark an active building tier `REUSED` from another tier.
- Keep construction and ruin as separate visual states.
- Resolve source and destination race IDs through the explicit alias table in the approved design; do not infer folder names from labels.

## Review Focus

- A requested inventory tuple is duplicated or missing by race, class, tier, gender, or state: fail the audit even if the row total is correct.
- A reference path or target path escapes its approved root after normalization: reject it.
- A race-specific image accidentally points to a shared path: fail the audit unless the row is one of the 28 shared hero portraits.
- A male/female hero pair loses class identity or one variant is missing: fail the hero audit.
- A decoded image has the wrong format, dimensions, or alpha expectation for its inventory row: fail asset validation.
- A generated prototype is presented as accepted or integrated without visual review: reject the status transition.
- An accepted file's SHA-256 differs from its provenance record: invalidate acceptance and require review again.

---

### Task 1: Make the requested inventory auditable — complete

**Files:**
- Modify: `docs/modernization/art-missing.csv`
- Create: `scripts/check_mylands_sprite_audit.py`
- Create: `scripts/test_mylands_sprite_audit.py`
- Modify: `client/scripts/check-raster-policy.mjs`
- Modify: `client/scripts/check-raster-policy.test.mjs`
- Modify: `client/package.json`
- Modify: `docs/modernization/ART_TASK_FOR_AGENT.md`

**Interfaces:**
- Consumes: current inventory IDs and target paths; the approved design's race, unit-class, tier, hero-gender, and NPC definitions.
- Produces: a deterministic audit command with manifest-only, partial-batch, and strict-full modes; `check:art` also scans MyLands asset files for raster-policy violations.

- [x] **Step 1: Write failing Python unit tests** for exact tuple coverage, reference mapping, level-four inheritance, hero face paths, path containment, duplicates, hero pairs, Ruinborn names, stale hashes, and decoded image properties.
- [x] **Step 1a: Write a failing raster-policy test** named `includes_mylands_asset_root` for the existing check:art policy scanner.
- [x] **Step 2: Run the Python tests** against the missing checker and confirm failure before implementation.
- [x] **Step 3: Add explicit audit fields** to all 1,916 requested rows. Resolve shared hero references from `docs/reference/mylands/heropedia/sprites/faces/`; level-four army entries retain the exact roster locator and mark their level-three visual reference as inherited.
- [x] **Step 4: Implement exact tuple validation** for buildings, race units, Ruinborn units, shared hero portraits, and advisors using the race-alias table.
- [x] **Step 5: Implement path containment checks** for exact reference files and outputs under `packs/mylands/assets/` after resolving `..` and symlinks.
- [x] **Step 6: Implement decoded image validation** with `magick identify` and hash validation for accepted audit rows.
- [x] **Step 7: Add `--manifest-only`, `--partial`, and `--strict` modes.** Strict requires all 1,916 output files, current hashes, provenance and acceptance status.
- [x] **Step 8: Extend the raster-policy scanner** to include `packs/mylands/assets/`, add the npm command, and run Python, raster-policy, and client tests.
- [x] **Step 9: Run `npm run check:mylands-art-audit -- --manifest-only`.** Result: 1,916 tuples, 2 explicit blocked HIPPY references, zero errors; all remaining files were initially missing.
- [x] **Step 10: Run `npm run check:art`.** No new raster-policy violations; legacy SVG inventory remains separate.

Task 1 verification was reported by its implementer in commit `67f8d37`: 9 Python tests, 1 focused raster-policy test, 28 client tests, and a clean `check:art` result. Integrator partial validation after the first complete art round: 1,916 tuples, 80 prototype outputs, 2 blocked references, zero errors.

### Task 2: Generate citadels and walls for all races together — complete

**Files:**
- Create: target files for central-city and fortification rows in `docs/modernization/art-missing.csv` across all eight race folders.
- Modify: `docs/modernization/art-missing.csv`
- Modify: `docs/art/ASSET_PROVENANCE.md`
- Modify: `docs/modernization/ART_BATCHES.md`
- Create: `docs/modernization/previews/contact-sheets/mylands-citadels-walls.webp`

**Interfaces:**
- Consumes: Task 1 audit IDs and exact target paths.
- Produces: 80 citadel and wall assets (the central city and fortification keys, five tier/state files each, for eight races) with original race silhouettes, valid alpha, provenance, and `GENERATED_PROTOTYPE` status.

- [x] **Step 1: Generate citadels and fortifications for all eight races in cross-race rounds.** All 80 rows now have distinct original outputs at their exact inventory paths.
- [x] **Step 2: Create one contact sheet per key/state round** with all eight races in fixed race-ID order. Adjacent review tables contain the matching audit IDs.
- [x] **Step 3: Inspect silhouette distinction, transparent edges, and 50% readability;** no outputs were rejected in this batch.
- [x] **Step 4: Record the generation IDs and SHA-256 values for all 80 files** in the audit inventory and provenance ledger.
- [x] **Step 5: Run `npm run check:mylands-art-audit -- --partial`.** Result: 1,916 tuples; 1,836 missing outputs; 2 explicitly blocked references; zero errors.
- [x] **Step 6: Run `npm run check:art`.** Asset integrity passed; zero new or disallowed raster violations.

Review sheets and all 80 row-level audit IDs are under `docs/art/reviews/T-038-core-building-round.md`. All outputs remain prototypes and are not runtime-integrated.

### Task 3: Generate remaining buildings and upgrade tiers for the four active races — in progress

**Files:**
- Create: active building outputs for `knights`, `elves`, `demons`, and `undead`; each building key has distinct tier 1, tier 2, tier 3, construction, and ruin outputs.
- Modify: `docs/modernization/art-missing.csv`
- Modify: `docs/art/ASSET_PROVENANCE.md`
- Create: contact sheets grouped by race and building family under `docs/modernization/previews/contact-sheets/`.

**Interfaces:**
- Consumes: approved race motifs and the exact building target rows from Tasks 1–2.
- Produces: 800 active building images across four races: three distinct level tiers plus construction and ruin states for each of 40 building keys. Other four races remain deferred in the inventory.

- [ ] **Step 1: Use the existing `ML-A*` atomic art cards** as the file-level work queue; filter to the requested art rows, preserve each card's assigned IDs, and finish each card independently.
- [ ] **Step 2: Generate in cross-race rounds by building key and state** for all four active races, so the same building purpose remains comparable across races. The first `Houses_t1` round is underway.
- [ ] **Step 3: Create and inspect contact sheets** for each building key and tier; verify levels 1, 2, and 3 have visibly different silhouettes or major structures, including walls and gates. Verify construction and ruin remain separate states.
- [ ] **Step 4: Update each row to `GENERATED_PROTOTYPE` only after its file exists and has provenance.**
- [ ] **Step 5: Run `npm run check:mylands-art-audit -- --partial` after each atomic card.**
- [ ] **Step 6: Run `npm run check:art` after each atomic card.**

### Task 4: Generate race armies and original Ruinborn — in progress

**Files:**
- Create: all army output files for 256 race-unit rows and 24 NPC-monster rows.
- Modify: `docs/modernization/art-missing.csv`
- Modify: `docs/art/ASSET_PROVENANCE.md`
- Create: contact sheets grouped by race, class, and level under `docs/modernization/previews/contact-sheets/`.

**Interfaces:**
- Consumes: the four active race IDs, classes `scavenger`, `melee`, `cavalry`, `flyer`, `range`, `healer`, `miner`, `mage`, four levels, and the 24 approved Ruinborn names from the design.
- Produces: 32 unit sprites for each of four playable races plus 24 Ruinborn sprites across eight classes and three levels.

Production checkpoint: eight race-specific `scavenger` level-one prototypes and eight Ruinborn class level-one prototypes are generated and recorded. Four scavenger prototypes are active; four are deferred. Their review sheets are in `docs/art/reviews/T-038-scavenger-l1.md` and `T-038-ruinborn-l1.md`.

- [ ] **Step 1: Use the existing `ML-A*` atomic art cards** as the file-level work queue for army rows, preserving class and level labels and finishing each card independently.
- [ ] **Step 1a: Generate race units in cross-race class rounds** for the four active races.
- [ ] **Step 2: Generate the 24 Ruinborn images** using the approved original names; keep them in the NPC/monster asset family and do not add combat values.
- [ ] **Step 3: Inspect each contact sheet** for silhouette, class readability, visible tier progression, and race identity at 50% scale.
- [ ] **Step 4: Record provenance for verified output files.**
- [ ] **Step 5: Set `GENERATED_PROTOTYPE` only for verified output files.**
- [ ] **Step 6: Run `npm run check:mylands-art-audit -- --partial` after each unit batch.**
- [ ] **Step 7: Run `npm run check:art` after each unit batch.**

### Task 5: Generate shared gender-paired heroes and race advisors

**Files:**
- Create: 28 shared hero portraits at the inventory's `packs/mylands/assets/heroes/` paths.
- Create: 8 race advisor portraits at the corresponding inventory paths.
- Modify: `docs/modernization/art-missing.csv`
- Modify: `docs/art/ASSET_PROVENANCE.md`
- Create: `docs/modernization/previews/contact-sheets/mylands-heroes.webp`

**Interfaces:**
- Consumes: approved list of 14 hero classes and 8 advisors.
- Produces: a male/female pair for each shared hero class, plus one advisor for each active race.

- [ ] **Step 1: Generate male and female portraits in class pairs** with consistent age range, role, and identifying class motif.
- [ ] **Step 2: Generate one advisor portrait per race** and keep advisors distinct from shared heroes.
- [ ] **Step 3: Inspect the labeled contact sheet** to verify gender distinction, class identity, and shared reuse across race contexts.
- [ ] **Step 4: Record provenance for every generated portrait.**
- [ ] **Step 5: Update the corresponding inventory statuses.**
- [ ] **Step 6: Run `npm run check:mylands-art-audit -- --partial`.**

### Task 6: Review and close the sprite audit

**Files:**
- Modify: `docs/modernization/art-missing.csv`
- Modify: `docs/art/ASSET_PROVENANCE.md`
- Modify: `docs/art/ASSET_GAP_REPORT.md`
- Modify: `docs/IMPLEMENTATION_STATUS.md`
- Modify: relevant `tasks/mylands/art-batches/ML-A*.md`

**Interfaces:**
- Consumes: all outputs from Tasks 1–5, contact sheets, and recorded provenance.
- Produces: an auditable final status per file: `REVIEWED`, `ACCEPTED`, `INTEGRATED`, or a documented unresolved status.

- [ ] **Step 1: Run `npm run check:mylands-art-audit -- --strict`;** require every active output, exact mappings, current hashes, provenance, and review status; keep deferred rows explicitly classified.
- [ ] **Step 2: Run `npm run check:art`;** require zero format, pack-integrity, or raster-policy violations for shipped art.
- [ ] **Step 3: Review contact sheets** at native size and 50% scale on light and dark backgrounds; record rejected IDs and reasons.
- [ ] **Step 4: Set `ACCEPTED` only for visually reviewed files.**
- [ ] **Step 5: Record in `docs/IMPLEMENTATION_STATUS.md` that accepted assets are not runtime-integrated** because the pack lacks army, hero, and neutral entities.
- [ ] **Step 6: Run `make packs`.**
- [ ] **Step 7: Run `make harness-check`;** document environment blockers without weakening checks.
- [ ] **Step 8: Run `git diff --check`.**
- [ ] **Step 9: Update `docs/IMPLEMENTATION_STATUS.md` with actual counts and verification output.**
- [ ] **Step 10: Update `docs/art/ASSET_GAP_REPORT.md` with remaining gaps.**
- [ ] **Step 11: Update each completed atomic card with actual counts and verification output.**

## Decision update — visible building upgrades

The earlier manifest marked active tier 2 and tier 3 building rows `REUSED` from tier 1. This made building upgrades, including walls and gates, visually identical. The revised requirement removes that reuse for all active building keys. Keep the existing generated files as prototypes; restore each tier's exact target path, generate missing tier variants, update the review sheets and provenance, then rerun the partial audit. Expected active inventory becomes 984 rows: 800 buildings, 152 army/NPC sprites, and 32 portraits. Expected `REUSED` building rows becomes zero. Do not change runtime art selection in this task; record that tier-aware runtime rendering remains separate.

## Execution order

Run Tasks 1 and 2 first. Then process the remaining building, army, and hero cards in small batches, covering all four active races in each race-variant round. Keep the other four races deferred. Task 6 closes only the files that pass both technical and visual review. Runtime wiring for missing MyLands units/heroes remains a separate task.
