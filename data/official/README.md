# Дополнения к официальным колодам

Официальные колоды берутся с сайта (UmDb, `/api/db/decks`). Сюда кладите JSON-файлы
для героев, которых в UmDb нет или которые там неполные: файл заменяет колоду UmDb
с тем же `slug` или добавляет нового героя. После правок запустите `umatch official`.

Формат — как в UmDb, по одной колоде в файле (или `{"decks": [...]}`). Для анализа хватает
чисел: здоровья, движения, типа атаки, помощников, значений, boost и количества карт.
`sourceUrl` указывает страницу колоды. `releaseDate` переопределяет дату UmDb в формате `YYYY-MM-DD`.
Пример и сводка по героям находятся в `docs/official.md`.

Числовые данные для 19 дополнительных колод сверены с [Unmatched.games](https://www.unmatched.games/fighters/).
Счётчики эффектов их карт хранятся в `internal/analysis/official-effects.json`.
Даты выпусков уточнены по публикациям Restoration Games о
[Battle of Legends, Vol. 3](https://restorationgames.com/origins-2025-a-roaring-good-time/),
[Stars and Stripes](https://restorationgames.com/press-release-unmatched-stars-and-stripes/) и
[Hellboy](https://restorationgames.com/from-comic-to-game-unmatched-hellboy-available-now/).
Основная колода Пандоры содержит 30 карт действий. Карты её отдельной коробки указаны в [правилах набора](https://cdn3.gaga-games.com/uploads/2025/09/Unmatched_BoL-3_Rulebook_LOCA_V1_RU_Web.pdf#page=3).

`stats/surpy.json` хранит число партий и округлённую долю побед по данным
[Surpy](https://surpy.be/hero-stats) и [Tabletop League](https://www.tabletopleague.com/).
Снимок используется в таблице `docs/official.md`.
