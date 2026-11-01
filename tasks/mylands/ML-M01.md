# ML-M01 — Города, столица, ячейки

- **Спринт**: S2 Механика
- **Трек**: backend
- **Цель**: Города, столица, ячейки, перенос столицы.
- **Зависимости**: ML-D03
- **Модули**: `server/internal/game/`
- **Источник**: WORLD W-02
- **Критерии приёмки**:
  - Столица 51 ячейка, новый город 22 ячейки.
  - Лимит городов — CONFLICT решён профилем.
- **Обязательные тесты**:
  - Интеграционный тест состояния БД.
  - Гонка при двух командах.
- **Результат**: В работе
- **Пояснение**: В работе
  Чистые правила: `rules/cities.go` (22/51 ячейка, максимум по уровню, расширение, лимит городов, запрет захвата и удаления столицы, план побега). Параметр пака `params.cityLayout` (есть в `packs/mylands/pack.json`; не путать с `ui.cityLayout`). Движок: двойная запись `city_cells`/`city_buildings` в `save()`, отказ `no_free_cell`, лимит городов из `cityLayout`. Тесты: `rules/cities_test.go`, `game/cells_test.go` (зеркало, одно здание на ячейку, гонка, лимит). Не сделано: уровень города, команда расширения, удаление города и побег войск, значения в `packs/mylands/pack.json`, время стройки (UNKNOWN)
- **Ограничения**: Значения со статусом `UNKNOWN` не заменяются собственными.

## План (сложность: 6 признаков)

Заключение Principal Architect получено 2026-11-01. Значения предложил Game Designer (`PROPOSED_REGISTER.md`, P-005…P-025).

Решения:
- Удаление города мягкое: `cities.deleted_at`, миграция 0013. Жёсткий `DELETE` невозможен из-за FK и журнала.
- «Побег» — миссия `reinforce` с `options.escape`. Миграция не нужна.
- Расширение: строки `city_cells` — единственное состояние. Миграция не нужна.
- Правила `rules` возвращают обычные ошибки Go. Движок обязан отображать их в `rule(...)`.

Шаги (каждый начинается с падающего теста):
1. Документы: нумерация правил R-CITY-5/6 (сделано), поправки карточки (сделано).
2. Правила: `CityLevel`, `ExpandCell` с пределом уровня, `NearestCity`.
3. Пак: `cityLayout.levelBuilding`, `expandCost`, `fieldLevelWeights`, валидатор.
4. Движок A: уровень города и число ячеек в `View`.
5. Движок B: команда `expand_city`, маршрут, OpenAPI, тесты, гонка.
6. Миграция 0013 и фильтр `deleted_at IS NULL` в `settleLocked`.
7. Защита прибытия: ветка удалённой цели в `missionArrive`, `nil`-защита в `CancelOrder`.
8. Движок C: `dispatch`, `DeleteCity`, маршрут, OpenAPI, тесты, гонки.

Критерии приёмки из разделов выше остаются без изменений.

## Выполнено по плану

- Шаги 1–3 выполнены 2026-11-01.
- Правила: `rules/city_level.go` (`CityLevel`, `CityCells`, `CheckCityLevelUpgrade`, `FieldAt`, `NearestCity`) и тесты в `rules/cities_test.go`.
- Пак: поля `levelBuilding`, `fieldLevelWeights`, `expandCost`, ресурс `science`; валидатор и шесть отрицательных тестов; значения в `scripts/gen_mylands_pack.py`.
- Проверки: `go vet ./...`, `go test -race ./...` с PostgreSQL, `make packs`, `check_mylands_spec.py`. `make e2e` и `npm run typecheck` не запускались.
- Не сделано: шаги 4–8 (движок, миграция 0013, защита прибытия, расширение и удаление города).

- Шаг 4 выполнен 2026-11-01: миграция `0013_city_fields.sql` (`field_level`, `field_cells`, `science_cells`), загрузка и сохранение в `settle.go`, формула ячеек в `cells.go`, поле при основании города в `missions.go`, предел `city_level_limit` в `city.go`, поля `level`, `fieldLevel`, `cells`, `maxCells` в `CityView`. Тесты: `city_level_test.go`, `migrations/city_fields_test.go`. `go test -race ./...` с PostgreSQL проходит. Мутация формулы ячеек ловится тестами. `make e2e` и клиентская проверка не запускались.
- Шаг 5 выполнен 2026-11-01: `game/city_expand.go` (`ExpandCity`, `spendPooled`), маршрут `POST /api/v1/cities/{cid}/cells/expand`, запись в `gen_openapi.py` и `openapi.yaml`. Тесты: `TestExpandCityAddsCellAndPaysFromPool`, `TestExpandCityRejections`, `TestConcurrentExpandAtLastCell` (гонка, -race), `TestExpandCityRouteIsIdempotentStrictAndOwned`. `go test -race ./...` с PostgreSQL проходит. Не проверено: клиент (кнопка расширения), `make e2e`. Разблокировка наукой ждёт ML-D05 (P-013).
- Шаг 6 выполнен 2026-11-01: миграция `0014_city_deleted_at.sql` (`deleted_at`, запрет мягкого удаления столицы, частичный уникальный индекс живых городов), фильтр `deleted_at IS NULL` в `settle.go`, `world.go`, `economy.go`, `missions.go`, `wallet.go`. Тесты: `TestCityDeletedAtFreesTileAndProtectsCapital`, `TestSoftDeletedCityIsIgnored`. `go test -race ./...` с PostgreSQL проходит. Команды удаления ещё нет. Шаги 7–8 (защита прибытия, `DeleteCity`) остаются: до шага 7 удалять город в продакшене нельзя, иначе события по нему блокируют игрока.
- Шаг 7 выполнен 2026-11-01: защита от удалённого города в `missionArrive` (`target_changed`), `missionReturn` (возврат в столицу), `completeJob` (сборка и тренировка отменяются, исследование применяется), `CancelOrder` (нет паники); хелпер `cityDeleted` в `settle.go`. Тесты: `TestArrivalAtDeletedCityTurnsBack`, `TestJobOfDeletedCityDoesNotBlockPlayer`, `TestResearchOfDeletedCityStillApplies`, `TestMissionReturnToDeletedCityGoesToCapital`, `TestCancelOrderOfDeletedCity`. Перед правкой все четыре первых воспроизвели ошибки из заключения архитектора. `go test -race ./...` с PostgreSQL проходит. Не проверено: подмога, стоящая в удалённом городе (шаг 8), `make e2e`.
- Шаг 8 выполнен 2026-11-01: `game/city_delete.go` (`DeleteCity`, `withdrawStationed`, `dispatchEscape`), маршрут `POST /api/v1/cities/{cid}/delete`, запись в OpenAPI. Тесты: `TestDeleteCityEscapesTroopsAndClosesTheCity`, `TestDeleteCityRejections`, `TestDeleteCityWithdrawsForeignReinforcements`, гонки `TestConcurrentDoubleDelete`, `TestConcurrentDeleteAndBuild`, `TestConcurrentDeleteAndInboundArrival` (с `-race`), `TestDeleteCityRouteIsIdempotentStrictAndOwned`. Три мутации (вывод подмоги, отмена задач, перенос премиума) тесты ловят. `go test -race ./...` с PostgreSQL и `make lint` проходят.

## Остаток карточки

- Перенос столицы (наука «Перенос столицы»): не сделан, ждёт ML-D05.
- Разблокировка расширения наукой (P-013): ждёт ML-D05.
- Время стройки города: `UNKNOWN`.
- Клиент: кнопки расширения и удаления не добавлены. `make e2e` и браузерная проверка не запускались.
- Результат остаётся «В работе».
- Исправление 2026-11-01: заключение архитектора по ML-M02 нашло, что миссию «Побег» можно отозвать сразу. `Recall` теперь отвечает `not_recallable`. Тест: `TestEscapeMissionCannotBeRecalled`.

## Дополнение заказчика (D-26, 2026-11-01)

Источник: [CITY_WINDOW_CUSTOMER.md](../../docs/reference/mylands/CITY_WINDOW_CUSTOMER.md).

- CW-01: главное здание (`levelBuilding`) стоит вне ячеек. Сейчас оно занимает ячейку в `checkFreeCell`. Нужно исключить его из учёта ячеек.
- CW-08: ячейка города может иметь залежь (камень, зерно, железо, золото). Каменоломня, мельница, рудник и прииски строятся только на ячейке с нужной залежью.
- CW-10: ячейка может быть закрыта («мёртвая»). Терраформер освобождает её.
- Модель данных (`PROPOSED`): колонки `deposit` и `blocked` у `city_cells`; значения для новых городов дают хэш поля и зерно мира.
- Не сделано. Нужен Game Designer для распределения залежей и закрытых ячеек по городу.
- Срез «цитадель вне ячеек» выполнен 2026-11-01 (CW-01, P-057, R-CITY-8): `isCitadel` в `cells.go`, `checkFreeCell` и `syncCityBuildings` не учитывают главное здание, старая строка зеркала удаляется лениво. Тесты: `TestCitadelTakesNoCell`, `TestStaleCitadelMirrorRowIsRemoved`, помощник `assertCityMirror` игнорирует цитадель. Две мутации ловятся. Остаются залежи, мёртвые ячейки, терраформер (срезы 2–6 плана геймдизайнера).
- Залежи и мёртвые ячейки (срезы 2–4 плана геймдизайнера) выполнены 2026-11-01: схема пака, `rules.CellKinds`, миграция `0018_cell_kinds.sql` (`city_cells.deposit`, `cities.cells_rolled`), бросок при первом обращении, `no_deposit_cell`, правило R-CITY-9. Тесты: `cell_kinds_test.go` (8, включая гонку первого обращения), шесть тестов `rules/cell_kinds_test.go`. Шесть мутаций ловятся. Осталось: терраформер, показ ячеек в `View`, посёлки.
- Показ ячеек в `View` (`plan`) и терраформер выполнены 2026-11-01: миграция `0019_terraform.sql` (`terraform_until`, единственная операция на город), `game/terraform.go` (`Terraform`, `completeTerraform`), ключ пака `cityLayout.terraformBuilding`, маршрут `POST /api/v1/cities/{cid}/terraform`. Тесты: `terraform_test.go` (7, включая гонку и раннее событие), API-тест, тест пака. Мутации ловятся. Правило R-CITY-9. Остаются посёлки (ML-M02 срезы 14–15) и клиент.
- Выбор ячейки при стройке (запрос заказчика) выполнен на сервере 2026-11-01: миграция `0020_job_cell.sql` (`jobs.cell_index`, уникальный индекс резерва), `BuildAt`, поле `cell` в `POST /cities/{cid}/build`, `reserved` в `View.plan`, правило R-CITY-10. Тесты: `cell_choice_test.go` (8, включая гонку), API-тест. Две мутации ловятся. Клиентская часть (окно города с выбором ячейки) в работе.
- Клиент (запрос заказчика: выбрать ячейку и строить на ней) выполнен 2026-11-01: `client/src/screens/CityPlan.tsx` (план ячеек, выбор свободной ячейки, окно построек, подходящих к ячейке), `game/cell-plan.ts` (раскладка по слотам, правило `fitsCell`), `city-plan.css`, строки EN и RU, типы `CellView` и `CityView.plan`. Подключено в `City.tsx` условием `city.plan`. Проверено в браузере (Playwright, мир `mylands`, скорость 50): 51 ячейка столицы, 3 залежи, 4 мёртвые, стройка на выбранной ячейке резервирует её и затем показывает здание. Тесты: `cell-plan.test.ts`, `pack-minimal.test.ts`. Исправлено по пути: сервер отдавал `null` вместо пустых списков (`units`, `techs`), клиент не загружал пак без наук (`PackIndex` теперь терпим), у `mylands` не было стартовых ресурсов (P-075). Остаётся: оформление окна по скриншоту (ML-U02), значки залежей и ресурсов, кнопка терраформера, показ ворот.
