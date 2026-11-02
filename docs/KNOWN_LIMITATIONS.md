# Known limitations (honest list)

## Research
- **My Lands UI was directly observed on s50 on 2026-11-01.** The scope and limits are recorded in [UI_UX_OBSERVATION_2026-11-01.md](reference/mylands/UI_UX_OBSERVATION_2026-11-01.md). Public encyclopedia pages were also read directly for several domains. This does not verify every mechanic, account-independent value, or current formula: unit stats, full building costs, travel formulas and world dimensions remain UNKNOWN where no direct evidence is recorded. Earlier research based only on search excerpts retains its original evidence limits.
- Platform requirements rows marked `[S]` come from search excerpts of Yandex/Google pages and must be re-checked before submission.

## Game rules vs. original (documented divergences)
- City and village boards render shared biome hexes, resource deposits, dead cells, race-specific buildings, reservations, walls and gates (T-039/T-041). Building progression remains keyed by building type and village cell level; deposits do not deplete. Browser visual acceptance remains with the owner.
- T-042 city walls follow the outer edges of the actual server-provided cell plan; city growth is not invented on the client. The 2.5D board and resource sprites pass client checks, but browser visual acceptance remains pending. This environment blocks PostgreSQL integration tests at `127.0.0.1:5432`.
- T-041 shows My Lands `unitDefs` as a read-only HUD roster because the source data does not confirm movement speed or the normal training contract. They are not trainable and do not enter missions or combat. If a city has no standard server units, the roster count remains zero. Level-one portraits exist for all seven HUD combat/support classes in each of the four playable races. The current My Lands pack has no `hills` terrain ID; adding it would require a separate terrain/world-generation change.
- Gate transitions work. The first-opening science prerequisite remains unavailable until the My Lands science catalog becomes executable.
- Not implemented: healers/resurrection, fortification pre-round, hero spells/mana, hero capture/ransom, slave capture, building destruction, domain seizure of cities, joint attack, premium auction, clan castle/warehouse, mentor system, tournaments/events, renegade status, rank system beyond score.
- The combat model (`params.combat`) is opt-in. `packs/mylands` has no pursuit, terrain or home-land data (source UNKNOWN), and its roster is not yet in the engine unit list. Mercenary groups, resurrection and per-round damage logs are not wired. Burnt plunder is credited to the defender's clan warehouse (`clan_stock`) only when the clan owns a castle. This rule is PROPOSED, because no warehouse building exists in the data. Warehouse capacity per level is UNKNOWN and not enforced. No command reads or spends `clan_stock` yet. Slaves and camp destruction (M08c) are not implemented. Mission rest covers the whole city.
- Combat is deterministic (no damage ranges). Training batches complete at once (no per-unit trickle). Upkeep of units abroad is charged at departure strength until return (D-010).
- No fog of war: every map tile is visible to every player in the world.
- Escrowed market orders are not lootable and are refunded fully on cancel (can shelter stock from raids). Transports may target any player's city (gifting; multi-account farming risk, SECURITY S-12). `params.territoryBonusPct` is unused.

## Engineering
- Agent harness: live client sessions and Codex hook trust require separate validation. Direct JSON-event tests do not prove client activation.
- Principal Architect: native role invocation and GitHub profile discovery remain unverified. The 1000-CCU capacity review contains proposals, not new load-test evidence (T-033).
- Agent harness: shell guards recognize common commands; arbitrary programs and unsupported tools can bypass them. See `docs/AGENT_HARNESS.md`.
- Baseline `make lint` currently fails on existing Go formatting in `economy.go`, `game_test.go`, and `specialization_test.go` under `server/internal/game/` (T-032).
- Docker image and compose file were written but **not executed** (no Docker daemon in the authoring environment); local runs used native PostgreSQL 16 (`scripts/dev-postgres.sh`).
- Android project not generated and no APK/AAB built (no Android SDK in the environment). Capacitor config and scripts exist.
- Yandex/Google platform identity verification not implemented (`/auth/platform` returns 501 except the `dev` platform, which is disabled in production).
- Rate limiter is in-memory per instance (not shared across instances).
- Load tested only on one shared host (1 000 players, 3 of 4 runs passed). Simultaneous joins are serialised per world, about 70 per second. No dedicated-hardware or PvP/market load data. No WebSocket/SSE push (polling).
- No PITR/WAL archiving configured; logical backups + verified restore script only.
- Client UI strings exist in English and Russian only; Void Frontier is a demo, not a complete game.
- Art: T-038 has an auditable 1,916-row sprite inventory. Ninety-six original prototypes exist: 80 city/fortification assets, eight race scavengers, and eight Ruinborn monsters. Remaining: 1,520 buildings, 264 army sprites, and 36 hero/advisor portraits. The two HIPPY portrait rows are blocked because no exact face reference or verified alias exists. Prototypes are not approved or integrated; existing worlds pin their pack JSON and need an explicit pack migration to display new assets. See `docs/art/reviews/T-038-core-building-round.md` and `docs/modernization/art-missing.csv`.
- Frontend closeout: this environment's default Python 3.15 lacks Pillow. I generated the raster assets with the cached Pillow wheel under Python 3.12; a clean environment still needs a declared art-generation dependency. The repository still inventories 16 legacy SVG files, so the strict zero-SVG visual release gate remains open.
- Browser E2E: `client/e2e/play.mjs` cannot launch here because the `playwright` Node module is not installed. The local PostgreSQL server is also unavailable, so the game server and automated screenshots could not be started. HUD visual acceptance, including mobile drawer behavior, remains pending.
- Client prebuild: `npm run build` requires Pillow for `scripts/paint_research_sprites.py`; Python environments without `PIL` fail before Vite. A direct Vite bundle succeeds, but does not replace the complete prebuild.
- No monetisation, ads or payments (intentional).
- Balance simulation (T-022): the bot is greedy and ignores research, heroes, market and PvP. Rewards without `exchangeRates` count as 1. Findings are bot-relative.
