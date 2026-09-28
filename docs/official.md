# Официальные герои

> Файл создан командой `umatch official` 2026-09-28 12:35. Не правьте его вручную: он перезаписывается.

**Откуда данные.** Всё взято с unmatched.cards, из раздела UmDb:

- `GET /api/db/decks` — колоды: герои, помощники, движение, карты;
- `GET /api/db/sets` — наборы и даты выхода;
- `GET /api/games/grid` — партии между официальными героями, которые игроки записали на сайте.

Колоды из `data/official/*.json` заменяют данные UmDb с тем же slug или добавляют новых героев. Колод из файлов сейчас: 0.

**Итого.** Колод: 74. Эталон для сравнения: 57 (есть герой со здоровьем и движением и от 25 до 40 карт). Неполных: 17. Пар героев со статистикой партий: 3238.

Доля побед считается по записям игроков, без зеркальных матчей. Варианты одного героя (Buffy с Giles и с Xander) объединены. Доля показана, если партий не меньше 30. Это реальные партии, но выборка не случайная: записывают энтузиасты, уровень игроков разный.

## Эталонные колоды

| Герой | Набор | Выход | Здоровье | Движение | Бой | Помощники | Карт: атака / защита / универс. / схема | Партий | Доля побед |
|---|---|---|---|---|---|---|---|---|---|
| [Achilles](https://unmatched.cards/umdb/decks/achilles) | Battle of Legends, Volume Two | 2022 | 18 | 2 | ближний | Patroclus (6) | 30: 10 / 6 / 12 / 2 | 1338 | 56.5% |
| [Alice](https://unmatched.cards/umdb/decks/alice) | Battle of Legends, Volume One | 2019 | 13 | 2 | ближний | The Jabberwock (8) | 30: 7 / 2 / 17 / 4 | 2439 | 48.0% |
| [Ancient Leshen](https://unmatched.cards/umdb/decks/ancient-leshen) | Steel and Silver | 2024 | 13 | 1 | дальний | Wolves ×2 (1) | 30: 13 / 3 / 9 / 5 | 366 | 45.6% |
| [Angel](https://unmatched.cards/umdb/decks/angel) | Buffy the Vampire Slayer | 2020 | 16 | 2 | ближний | Faith (8) | 30: 12 / 2 / 13 / 3 | 419 | 36.3% |
| [Annie Christmas](https://unmatched.cards/umdb/decks/annie-christmas) | Unmatched Adventures - Tales to Amaze | 2023 | 14 | 2 | ближний | Charlie (8) | 30: 5 / 5 / 15 / 5 | 428 | 53.7% |
| [Beowulf](https://unmatched.cards/umdb/decks/beowulf) | Little Red Riding Hood vs. Beowulf | 2020 | 17 | 2 | ближний | Wiglaf (9) | 30: 11 / 3 / 9 / 7 | 1344 | 46.2% |
| [Bigfoot](https://unmatched.cards/umdb/decks/bigfoot) | Robin Hood vs. Bigfoot | 2019 | 16 | 3 | ближний | The Jackalope (6) | 30: 8 / 2 / 15 / 5 | 2596 | 55.5% |
| [Black Panther](https://unmatched.cards/umdb/decks/black-panther) | For King and Country | 2023 | 14 | 2 | ближний | Shuri (6) | 30: 5 / 4 / 16 / 5 | 532 | 47.6% |
| [Black Widow](https://unmatched.cards/umdb/decks/black-widow) | For King and Country | 2023 | 13 | 2 | дальний | Maria Hill (6) | 31: 7 / 5 / 14 / 5 | 449 | 46.3% |
| [Bloody Mary](https://unmatched.cards/umdb/decks/bloody-mary) | Battle of Legends, Volume Two | 2022 | 16 | 3 | ближний | — | 30: 9 / 5 / 12 / 4 | 959 | 47.7% |
| [Bruce Lee](https://unmatched.cards/umdb/decks/bruce-lee) | Muhammad Ali vs Bruce Lee | 2025 | 14 | 3 | ближний | — | 30: 6 / 5 / 14 / 5 | 1333 | 49.2% |
| [Buffy](https://unmatched.cards/umdb/decks/buffy) | Buffy the Vampire Slayer | 2020 | 14 | 3 | ближний | Giles or Xander (6) | 35: 11 / 2 / 17 / 5 | 635 | 45.4% |
| [Bullseye](https://unmatched.cards/umdb/decks/bullseye) | Hell's Kitchen | 2022 | 14 | 2 | дальний | — | 30: 11 / 3 / 14 / 2 | 753 | 42.1% |
| [Ciri](https://unmatched.cards/umdb/decks/ciri) | Steel and Silver | 2024 | 15 | 2 | ближний | Ihuarraquax (7) | 30: 9 / 3 / 14 / 4 | 339 | 53.1% |
| [Cloak and Dagger](https://unmatched.cards/umdb/decks/cloak-and-dagger) | Teen Spirit | 2023 | 8 | 2 | ближний | Dagger (доп. герой, 8) | 30: 13 / 3 / 12 / 2 | 308 | 46.4% |
| [Deadpool](https://unmatched.cards/umdb/decks/deadpool) | Deadpool | 2021 | 10 | 2 | ближний | — | 30: 11 / 4 / 11 / 4 | 292 | 38.4% |
| [Doctor Strange](https://unmatched.cards/umdb/decks/doctor_strange) | Brains and Brawn | 2023 | 14 | 2 | дальний | Wong (6) | 30: 10 / 3 / 13 / 4 | 427 | 46.8% |
| [Dr. Ellie Sattler](https://unmatched.cards/umdb/decks/dr-ellie-sattler) | Jurassic Park - Sattler vs. T-Rex | 2022 | 13 | 2 | ближний | Dr. Malcolm (7) | 30: 3 / 5 / 21 / 1 | 520 | 47.5% |
| [Dr. Jill Trent](https://unmatched.cards/umdb/decks/dr-jill-trent) | Unmatched Adventures - Tales to Amaze | 2023 | 13 | 2 | ближний | Daisy (6) | 30: 5 / 4 / 19 / 2 | 434 | 46.3% |
| [Dracula](https://unmatched.cards/umdb/decks/dracula) | Cobble & Fog | 2020 | 13 | 2 | ближний | The Sisters ×3 (1) | 30: 9 / 4 / 8 / 9 | 1959 | 48.7% |
| [Eredin](https://unmatched.cards/umdb/decks/eredin) | Realm's Fall | 2024 | 14 | 2 | ближний | Red Riders ×4 (1) | 30: 11 / 5 / 9 / 5 | 352 | 56.2% |
| [Geralt of Rivia](https://unmatched.cards/umdb/decks/geralt-of-rivia) | Steel and Silver | 2024 | 16 | 2 | ближний | Dandelion (5) | 36: 6 / 4 / 20 / 6 | 319 | 52.7% |
| [Ghost Rider](https://unmatched.cards/umdb/decks/ghost-rider) | Redemption Row | 2022 | 17 | 2 | ближний | — | 30: 8 / 5 / 13 / 4 | 567 | 37.9% |
| [Golden Bat](https://unmatched.cards/umdb/decks/golden-bat) | Unmatched Adventures - Tales to Amaze | 2023 | 18 | 3 | ближний | — | 30: 8 / 4 / 13 / 5 | 703 | 54.5% |
| [Hamlet](https://unmatched.cards/umdb/decks/hamlet) | Slings & Arrows | 2024 | 15 | 2 | ближний | Rosencrantz & Guildenstern (6) | 30: 8 / 7 / 10 / 5 | 327 | 40.7% |
| [Harry Houdini](https://unmatched.cards/umdb/decks/harry-houdini) | Houdini vs. The Genie | 2022 | 14 | 2 | ближний | Bess (5) | 30: 12 / 5 / 10 / 3 | 1044 | 48.7% |
| [InGen](https://unmatched.cards/umdb/decks/ingen) | Jurassic Park - Ingen vs. Raptors | 2020 | 14 | 3 | дальний | Ingen Workers ×3 (1) | 30: 11 / 2 / 12 / 5 | 1290 | 50.4% |
| [Invisible Man](https://unmatched.cards/umdb/decks/invisible-man) | Cobble & Fog | 2020 | 15 | 2 | ближний | — | 30: 7 / 6 / 9 / 8 | 1535 | 38.6% |
| [Jekyll & Hyde](https://unmatched.cards/umdb/decks/jekyll-hyde) | Cobble & Fog | 2020 | 16 | 2 | ближний | — | 30: 4 / 4 / 15 / 7 | 1648 | 46.2% |
| [King Arthur](https://unmatched.cards/umdb/decks/king-arthur) | Battle of Legends, Volume One | 2019 | 18 | 2 | ближний | Merlin (7) | 30: 8 / 3 / 14 / 5 | 2097 | 35.5% |
| [Little Red Riding Hood](https://unmatched.cards/umdb/decks/little-red) | Little Red Riding Hood vs. Beowulf | 2020 | 14 | 2 | ближний | Huntsman (9) | 30: 7 / 5 / 11 / 7 | 1809 | 50.7% |
| [Luke Cage](https://unmatched.cards/umdb/decks/luke-cage) | Redemption Row | 2022 | 13 | 2 | ближний | Misty Knight (6) | 30: 12 / 9 / 7 / 2 | 986 | 55.5% |
| [Medusa](https://unmatched.cards/umdb/decks/medusa) | Battle of Legends, Volume One | 2019 | 16 | 3 | дальний | Harpies ×3 (1) | 30: 6 / 3 / 17 / 4 | 2623 | 61.7% |
| [Moon Knight](https://unmatched.cards/umdb/decks/moon-knight) | Redemption Row | 2022 | 16 | 3 | ближний | Khonshu (доп. герой, 16), Mr. Knight (доп. герой, 16) | 30: 6 / 3 / 17 / 4 | 883 | 52.1% |
| [Ms. Marvel](https://unmatched.cards/umdb/decks/ms-marvel) | Teen Spirit | 2023 | 14 | 2 | ближний | — | 30: 9 / 3 / 15 / 3 | 294 | 45.2% |
| [Nikola Tesla](https://unmatched.cards/umdb/decks/nikola-tesla) | Unmatched Adventures - Tales to Amaze | 2023 | 14 | 2 | дальний | — | 30: 8 / 3 / 15 / 4 | 657 | 56.3% |
| [Oda Nobunaga](https://unmatched.cards/umdb/decks/oda-nobunaga) | Sun's Origin | 2024 | 13 | 2 | ближний | Honor Guard ×2 (6) | 30: 10 / 6 / 9 / 5 | 424 | 50.9% |
| [Philippa](https://unmatched.cards/umdb/decks/philippa) | Realm's Fall | 2024 | 12 | 2 | дальний | Dijkstra (6) | 30: 10 / 6 / 8 / 6 | 282 | 44.3% |
| [Raptors](https://unmatched.cards/umdb/decks/raptors) | Jurassic Park - Ingen vs. Raptors | 2020 | 7 ×3 | 3 | ближний | — | 30: 16 / 4 / 6 / 4 | 1674 | 54.7% |
| [Robin Hood](https://unmatched.cards/umdb/decks/robin-hood) | Robin Hood vs. Bigfoot | 2019 | 13 | 2 | дальний | Outlaws ×4 (1) | 30: 13 / 2 / 12 / 3 | 2304 | 48.9% |
| [She-Hulk](https://unmatched.cards/umdb/decks/she_hulk) | Brains and Brawn | 2023 | 20 | 2 | ближний | — | 30: 7 / 5 / 12 / 6 | 648 | 56.6% |
| [Sherlock Holmes](https://unmatched.cards/umdb/decks/sherlock-holmes) | Cobble & Fog | 2020 | 16 | 2 | ближний | Dr. Watson (8) | 30: 4 / 2 / 15 / 9 | 1981 | 59.8% |
| [Sinbad](https://unmatched.cards/umdb/decks/sinbad) | Battle of Legends, Volume One | 2019 | 15 | 2 | ближний | The Porter (6) | 30: 11 / 0 / 17 / 2 | 2381 | 55.6% |
| [Spider-Man](https://unmatched.cards/umdb/decks/spider_man) | Brains and Brawn | 2023 | 15 | 3 | ближний | — | 30: 8 / 6 / 12 / 4 | 461 | 47.1% |
| [Spike](https://unmatched.cards/umdb/decks/spike) | Buffy the Vampire Slayer | 2020 | 15 | 2 | ближний | Drusilla (7) | 30: 3 / 0 / 21 / 6 | 431 | 36.2% |
| [Squirrel Girl](https://unmatched.cards/umdb/decks/squirrel-girl) | Teen Spirit | 2023 | 13 | 2 | ближний | Squirrels (доп. герой, 1 ×8) | 30: 8 / 3 / 14 / 5 | 190 | 43.2% |
| [Sun Wukong](https://unmatched.cards/umdb/decks/sun-wukong) | Battle of Legends, Volume Two | 2022 | 17 | 2 | ближний | Clones ×3 (1) | 30: 11 / 6 / 10 / 3 | 1209 | 55.7% |
| [T. Rex](https://unmatched.cards/umdb/decks/t-rex) | Jurassic Park - Sattler vs. T-Rex | 2022 | 27 | 1 | ближний | — | 30: 12 / 2 / 8 / 8 | 1082 | 61.2% |
| [The Genie](https://unmatched.cards/umdb/decks/the-genie) | Houdini vs. The Genie | 2022 | 16 | 3 | дальний | — | 30: 9 / 5 / 13 / 3 | 1044 | 47.6% |
| [The Wayward Sisters](https://unmatched.cards/umdb/decks/the-wayward-sisters) | Slings & Arrows | 2024 | 6 ×3 | 2 | ближний | — | 30: 8 / 7 / 11 / 4 | 385 | 55.3% |
| [Titania](https://unmatched.cards/umdb/decks/titania) | Slings & Arrows | 2024 | 12 | 2 | дальний | Oberon (6) | 30: 5 / 5 / 13 / 7 | 428 | 44.9% |
| [Tomoe Gozen](https://unmatched.cards/umdb/decks/tomoe-gozen) | Sun's Origin | 2024 | 14 | 2 | дальний | — | 30: 11 / 5 / 11 / 3 | 715 | 47.1% |
| [William Shakespeare](https://unmatched.cards/umdb/decks/william-shakespeare) | Slings & Arrows | 2024 | 13 | 2 | ближний | Actors ×3 (1) | 30: 12 / 0 / 18 / 0 | 405 | 43.7% |
| [Willow](https://unmatched.cards/umdb/decks/willow) | Buffy the Vampire Slayer | 2020 | 14 | 2 | дальний | Tara (6) | 30: 9 / 2 / 15 / 4 | 441 | 31.1% |
| [Winter Soldier](https://unmatched.cards/umdb/decks/winter-soldier) | For King and Country | 2023 | 15 | 2 | дальний | — | 30: 11 / 3 / 12 / 4 | 614 | 40.6% |
| [Yennefer & Triss](https://unmatched.cards/umdb/decks/yennefer-triss) | Realm's Fall | 2024 | 14 | 2 | дальний | Triss (6) | 30: 11 / 6 / 8 / 5 | 404 | 53.0% |
| [Yennenga](https://unmatched.cards/umdb/decks/yennenga) | Battle of Legends, Volume Two | 2022 | 15 | 2 | дальний | Archers ×2 (2) | 30: 6 / 2 / 18 / 4 | 1300 | 52.0% |

## Неполные колоды

В сравнении не участвуют: в UmDb не хватает данных. В основном это наборы 2025 года и ещё не вышедшие. Их можно дополнить файлами в `data/official/` (см. ниже).

| Герой | Набор | Что не так |
|---|---|---|
| [Blackbeard](https://unmatched.cards/umdb/decks/blackbeard) | Battle of Legends, Volume Three | UmDb: нет данных о герое; UmDb: список карт пуст — колода неполная |
| [Chupacabra](https://unmatched.cards/umdb/decks/chupacabra) | Battle of Legends, Volume Three | UmDb: нет данных о герое; UmDb: список карт пуст — колода неполная |
| [Daredevil](https://unmatched.cards/umdb/decks/daredevil) | Hell's Kitchen | UmDb: в колоде 22 карты — список карт неполный |
| [Donatello](https://unmatched.cards/umdb/decks/donatello) | Unmatched Adventures - Teenage Mutant Ninja Turtles | UmDb: список карт пуст — колода неполная |
| [Elektra](https://unmatched.cards/umdb/decks/elektra) | Hell's Kitchen | UmDb: в колоде 20 карт — список карт неполный |
| [George Washington](https://unmatched.cards/umdb/decks/george-washington) | Stars and Stripes | набор ещё не вышел или без даты выхода; UmDb: нет данных о герое; UmDb: список карт пуст — колода неполная |
| [John Henry](https://unmatched.cards/umdb/decks/john-henry) | Stars and Stripes | набор ещё не вышел или без даты выхода; UmDb: нет данных о герое; UmDb: список карт пуст — колода неполная |
| [Krang](https://unmatched.cards/umdb/decks/krang) | Shredder and Krang Hero Decks | UmDb: список карт пуст — колода неполная |
| [Leonardo](https://unmatched.cards/umdb/decks/leonardo) | Unmatched Adventures - Teenage Mutant Ninja Turtles | UmDb: список карт пуст — колода неполная |
| [Loki](https://unmatched.cards/umdb/decks/loki) | Battle of Legends, Volume Three | UmDb: нет данных о герое; UmDb: список карт пуст — колода неполная |
| [Michelangelo](https://unmatched.cards/umdb/decks/michelangelo) | Unmatched Adventures - Teenage Mutant Ninja Turtles | UmDb: список карт пуст — колода неполная |
| [Muhammad Ali](https://unmatched.cards/umdb/decks/muhammad-ali) | Muhammad Ali vs Bruce Lee | UmDb: список карт пуст — колода неполная |
| [Pandora](https://unmatched.cards/umdb/decks/pandora) | Battle of Legends, Volume Three | UmDb: нет данных о герое; карта «Zeus's Mischief»: боец "PANDORA" не распознан; UmDb: в колоде 2 карты — список карт неполный |
| [Raphael](https://unmatched.cards/umdb/decks/raphael) | Unmatched Adventures - Teenage Mutant Ninja Turtles | UmDb: список карт пуст — колода неполная |
| [Rosie the Riveter](https://unmatched.cards/umdb/decks/rosie-the-riveter) | Stars and Stripes | набор ещё не вышел или без даты выхода; UmDb: нет данных о герое; UmDb: список карт пуст — колода неполная |
| [Shredder](https://unmatched.cards/umdb/decks/shredder) | Shredder and Krang Hero Decks | UmDb: список карт пуст — колода неполная |
| [Wyatt Earp](https://unmatched.cards/umdb/decks/wyatt-earp) | Stars and Stripes | набор ещё не вышел или без даты выхода; UmDb: нет данных о герое; UmDb: список карт пуст — колода неполная |

## Как добавить или исправить героя

Положите JSON в `data/official/<slug>.json` в формате UmDb и запустите `umatch official`. Для анализа хватает чисел: тексты карт можно не заполнять.

```json
{
  "name": "Example Hero", "slug": "example-hero", "set": "Example Set", "setSlug": "example-set",
  "movement": 2, "special": "",
  "heroes":    [{"name": "Example Hero", "hp": 16, "attack_type": "melee", "quantity": 1}],
  "sidekicks": [{"name": "Helper", "hp": 6, "attack_type": "ranged", "quantity": 1}],
  "cards": [
    {"title": "Strike", "type": "attack",    "value": 4, "boost": 2, "quantity": 3, "characterName": "ANY"},
    {"title": "Parry",  "type": "defense",   "value": 3, "boost": 1, "quantity": 3, "characterName": "EXAMPLE HERO"},
    {"title": "Plan",   "type": "scheme",    "value": null, "boost": 3, "quantity": 2, "characterName": "ANY"}
  ]
}
```
