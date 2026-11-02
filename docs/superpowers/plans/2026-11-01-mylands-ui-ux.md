# My Lands UI/UX Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Bring the game client toward the approved My Lands screen composition while preserving authoritative gameplay and original art.

**Architecture:** Keep the React client, shared shell, Game Pack art resolution, and current server commands. Improve the shell first, then implement the city, map, combat, hero, social, commerce, and localization flows in the existing My Lands task order. Add original raster art in small, reviewed batches and record every asset.

**Tech Stack:** React 19, TypeScript 7, CSS, Vitest, existing browser E2E, PNG/WebP.

**Spec:** `.agents/HARNESS.md`; `docs/spec/UI_UX_SPEC.md`; `docs/spec/VISUAL_REDESIGN.md`; `docs/art/RASTER_REDESIGN_STAGES.md`; `docs/reference/mylands/FORUM_SCREENSHOTS_SERVERS.md` §5.

## Global Constraints

- Preserve the approved left navigation, top resources and hero, permanent right queues, large illustrated viewport, and bottom command dock.
- Do not change server rules or trust client estimates for authoritative state.
- Use original painted PNG/WebP for final player-visible art; do not add SVG art.
- Keep all displayed values and mechanics tied to the server or Game Pack.
- Keep Russian UI text in localization keys and preserve English parity.
- Review desktop at 1360×860 and 1680×900, and mobile at 390×844.
- Treat screenshots as visual evidence; do not claim parity without human comparison.

## Review Focus

- Missing or zero-value resources: retain explicit empty states and never invent values.
- Long Russian labels on mobile: test wrapping and horizontal overflow.
- Queue timers and action pending states: preserve server time and disable duplicate submissions.
- Missing race art: use the existing pack fallback without showing another race's asset.
- Reduced motion and keyboard navigation: preserve existing profile preference and visible focus.

## Approach

1. Replace the client shell all at once. This offers a consistent visual change, but combines unrelated flows and makes regression review difficult.
2. Improve each screen independently without a shared frame. This is smaller per change, but can drift from the approved composition.
3. **Recommended: deliver the shared frame first, then one screen at a time.** The repository already has shared navigation, resource and queue components, plus separate task cards. This keeps the required composition consistent and gives each screen its own acceptance review.

## Delivery order

### Task 1: Shared game frame — ML-U01 and ML-F01

**Files:** `client/src/screens/Shell.tsx`, `client/src/styles.css`, `client/src/game/realm-theme.css`, `client/src/i18n/ui.ts`, relevant client tests and browser E2E.

**Deliverable:** My Lands frame with the named left navigation; resource, population and premium counters; date/time and ownership plaque; bottom roster and command controls; permanently visible right queues; responsive states.

- [ ] Compare current shell behavior with the existing UI spec and reference layout.
- [ ] Add tests for visible frame regions, resource data, queue persistence and mobile overflow.
- [ ] Implement the frame with existing server data and actions.
- [ ] Capture and review screenshots at the required desktop and mobile sizes.
- [ ] Record accepted gaps and update ML-U01/ML-F01 results.

**Dependency:** ML-U01 lists ML-M05. Confirm the needed resource/population fields are available before implementation; do not add placeholder counters.

### Task 2: City — ML-U02

**Files:** `client/src/screens/City.tsx`, city styles, pack art configuration, client tests and browser E2E.

**Deliverable:** Hexagonal city wall, central keep, building levels and timers, external objects, and pack-selected gate states.

- [ ] Compare the city scene against SS-01..04 and inventory existing runtime art.
- [ ] Test building level/timer rendering and race-specific art fallback.
- [ ] Wire the original city and gate assets to the Game Pack.
- [ ] Review city screenshots at desktop and mobile sizes.
- [ ] Record acceptance and remaining source-data gaps in ML-U02.

**Dependencies:** ML-U01 and ML-M01.

### Task 3: Construction queue and building window — ML-F02, ML-F03

**Files:** `client/src/screens/City.tsx`, `client/src/screens/Research.tsx`, queue/building components, shared styles, tests and browser E2E.

**Deliverable:** Permanent construction/research queue cards and a building detail window with current and next level, cost, requirements and timer.

- [ ] Compare queue and building states to the relevant reference notes; keep unknown window details marked unknown.
- [ ] Test empty, queued, pending, blocked and completed states using server responses.
- [ ] Implement the queue and detail window without changing construction/research commands.
- [ ] Review desktop/mobile screenshots and record ML-F02 and ML-F03 separately.

**Dependencies:** ML-U01, ML-U02 and ML-D03.

### Task 4: Kingdom map — ML-U03

**Files:** `client/src/screens/Map.tsx`, map styles, map tests and browser E2E.

**Deliverable:** Map frame, visible-area minimap, compass and coordinate controls using current server map data.

- [ ] Test viewport bounds, minimap area, coordinate navigation and touch pan.
- [ ] Add the original raster terrain and location art needed by the view.
- [ ] Review desktop/mobile screenshots and record ML-U03 acceptance.

**Dependencies:** ML-U01 and ML-M03.

### Task 5: Army, missions, combat and recruitment — ML-U04, ML-F04

**Files:** `client/src/screens/Army.tsx`, `client/src/screens/Missions.tsx`, report views, shared game styles, tests and E2E.

**Deliverable:** Illustrated garrison, mission controls, arrival/return status and battle report that displays the server report data.

- [ ] Test pending, empty, error, and completed mission states.
- [ ] Test report values against the server response, including losses and survivors.
- [ ] Add and review original unit and combat art.
- [ ] Record ML-U04 acceptance and unknown battle details.

**Dependencies:** ML-U01, ML-M07 and ML-D04.

### Task 6: Heroes — ML-U05

**Files:** `client/src/screens/Heroes.tsx`, hero panels, item views, styles, tests and E2E.

**Deliverable:** Hero roster, equipment doll, skills and treasure views driven by existing hero and item data.

- [ ] Test hero selection, equipment slots, skill states and empty inventory.
- [ ] Add and review original hero/item assets.
- [ ] Record ML-U05 acceptance; leave unsupported spells visibly unavailable.

**Dependencies:** ML-U01 and ML-M09.

### Task 7: Mail, clans and diplomacy — ML-U06

**Files:** `client/src/screens/Social.tsx`, message and alliance panels, styles, tests and E2E.

**Deliverable:** Mail, clan/alliance and diplomacy views with existing permission checks and command behavior.

- [ ] Test compose, unread, empty, blocked and permission-denied states.
- [ ] Test clan broadcast selection through the existing flag control.
- [ ] Review desktop/mobile screenshots and record ML-U06 acceptance.

**Dependencies:** ML-U01 and ML-M12.

### Task 8: Server profile — ML-F05

**Files:** server profile/client settings view, localized labels, tests and browser E2E.

**Deliverable:** Current server profile and configured values shown in the UI, with unknown or hidden values left explicit.

- [ ] Confirm the API fields available from the profile endpoints.
- [ ] Test server profile loading and empty/error states.
- [ ] Implement the profile view without client-side overrides.
- [ ] Review screenshots and record ML-F05 acceptance.

**Dependencies:** ML-U01 and ML-D08.

### Task 9: Market and services — ML-U07, ML-F06

**Files:** market/service screens, server profile screens, localization, tests and E2E.

**Deliverable:** Market, auction and premium-service views. Any payment mock must be labeled as a mock and must not contact a payment provider.

- [ ] Test order, auction, service, loading and failure states against existing APIs.
- [ ] Verify mock-payment labeling and ensure no real payment call exists.
- [ ] Review screenshots and record each card's acceptance separately.

**Dependencies:** ML-U01, ML-M14, ML-M16 and matching data cards.

### Task 10: Localization — ML-U08

**Files:** `client/src/i18n/`, locale tests and browser E2E.

**Deliverable:** Complete Russian strings with English key parity and usable long labels at mobile widths.

- [ ] Test missing keys, long labels, placeholders and server error translations.
- [ ] Move remaining hard-coded user-facing text to locale dictionaries.
- [ ] Review Russian/English screens and record ML-U08 acceptance.

**Dependencies:** ML-U01 and ML-R01.

### Task 11: Visual asset closeout — ML-G02..ML-G06

**Files:** `client/src/i18n/`, `client/public/`, Game Pack assets, asset provenance, localization tests and art checks.

**Deliverable:** Russian/English key parity and accepted original raster assets for frame, icons, cities, units and terrain.

- [ ] Confirm the asset inventory and accepted art direction before generating a batch.
- [ ] Generate only assets covered by an accepted art batch; record prompts, provenance and dimensions.
- [ ] Run the strict raster audit and review all affected browser screenshots.
- [ ] Record visual and engineering acceptance separately.

**Dependencies:** matching art inventory and data cards. Unknown reference values stay unknown.

## Acceptance Gate

- [ ] Every task's acceptance criteria map to a test or a reviewed screenshot.
- [ ] Existing gameplay commands remain authoritative and idempotent.
- [ ] No new SVG art, missing assets, console errors, or mobile overflow.
- [ ] Russian and English screens remain usable at required viewports.
- [ ] Update the matching task cards, implementation status and known limitations.
- [ ] Run the project's required verification after implementation and report any blocked checks.
