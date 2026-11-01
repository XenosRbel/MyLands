# ML-B01 — БД: нормализация resource_ledger

- **Спринт**: S1 Перенос данных
- **Трек**: backend-db
- **Цель**: Заменить JSONB-дельту журнала ресурсов нормализованными строками с внешними ключами (рекомендация R-1).
- **Зависимости**: ML-D01
- **Модули**: `server/migrations/, server/internal/game/`
- **Источник**: DB_DESIGN R-1
- **Критерии приёмки**:
  - Новая таблица строк журнала с FK на игрока, город и ресурс.
  - Старые данные переносятся без потерь.
  - Сумма строк совпадает с запасами.
- **Обязательные тесты**:
  - Миграция на пустой БД и поверх 0001/0002.
  - Интеграционный тест леджера.
  - Гонка двух списаний.
- **Результат**: Готово
- **Пояснение**: Миграция 0003 добавила `resource_ledger_entries` (FK на журнал, `amount<>0`, перенос из JSONB) и индексы по `at`. Go пишет и читает новую таблицу. FK на игрока и город уже есть с 0002 (`NOT VALID`). FK на ресурс невозможен: ресурсы лежат в Game Pack. Столбец `delta` оставлен как устаревший. `make test-go` с -race и `make lint` прошли. `make e2e` прошёл (Playwright 1.62.0, мир x50, образ `mylands-app` на временной БД, итог `[e2e] OK`). Отдельный проверяющий не привлекался. Обязательные тесты прошли с -race на Compose PostgreSQL: `TestMigrationAppliesOnEmptyDatabase`, `TestMigrationAppliesOnTopOf0001WithData`, `TestLedgerSumEqualsBalanceAndIsAppendOnly`, `TestLedgerEntriesBackfillAndConstraints`, `TestLedgerEntriesMatchSpendUnderRace`, `TestConcurrentSpendingCannotDoubleSpend`. Критерий «FK на ресурс» не выполнен по построению: ресурсы лежат в Game Pack. Заказчик принял отклонение (2026-11-01): допустимость `resource_id` проверяет код при загрузке пака, а `CHECK (resource_id <> '')` отсекает пустое значение.
- **Ограничения**: Значения со статусом `UNKNOWN` не заменяются собственными.
