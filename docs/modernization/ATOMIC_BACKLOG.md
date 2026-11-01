# Атомарные срезы крупных карточек

Это дополнительная декомпозиция существующего backlog, а не замена реализованных задач.
Родительские статусы сохраняются: готовность реализации и доказанное соответствие референсу проверяются отдельно.
Каждый срез закрывает один переход состояния, одну формулу или ограниченную порцию каталога.
Каталоги обрабатываются порциями не более десяти сущностей; большие порции делятся дальше.
Неразрешённый UNKNOWN блокирует подтверждение поведения, но не превращается в догадку.

Полный контракт: [CONFORMANCE_GATES.md](CONFORMANCE_GATES.md).
Графические партии: [ART_BATCHES.md](ART_BATCHES.md).

| Срез | Родитель | Проверяемый результат |
|---|---|---|
| [ML-S0001](../../tasks/mylands/slices/ML-S0001.md) | ML-R06 | Классы героев: эталонный каталог |
| [ML-S0002](../../tasks/mylands/slices/ML-S0002.md) | ML-R06 | Навыки героя: одна проверяемая порция каталога |
| [ML-S0003](../../tasks/mylands/slices/ML-S0003.md) | ML-R06 | Заклинания: одна проверяемая порция каталога |
| [ML-S0004](../../tasks/mylands/slices/ML-S0004.md) | ML-R07 | Квесты: одна проверяемая порция графа |
| [ML-S0005](../../tasks/mylands/slices/ML-S0005.md) | ML-D03 | Таблицы зданий: семантика колонок |
| [ML-S0006](../../tasks/mylands/slices/ML-S0006.md) | ML-D03 | Нерегулярные уровни и расовые переопределения |
| [ML-S0007](../../tasks/mylands/slices/ML-S0007.md) | ML-D08 | Эталон профиля и пользовательские бонусы |
| [ML-S0008](../../tasks/mylands/slices/ML-S0008.md) | ML-M01 | Перенос столицы: изменение ячеек |
| [ML-S0009](../../tasks/mylands/slices/ML-S0009.md) | ML-M01 | Удаление обычного города |
| [ML-S0010](../../tasks/mylands/slices/ML-S0010.md) | ML-M02 | Поселки: пересечение и доступ |
| [ML-S0011](../../tasks/mylands/slices/ML-S0011.md) | ML-M02 | Месторождение: истощение |
| [ML-S0012](../../tasks/mylands/slices/ML-S0012.md) | ML-M02 | Перезахват внешнего владения |
| [ML-S0013](../../tasks/mylands/slices/ML-S0013.md) | ML-M04 | Открытие скрытого владения |
| [ML-S0014](../../tasks/mylands/slices/ML-S0014.md) | ML-M04 | Подземный маршрут |
| [ML-S0015](../../tasks/mylands/slices/ML-S0015.md) | ML-M06 | Время миссии |
| [ML-S0016](../../tasks/mylands/slices/ML-S0016.md) | ML-M06 | Отзыв миссии |
| [ML-S0017](../../tasks/mylands/slices/ML-S0017.md) | ML-M06 | Совместная атака: состав |
| [ML-S0018](../../tasks/mylands/slices/ML-S0018.md) | ML-M08 | Грабёж и переносимость |
| [ML-S0019](../../tasks/mylands/slices/ML-S0019.md) | ML-M08 | Захват населения |
| [ML-S0020](../../tasks/mylands/slices/ML-S0020.md) | ML-M09 | Найм героя в таверне |
| [ML-S0021](../../tasks/mylands/slices/ML-S0021.md) | ML-M09 | Опыт и уровень героя |
| [ML-S0022](../../tasks/mylands/slices/ML-S0022.md) | ML-M09 | Плен победившего героя |
| [ML-S0023](../../tasks/mylands/slices/ML-S0023.md) | ML-M09 | Выкуп пленного героя |
| [ML-S0024](../../tasks/mylands/slices/ML-S0024.md) | ML-M10 | Мана и подготовка заклинания |
| [ML-S0025](../../tasks/mylands/slices/ML-S0025.md) | ML-M10 | Срок эффекта заклинания |
| [ML-S0026](../../tasks/mylands/slices/ML-S0026.md) | ML-M11 | Отчёт шпионажа |
| [ML-S0027](../../tasks/mylands/slices/ML-S0027.md) | ML-M12 | Заместитель: права |
| [ML-S0028](../../tasks/mylands/slices/ML-S0028.md) | ML-M12 | Подмога: прибытие и возврат |
| [ML-S0029](../../tasks/mylands/slices/ML-S0029.md) | ML-M13 | Клан: вступление и выход |
| [ML-S0030](../../tasks/mylands/slices/ML-S0030.md) | ML-M13 | Клан: выборы |
| [ML-S0031](../../tasks/mylands/slices/ML-S0031.md) | ML-M14 | Аукцион ЧЖ: ставка |
| [ML-S0032](../../tasks/mylands/slices/ML-S0032.md) | ML-M14 | Аукцион ЧЖ: расчёт |
| [ML-S0033](../../tasks/mylands/slices/ML-S0033.md) | ML-M15 | Премиум: активация и продление |
| [ML-S0034](../../tasks/mylands/slices/ML-S0034.md) | ML-M15 | Глобальная услуга: замена |
| [ML-S0035](../../tasks/mylands/slices/ML-S0035.md) | ML-M16 | Mock: повтор подтверждения |
| [ML-S0036](../../tasks/mylands/slices/ML-S0036.md) | ML-M16 | Mock: привязка покупки |
| [ML-S0037](../../tasks/mylands/slices/ML-S0037.md) | ML-M17 | Награда квеста |
| [ML-S0038](../../tasks/mylands/slices/ML-S0038.md) | ML-M18 | Рейтинг: расчёт и порядок |
| [ML-S0039](../../tasks/mylands/slices/ML-S0039.md) | ML-M18 | Турнир: получение награды |
| [ML-S0040](../../tasks/mylands/slices/ML-S0040.md) | ML-M19 | Профиль мира после перезапуска |
| [ML-S0041](../../tasks/mylands/slices/ML-S0041.md) | ML-M20 | Отпуск: вход и выход |
| [ML-S0042](../../tasks/mylands/slices/ML-S0042.md) | ML-X03 | Нагрузка: успешные игровые действия |
