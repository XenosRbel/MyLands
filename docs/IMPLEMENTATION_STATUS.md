# Implementation status

Last updated: 2026-11-02. Legend: ✅ implemented & tested · 🟡 partial · ⛔ not implemented.

| Subsystem | Status | Where | Tests |
|---|---|---|---|
| Shared Codex / Claude Code harness | ✅ `make harness-check` passes; live client activation and Codex hook trust unverified (T-032) | scripts/harness/, .codex/, .claude/settings.json | 30 harness tests; real hook commands and red Stop |
| Principal Architect role | 🟡 shared instructions and Codex / Claude / GitHub Copilot profiles added; activation pending (T-033) | .agents/roles/, .codex/agents/, .claude/agents/, .github/agents/ | TOML/YAML parsing, local links, harness tests |
| Accounts: register/login (argon2id), guest, upgrade guest, logout, sessions TTL/revocation, ban, delete (anonymise) | ✅ | game/accounts.go | TestAccountsAuth, TestGuestAndDevPlatform, TestEndToEnd |
| Platform identity sign-in | 🟡 `dev` only; Yandex/Google verification ⛔ | accounts.go, platform/adapter.ts | TestGuestAndDevPlatform |
| Worlds: pinned pack, deterministic map, speed multiplier, join with race, spawn search, newbie protection | ✅ | world.go, rules/world.go | TestJoinStartingState, TestMapDeterministic |
| Time model: lazy settlement, ordered events, exactly-once, worker, parked failures, restart recovery, long absence | ✅ | settle.go, rules/simulate.go | TestBuildCompletesOfflineAndPersists, TestConcurrentEventProcessingAppliesOnce, TestFailedEventIsParkedNotBlocking, TestAdvancePathIndependence, TestStarvationAndDesertionOverLongAbsence |
| Resources: production, consumption, storage caps / overflow decay, protection, ledger | ✅ | rules/economy.go | TestProductionAccruesAndCaps, TestAccrueCapsAndFloors, TestOverflowDecay |
| Population: housing, employment, idle tax, growth modes, starvation | ✅ | rules/economy.go | TestRatesEmploymentAndStorage, TestTickPopulation, TestIdleTaxAndUpkeep |
| Buildings: costs/times, requirements, race limits, sequential queue, cancel last with refund | ✅ | city.go | TestBuildValidation, TestCancelOnlyLastWithRefund, TestConcurrentSpendingCannotDoubleSpend |
| City and village cell boards (T-039/T-041/T-042): oblique projected hexes, resource sprites, upright depth-sorted structures, city-hall-level wall footprint, fixed-face gate, terrain-specific scene plates and four corner village islands | 🟡 implemented; owner browser review pending | CityPlan.tsx, City.tsx, cell-plan.ts, city-perimeter.ts, packs/mylands/assets/terrain/city-backgrounds | 107 client tests, typecheck, production build, art audit and pack validation passed; village sprite interaction covered; full harness DB tests blocked by sandbox network policy |
| City gates: persisted state, timed opening and closing, race duration, four playable-race art sets | ✅ | city.go, settle.go, City.tsx, packs/mylands/assets/terrain | TestGateTransitionsAreScheduledAndServerAuthoritative, TestGateCommandIsIdempotentStrictAndOwned; T-041 race art path test |
| Research: tree, requirements, player-wide modifiers, exclusive specialisations | ✅ | city.go | TestResearchAndSpecialisation |
| Army: training, upkeep in configurable resource, mission upkeep ×, desertion | ✅ | city.go, rules | TestDesertionAndIdleMode, TestPvEMissionFullCycle |
| Missions: attack, scout, transport, reinforce (incl. relocation), settle, occupy; recall; travel time | ✅ | missions.go | TestPvE…, TestPvP…, TestScoutAndAllianceRules, TestSettleSecondCity, TestTerritory… |
| Mission timers from pack (ML-M06): own-city travel floor, recall lock, rest; idempotent replayed events | 🟡 | missions.go, pack | TestRecallSecondBoundaryWithoutLock, TestRecallLockFromPack, TestStaleArriveEventAfterRecall, TestReplayedEventsParallelProcess, TestOwnCityTravelFloor, TestRestAfterOwnRelocation |
| Combat model in battles (ML-M07): opt-in `params.combat`, fortification phase, caps, pursuit; engine id in report | 🟡 | combat_adapter.go, missions.go, pack | TestAdapter…, TestCombatModel…, TestLegacyBattleKeepsResolveEngine |
| Plunder burn (ML-M08, M08b): `burnPct`, ledger `burned`, credit to the defender's clan warehouse (`clan_stock`, migration 0012); slaves and camp destruction (M08c) open | 🟡 | rules/combat.go, missions.go, clan_stock.go | TestBurn…, TestNoBurnWhenUnset, TestBurnCreditedToDefenderClanWarehouse, TestBurnToNowhereWithoutClanOrWarehouse, TestBurnReplayAndParallelProcessCreditOnce, TestClanStockConstraints |
| Combat: deterministic rounds, class bonuses, defense cap, walls, wounds, retreat, faction penalties, loot, reports | ✅ | rules/combat.go, missions.go | TestCombat*, TestRetreat, TestLoot, TestPvPAttackLootProtectionAndRecall |
| Scouting with seeded detection probability | ✅ | rules/combat.go | TestScout, TestScoutAndAllianceRules |
| PvE: neutrals by level, respawn, rewards, item drops | ✅ | missions.go | TestPvEMissionFullCycle, TestEndToEnd |
| PvP protections: newbie protection (ends on attack), friendly-fire block, daily attack cap, score floor | ✅ | missions.go | TestPvP…, TestScoutAndAllianceRules |
| Territories: occupy, cap, yield accrual & collect, capture with garrison battle, abandon | ✅ | missions.go, economy.go | TestTerritoryOccupyCollectAndContest |
| Second and further cities (settlers, city cap) | ✅ | missions.go | TestSettleSecondCity |
| Heroes: hire, cap, XP/levels, skill points, items/equipment, wounds, battle modifiers | ✅ | heroes.go | TestHeroesHireSkillEquip |
| Heroes: spells/mana, capture/ransom | ⛔ | — | — |
| Market: escrow orders, accept (row lock), cancel refund, fee, price band, delivery events; NPC exchange | ✅ | economy.go | TestMarketConcurrentAcceptAndDelivery |
| Premium auction | ⛔ | — | — |
| Alliances: create (cost), invite/accept/decline, roles, kick, leave/disband, diplomacy, reinforcement of allies | ✅ | social.go | TestScoutAndAllianceRules |
| Joint attack | ⛔ | — | — |
| Messages: private, alliance broadcast, report, block; notifications | ✅ | social.go | TestEndToEnd (notifications) |
| Quests & tutorial chain, exactly-once claim | ✅ | economy.go | TestQuestClaimExactlyOnce, TestEndToEnd |
| Rankings | ✅ | economy.go | (manual/E2E) |
| Admin: inspect, grant (audited), failed events + retry, ban, audit log, reported messages, pack migration | ✅ | admin.go | TestAdminGrantIsAudited, TestPackMigrationRenames |
| API: auth, idempotency, rate limit, CORS, strict JSON, OpenAPI coverage | ✅ | api/ | TestIdempotentCommands, TestCORS, TestHealthAndAuthRequired, TestCrossAccountAccessDenied, TestOpenAPICoversAllRoutes |
| Game Pack engine: format, validator, CLI, 2 packs | ✅ | pack/, packs/ | pack_test.go (22 negative cases + shipped packs) |
| Web client: 14 screens, responsive layout, i18n EN/RU, server-time timers, idempotent commands | 🟡 HUD closeout in progress; permanent build, research, and training queues; mobile queue drawer; original raster dock frame | client/src/screens/Shell.tsx, City.tsx, realm-theme.css; [My Lands UI observation](reference/mylands/UI_UX_OBSERVATION_2026-11-01.md) is a reference, not acceptance evidence | typecheck, Vitest 27/27, art audit, direct Vite bundle; browser E2E blocked by missing Playwright and PostgreSQL |
| Pack art: isometric city scene, building sprites, unit/hero portraits, item & resource icons, textured map (Resource Pack v0.1) | ✅ (UI frames, neutral sites, 10 unit portraits missing) | client/src/screens/City.tsx, Map.tsx; packs/ashen-crowns/assets; scripts/import_art.py | TestShippedPacks (asset files exist), browser E2E |
| MyLands original sprite library (T-038) | 🟡 audit implemented; 96/1,916 prototypes generated: 80 city/fortification assets, eight race scavengers L1, and eight Ruinborn L1 monsters; remaining rows open; two HIPPY references blocked | `docs/modernization/art-missing.csv`, `scripts/check_mylands_sprite_audit.py`, `packs/mylands/assets/`; review sheets in `docs/art/reviews/` | 9 Python audit tests; 1 raster-policy test; client 28/28; partial audit passed at 80; latest unit batch pending ledger sync |
| Yandex HTML5 build + adapter | 🟡 build/zip ✅ with package checks (no external hosts, ASCII names, size); signature verification, CSP list, moderation ⛔ | client/scripts/yandex-zip.mjs, check-package.mjs | 6 package-check tests, 3 font tests |
| Android (Capacitor) | 🟡 config ✅; native project/AAB ⛔ (no SDK) | client/capacitor.config.ts | — |
| Backup/restore | ✅ (logical) | scripts/*.sh | verify-backup executed |
| Docker | 🟡 files written, not executed | Dockerfile, docker-compose.yml | — |
| Balance simulation: bot player on pure rules, first-day curves, PvE difficulty, wage pressure | ✅ baseline; research, heroes, market, PvP not simulated (T-022) | server/internal/sim, server/cmd/sim, `make sim` | 10 unit tests; determinism by `cmp` |
| Load testing | 🟡 1 000 players at 45 cmd/s: p95 7–11 ms, lag 0 s in 3 of 4 runs on one shared host; join burst limited to ~70/s per world (docs/reports/LOAD_TEST_2026-11-01.md) | server/cmd/loadtest | manual run |

## Verification: agent harness, 2026-11-01

`make harness-test` passed (30 tests). `make test` passed with PostgreSQL 16, required DB tests and Go race detector.
Client typecheck, 10 client tests, Go vet and both Game Pack validations passed.
`make harness-check` passed on 2026-11-01 (exit 0); see T-032.
Live client activation and Codex hook trust remain unverified. No gameplay or API behavior changed.

## Previous verification run (2026-10-31)

```
go vet ./... && RF_REQUIRE_DB=1 go test -race -count=1 ./...   → api ok, game ok (22 tests), pack ok, rules ok
npm run typecheck && npm test                                   → 7/7
npm run build                                                   → dist 306 KB JS (93 KB gzip)
node e2e/play.mjs http://127.0.0.1:8080 <dir>                   → OK (guest → join → build → reload persisted → all screens → quest claim → mobile no overflow)
scripts/verify-backup.sh <demo db>                              → backup verified
```
