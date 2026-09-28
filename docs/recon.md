# Разведка unmatched.cards

**Статус: подтверждено.** 2026-09-28 команда `umatch recon` на вашей машине открыла 6 страниц
в headless Chrome (483 запроса) и проверила 9 эндпоинтов напрямую. Сырые ответы — в `data/recon/`,
фикстуры — в `testdata/fixtures/`, автоматический отчёт — в конце файла. Тексты страниц
Terms и Privacy я прочитал через инструмент загрузки: он получает JS-чанки сайта
`terms.9a613016.js` и `privacy.2860f11f.js` и пересказывает их.

## Итог коротко

| Вопрос | Ответ |
|---|---|
| Откуда данные | Собственный REST API на том же домене, `https://unmatched.cards/api/...`, JSON. Фронтенд — SPA на Vue |
| Нужен ли браузер | Нет. Все эндпоинты отвечают на прямой `GET` без cookie, авторизации и JavaScript |
| Firebase / GraphQL | Нет. Supabase используется только как хранилище картинок (`*.supabase.co/storage/...`) |
| Полный список колод | `GET /api/decks?sortBy=updated&sortDesc=true&perPage=N&currentPage=P&filter=` → `{decks, total}`. Колоды приходят **целиком**, с `deck_data` |
| Сколько колод | `total` = **24 107** на 28.09.2026 |
| Рейтинг | У колоды есть только `likes`. У записанных партий есть `rating` (1–5) и результат (см. ниже) |
| Официальные герои | **Есть на сайте**: `GET /api/db/decks` — 74 официальные колоды с картами (UmDb) |
| Реальные доли побед | `GET /api/games/grid` — матрица побед 61 официального героя (27 689 партий) |
| robots.txt | Нет: по адресу `/robots.txt` отдаётся HTML приложения (HTTP 200, `text/html`) |
| Условия использования | Запрета на автоматический сбор нет (подробности ниже) |
| Защита от ботов | Нет. Сервер — nginx, капчи и проверки браузера не встретилось |
| Кэширование | Нет `ETag`/`Last-Modified`, условные запросы (304) не работают |

## robots.txt и условия использования

- **robots.txt** отсутствует: сайт отдаёт на этот адрес HTML-страницу SPA. Ограничений для роботов нет.
  Сборщик всё равно проверяет robots.txt при каждом запуске и остановится, если запрет появится.
- **Terms** (`/terms`). Три положения: сайт вправе удалять пользовательский контент и аккаунты;
  сохранность данных не гарантируется; условия могут меняться. Про автоматический доступ,
  парсинг, API, лимиты и повторное использование контента в условиях **ничего нет**.
  Даты редакции нет.
- **Privacy** (`/privacy`): журналы сервера (IP, браузер, время), cookie, защита детей до 13 лет.
  Про сбор публичных данных тоже ничего нет.
- **Вывод:** формального запрета нет. Колоды при этом — творчество авторов, а Unmatched — товарный знак
  Restoration Games. Поэтому держимся ограничений проекта: личный анализ, без публикации
  и без зеркала, не больше 1 запроса в секунду.

## Эндпоинты

Проверено запросами (браузером и напрямую):

| Эндпоинт | Ответ | Заметки |
|---|---|---|
| `GET /api/decks?sortBy=&sortDesc=&perPage=&currentPage=&filter=` | `{decks: [колода…], total}` | Сортировка: `updated` (как на сайте), `likes`, `deck_name`, `creator`, `first_published`. `filter` — текстовый поиск (`deck:`, `user:`, кавычки, минус), есть ещё `tags`. Страница с 1 |
| `GET /api/decks/{id}` | колода + `versions[]` + `note` | `{id}` — ID колоды или ID версии |
| `GET /api/decks/{version_id}/games/summary` | `{total_games, victories, fighter_stats[]}` | Статистика партий версии |
| `GET /api/decks/{version_id}/games?sortBy=&sortDesc=&perPage=&currentPage=` | `{games: [...], total}` | Партии: `as`, `vs`, `won`, `rating`, `winner_hp`, `loser_hp`, `rounds`, `went_first`, `is_counted`, `played_on`, `board` |
| `GET /api/decks/{version_id}/comments` | массив комментариев | |
| `GET /api/games/grid` | `{labels[61], grid[61], total_games, …}` | Победы и партии в каждой паре официальных героев |
| `GET /api/db/decks` | `{decks[74], total}` | Официальные колоды: `name`, `slug`, `set`, `movement`, `special`, `heroes[{name, hp, attack_type, quantity}]`, `sidekicks[]`, `cards[]` |
| `GET /api/db/cards`, `/api/db/sets`, `/api/db/boards` | 652 карты, 26 наборов, поля | |
| `GET /api/tags` | массив из 3 661 тега | |
| `GET /api/posts?perPage=` | новости | |
| `GET /auth/current_user` | `{"username": null}` | Без входа |
| `GET /api/games` | **405** | Только запись партии (POST); общего списка партий нет |

Есть в коде сайта, но не проверялось: `/api/users/{username}/decks`, `/api/users/{username}/games`,
`/api/users/{username}/grid`, `/api/trackable_decks`, `/api/db/decks/{slug}`, `/api/db/cards/{slug}`,
`/api/decks/{id}/tags`, `/api/card_img/{id}/check_images`.

## Объём и скорость

- 24 107 колод. Одна колода в списке весит около 33 КБ (20 колод — 674 КБ), вся база в JSON — около 800 МБ.
  Сырые ответы храним сжатыми (gzip), это в 5–8 раз меньше.
- Список отвечает медленно: `perPage=5` — 21,8 с; одна колода — 0,35–1,3 с.
- Полный проход при `perPage=50` — около 480 запросов. Ориентировочно 2–4 часа, точнее покажет
  прогноз в логе сборщика. Запуск можно прерывать: он продолжится с того же места.
- Отдельный запрос на каждую колоду (24 тысячи запросов, почти 7 часов при 1 запросе/с) не нужен:
  список отдаёт колоды целиком.

## Идентификаторы и версии

- `id` = `family_id` — ID колоды (`pWdg`, `lDOM`, `5jGPM`, `5jBEXsA55e`).
- `version_id` — ID текущей версии (`-OGFDGG`, `42MIJM`), `version_name` — подпись автора.
- `42MIJM` — версия колоды `lDOM` («The Mandalorian»), а не отдельная колода.
- `/api/decks/{id}` возвращает историю `versions[]`: `{id, name, version_name, published, created_on, updated_on}`.
  В элементах списка истории нет.
- Партии ссылаются на **версию** колоды (`as.slug` = `version_id`), поэтому храним таблицу версий.

## Формат колоды

Полный пример — `testdata/fixtures/api_deck_pWdg.json` (Darth Vader, JackNorth). Поля верхнего уровня:
`id`, `family_id`, `version_id`, `version_name`, `name`, `user`, `likes`, `liked`, `tags[{name, slug}]`, `note`,
`bgg_link`, `created_on`, `updated_on`, `published_on`, `deck_first_published_on`, `published`,
`deck_published`, `deck_data`, а в ответе `/api/decks/{id}` — ещё `versions`.

`deck_data`: `name`, `appearance` (`cardbackUrl` и цвета), `hero` (`name`, `hp`, `move`, `isRanged`,
`specialAbility`), `sidekick` (`name`, `hp`, `quantity`, `isRanged`, `quote`), `extraCharacters[{hero, sidekick}]`,
`ruleCards[{title, content}]`, `cards[]`. Карта: `title`, `type` (`attack`/`defence`/`versatile`/`scheme`), `value`,
`boost`, `quantity`, `characterName`, `basicText`, `immediateText` («сразу»), `duringText` («во время боя»),
`afterText` («после боя»), `imageUrl`.

## Соответствие полей модели данных

| Модель | Поле | Откуда |
|---|---|---|
| Deck | id, url | `family_id`; `https://unmatched.cards/decks/{family_id}` |
| Deck | название, автор | `name`, `user` |
| Deck | язык | в API нет — определяем по текстам (en, ru, uk, es, fr, de, pt, it, nl, pl, hu, ja, ko, zh) |
| Deck | теги | `tags[].slug`, `tags[].name` |
| Deck | даты | `created_on`, `updated_on`, `published_on`, `deck_first_published_on` (RFC 1123, GMT, бывают `null`) |
| Deck | рейтинг, голоса | `likes`; оценки партий — см. «Рейтинг» |
| Deck | признак официальной | фанатские — из `/api/decks`, официальные — из `/api/db/decks` |
| Hero | имя, здоровье, движение, дальний бой, способность | `deck_data.hero.*`; у официальных `movement` на уровне колоды, `heroes[].attack_type` |
| Sidekick | имя, здоровье, количество, дальний бой | `deck_data.sidekick.*` |
| Card | название, тип, значение, boost, копии | `title`, `type`, `value`, `boost`, `quantity` |
| Card | кому доступна | `characterName` → любой / герой / помощник (нормализация ниже) |
| Card | эффект по моменту | `basicText`, `immediateText`, `duringText`, `afterText` |
| Card | картинка | `imageUrl` — сохраняем только ссылку |

## Рейтинг и голоса

У колоды нет оценки звёздами, только `likes`. Зато у каждой записанной партии есть `rating` (1–5, часто пусто)
и результат. Варианты для фазы 3:

1. **Лайки со сглаживанием** — доступны для всех колод без лишних запросов. Байесовское сглаживание
   по «лайкам в год с момента публикации», чтобы новая колода с парой лайков не вышла в лидеры.
2. **Средняя оценка партий (байесовская)** — это и есть «рейтинг с числом голосов». Но общего списка
   партий нет (`GET /api/games` → 405), нужен запрос `/api/decks/{version}/games` на каждую колоду.
   Для всех колод — около 7 часов; разумно ограничиться топом по лайкам или колодами с партиями.
3. **Доля побед** из `/games/summary` — те же затраты. Для официальных героев доли побед
   есть в одном запросе `/api/games/grid`.

## Официальные герои

`GET /api/db/decks` отдаёт 74 официальные колоды: здоровье, движение, дальний/ближний бой, помощников
и карты. Фаза 2 возьмёт их отсюда, ручной `data/official/` не нужен. Формат отличается от фанатского:
`movement` на уровне колоды, `heroes[]`/`sidekicks[]` с `attack_type` (`melee`/`ranged`) и `quantity`,
у карт — `slug` и `image`. Набор — поле `set`.

## Особенности данных

Выявлены на 27 настоящих колодах из фикстур. Все учтены в разборщике (`internal/parse`) и покрыты тестами.

- «Любой боец» пишут по-разному: `ANY`, `Any`, `ВСЕ`, `БУДЬ-ХТО` (укр.), `IEDER` (нидерл.).
- Имена на картах сокращают и пишут с ошибками: `CPT. AMERICA` у героя «Captain america», `MANDO` у «The Mandalorian»,
  `MR.BLACK` у «Mr. black», `OPTMUS PRIME`. Сопоставляем без регистра, пунктуации и артикля, по словам и префиксам.
- В именах бывают неразрывные пробелы и переводы строк (`"ONCE-LER  "`, `"Bodysnatchers\n"`).
- Заглушки помощника: `{name: "Sidekick", quantity: 0}`, `{name: ""}`, даже `{name: "vibranium shield", quantity: 0}`.
  Помощником считается только `quantity > 0`.
- `sidekick.hp = null` при `quantity > 1` (Stormtroopers ×3, Nurglings ×2): принимаем по 1 здоровью и отмечаем.
- Карт бывает не 30 (24, 31, 34, 40) — отмечаем.
- `extraCharacters` — дополнительные бойцы и формы (у Iron Man 4 «марки» с тем же War Machine).
- Если имя на карте не совпало ни с кем, а помощника нет (карты `CHARM` у The Knight), карта отнесена
  к герою с отметкой.
- Тексты карт бывают `null`, у схем `value = null`.
- Языки на первой странице списка: английский, русский, украинский, испанский, венгерский, нидерландский.

## Решения для сборщика (фаза 1)

1. Только `net/http` к `/api/...`. Chrome нужен лишь для `umatch recon`.
2. Проход по `/api/decks` с сортировкой `updated` по убыванию: новые и изменённые колоды идут первыми.
   Инкрементальный запуск останавливается, когда пошли страницы без изменений.
3. Признак изменения — `version_id` + `updated_on`. Лайки обновляются у всех колод, попавших в проход.
4. Сырые ответы хранятся как есть, сжатыми. История — по одной записи на версию колоды.
5. 1 запрос/с, таймаут 120 с. Если страница не грузится (таймаут или 5xx), её размер уменьшается вдвое.
   При 429 соблюдается Retry-After, при капче сбор останавливается.

<!-- recon:auto:start -->
## Автоматический отчёт `umatch recon`

Сгенерирован 2026-09-28 12:31 EEST. Сайт: https://unmatched.cards. User-Agent: `umatch/0.1.0 (personal Unmatched fan-deck balance analysis; max 1 req/s)`.

### Защита от ботов

Признаков капчи или проверки браузера не найдено.

### robots.txt

- Адрес: https://unmatched.cards/robots.txt, HTTP 200, Content-Type `text/html; charset=UTF-8`
- Вывод: по адресу /robots.txt сайт отдаёт HTML-страницу приложения (SPA): файла robots.txt нет, ограничений для роботов нет

### Ссылки на правовые и справочные страницы

- [get in touch](https://unmatched.cards/contact)
- [Privacy](https://unmatched.cards/privacy)
- [Terms](https://unmatched.cards/terms)

Текст этих страниц нужно прочитать человеку: автоматически условия не интерпретируются.

### Признаки бэкенда

- REST API сайта
- Supabase

### Эндпоинты с данными (браузер)

| Метод | Хост | Шаблон | Тип | Статусы | MIME | Раз | Страницы |
|---|---|---|---|---|---|---|---|
| GET | unmatched.cards | `/auth/current_user` | тот же домен | 200 | application/json | 8 | /, /decks, /decks/pWdg, /decks/42MIJM, /umdb/decks, /results |
| GET | unmatched.cards | `/api/db/decks` | REST API сайта | 200 | application/json | 6 | /, /decks, /decks/pWdg, /decks/42MIJM, /umdb/decks, /results |
| GET | unmatched.cards | `/api/db/cards` | REST API сайта | 200 | application/json | 6 | /, /decks, /decks/pWdg, /decks/42MIJM, /umdb/decks, /results |
| GET | unmatched.cards | `/api/db/sets` | REST API сайта | 200 | application/json | 6 | /, /decks, /decks/pWdg, /decks/42MIJM, /umdb/decks, /results |
| GET | unmatched.cards | `/api/db/boards` | REST API сайта | 200 | application/json | 6 | /, /decks, /decks/pWdg, /decks/42MIJM, /umdb/decks, /results |
| GET | unmatched.cards | `/api/decks?perPage=` | REST API сайта | 200 | application/json | 6 | /, /decks, /decks/pWdg, /decks/42MIJM, /umdb/decks, /results |
| GET | unmatched.cards | `/api/posts?perPage=` | REST API сайта | 200 | application/json | 1 | / |
| GET | unmatched.cards | `/api/tags` | REST API сайта | 200 | application/json | 3 | /decks, /decks/pWdg, /decks/42MIJM |
| GET | unmatched.cards | `/api/decks?currentPage=&filter=&perPage=&sortBy=&sortDesc=` | REST API сайта | 200 | application/json | 1 | /decks |
| GET | unmatched.cards | `/api/decks/{id}` | REST API сайта | 200 | application/json | 4 | /decks/pWdg, /decks/42MIJM |
| GET | unmatched.cards | `/api/card_img/-OGFDGG/check_images` | REST API сайта | 200 | application/json | 1 | /decks/pWdg |
| GET | unmatched.cards | `/api/decks/{id}/games/summary` | REST API сайта | 200 | application/json | 2 | /decks/pWdg, /decks/42MIJM |
| GET | unmatched.cards | `/api/decks/{id}/comments` | REST API сайта | 200 | application/json | 2 | /decks/pWdg, /decks/42MIJM |
| GET | unmatched.cards | `/api/decks/{id}/games?currentPage=&perPage=&sortBy=&sortDesc=` | REST API сайта | 200 | application/json | 2 | /decks/pWdg, /decks/42MIJM |
| GET | unmatched.cards | `/api/card_img/{id}/check_images` | REST API сайта | 200 | application/json | 1 | /decks/42MIJM |
| GET | unmatched.cards | `/api/games/grid` | REST API сайта | 200 | application/json | 1 | /results |

### Страницы

#### `/`

- Заголовок: "Dashboard | Unmatched Maker"; итоговый адрес: https://unmatched.cards/; HTTP документа: 200; длина видимого текста: 6923
- Всего запросов: 71 (Document: 1, Image: 4, Other: 51, Script: 5, Stylesheet: 3, XHR: 7)

| # | Метод | URL | Статус | MIME | Байт | Тело |
|---|---|---|---|---|---|---|
| 55 | GET | `https://unmatched.cards/auth/current_user` | 200 | application/json | 104 | data/recon/pages/root/055_unmatched.cards_auth_current_user.json |
| 56 | GET | `https://unmatched.cards/api/db/decks` | 200 | application/json | 56510 | data/recon/pages/root/056_unmatched.cards_api_db_decks.json |
| 57 | GET | `https://unmatched.cards/api/db/cards` | 200 | application/json | 41415 | data/recon/pages/root/057_unmatched.cards_api_db_cards.json |
| 58 | GET | `https://unmatched.cards/api/db/sets` | 200 | application/json | 3493 | data/recon/pages/root/058_unmatched.cards_api_db_sets.json |
| 59 | GET | `https://unmatched.cards/api/db/boards` | 200 | application/json | 2084 | data/recon/pages/root/059_unmatched.cards_api_db_boards.json |
| 60 | GET | `https://unmatched.cards/api/decks?perPage=1` | 200 | application/json | 1395 | data/recon/pages/root/060_unmatched.cards_api_decks_perPage_1.json |
| 67 | GET | `https://unmatched.cards/api/posts?perPage=6` | 200 | application/json | 3466 | data/recon/pages/root/067_unmatched.cards_api_posts_perPage_6.json |

#### `/decks`

- Заголовок: "Fan Decks | Unmatched Maker"; итоговый адрес: https://unmatched.cards/decks; HTTP документа: 200; длина видимого текста: 3011
- Всего запросов: 87 (Document: 1, Image: 22, Other: 50, Script: 4, Stylesheet: 2, XHR: 8)

| # | Метод | URL | Статус | MIME | Байт | Тело |
|---|---|---|---|---|---|---|
| 126 | GET | `https://unmatched.cards/auth/current_user` | 200 | application/json | 104 | data/recon/pages/decks/126_unmatched.cards_auth_current_user.json |
| 127 | GET | `https://unmatched.cards/api/db/decks` | 200 | application/json | 56510 | data/recon/pages/decks/127_unmatched.cards_api_db_decks.json |
| 128 | GET | `https://unmatched.cards/api/db/cards` | 200 | application/json | 41415 | data/recon/pages/decks/128_unmatched.cards_api_db_cards.json |
| 129 | GET | `https://unmatched.cards/api/db/sets` | 200 | application/json | 3493 | data/recon/pages/decks/129_unmatched.cards_api_db_sets.json |
| 130 | GET | `https://unmatched.cards/api/db/boards` | 200 | application/json | 2084 | data/recon/pages/decks/130_unmatched.cards_api_db_boards.json |
| 131 | GET | `https://unmatched.cards/api/decks?perPage=1` | 200 | application/json | 1395 | data/recon/pages/decks/131_unmatched.cards_api_decks_perPage_1.json |
| 135 | GET | `https://unmatched.cards/api/tags` | 200 | application/json | 46240 | data/recon/pages/decks/135_unmatched.cards_api_tags.json |
| 136 | GET | `https://unmatched.cards/api/decks?sortBy=updated&sortDesc=true&perPage=20&currentPage=1&filter=` | 200 | application/json | 410931 | data/recon/pages/decks/136_unmatched.cards_api_decks_sortBy_updated_sortDesc_true_perPage_20_currentPage_1_filter.json |

#### `/decks/pWdg`

- Заголовок: "Darth Vader by JackNorth | Fan Decks | UmDb | Unmatched Maker"; итоговый адрес: https://unmatched.cards/decks/pWdg/versions/-OGFDGG; HTTP документа: 200; длина видимого текста: 17929
- Всего запросов: 96 (Document: 1, Font: 3, Image: 17, Other: 50, Script: 7, Stylesheet: 4, XHR: 14)

| # | Метод | URL | Статус | MIME | Байт | Тело |
|---|---|---|---|---|---|---|
| 213 | GET | `https://unmatched.cards/auth/current_user` | 200 | application/json | 104 | data/recon/pages/decks_pWdg/213_unmatched.cards_auth_current_user.json |
| 214 | GET | `https://unmatched.cards/api/db/decks` | 200 | application/json | 56510 | data/recon/pages/decks_pWdg/214_unmatched.cards_api_db_decks.json |
| 215 | GET | `https://unmatched.cards/api/db/cards` | 200 | application/json | 41415 | data/recon/pages/decks_pWdg/215_unmatched.cards_api_db_cards.json |
| 216 | GET | `https://unmatched.cards/api/db/sets` | 200 | application/json | 3493 | data/recon/pages/decks_pWdg/216_unmatched.cards_api_db_sets.json |
| 217 | GET | `https://unmatched.cards/api/db/boards` | 200 | application/json | 2084 | data/recon/pages/decks_pWdg/217_unmatched.cards_api_db_boards.json |
| 218 | GET | `https://unmatched.cards/api/decks?perPage=1` | 200 | application/json | 1395 | data/recon/pages/decks_pWdg/218_unmatched.cards_api_decks_perPage_1.json |
| 227 | GET | `https://unmatched.cards/api/decks/pWdg` | 200 | application/json | 2312 | data/recon/pages/decks_pWdg/227_unmatched.cards_api_decks_pWdg.json |
| 228 | GET | `https://unmatched.cards/api/tags` | 200 | application/json | 46240 | data/recon/pages/decks_pWdg/228_unmatched.cards_api_tags.json |
| 229 | GET | `https://unmatched.cards/auth/current_user` | 200 | application/json | 104 | data/recon/pages/decks_pWdg/229_unmatched.cards_auth_current_user.json |
| 248 | GET | `https://unmatched.cards/api/card_img/-OGFDGG/check_images` | 200 | application/json | 88 | data/recon/pages/decks_pWdg/248_unmatched.cards_api_card_img_-OGFDGG_check_images.json |
| 251 | GET | `https://unmatched.cards/api/decks/-OGFDGG/games/summary` | 200 | application/json | 137 | data/recon/pages/decks_pWdg/251_unmatched.cards_api_decks_-OGFDGG_games_summary.json |
| 252 | GET | `https://unmatched.cards/api/decks/-OGFDGG/comments` | 200 | application/json | 3251 | data/recon/pages/decks_pWdg/252_unmatched.cards_api_decks_-OGFDGG_comments.json |
| 253 | GET | `https://unmatched.cards/api/decks/-OGFDGG/games?sortBy=&sortDesc=false&perPage=10&currentPage=1` | 200 | application/json | 109 | data/recon/pages/decks_pWdg/253_unmatched.cards_api_decks_-OGFDGG_games_sortBy_sortDesc_false_perPage_10_currentPage_1.json |
| 254 | GET | `https://unmatched.cards/api/decks/-OGFDGG` | 200 | application/json | 2312 | data/recon/pages/decks_pWdg/254_unmatched.cards_api_decks_-OGFDGG.json |

#### `/decks/42MIJM`

- Заголовок: "The Mandalorian by msw7c | Fan Decks | UmDb | Unmatched Maker"; итоговый адрес: https://unmatched.cards/decks/lDOM/versions/42MIJM; HTTP документа: 200; длина видимого текста: 17986
- Всего запросов: 99 (Document: 1, Font: 3, Image: 20, Other: 50, Script: 7, Stylesheet: 4, XHR: 14)

| # | Метод | URL | Статус | MIME | Байт | Тело |
|---|---|---|---|---|---|---|
| 309 | GET | `https://unmatched.cards/auth/current_user` | 200 | application/json | 104 | data/recon/pages/decks_42MIJM/309_unmatched.cards_auth_current_user.json |
| 310 | GET | `https://unmatched.cards/api/db/decks` | 200 | application/json | 56510 | data/recon/pages/decks_42MIJM/310_unmatched.cards_api_db_decks.json |
| 311 | GET | `https://unmatched.cards/api/db/cards` | 200 | application/json | 41415 | data/recon/pages/decks_42MIJM/311_unmatched.cards_api_db_cards.json |
| 312 | GET | `https://unmatched.cards/api/db/sets` | 200 | application/json | 3493 | data/recon/pages/decks_42MIJM/312_unmatched.cards_api_db_sets.json |
| 313 | GET | `https://unmatched.cards/api/db/boards` | 200 | application/json | 2084 | data/recon/pages/decks_42MIJM/313_unmatched.cards_api_db_boards.json |
| 314 | GET | `https://unmatched.cards/api/decks?perPage=1` | 200 | application/json | 1395 | data/recon/pages/decks_42MIJM/314_unmatched.cards_api_decks_perPage_1.json |
| 323 | GET | `https://unmatched.cards/api/decks/42MIJM` | 200 | application/json | 2196 | data/recon/pages/decks_42MIJM/323_unmatched.cards_api_decks_42MIJM.json |
| 324 | GET | `https://unmatched.cards/api/tags` | 200 | application/json | 46240 | data/recon/pages/decks_42MIJM/324_unmatched.cards_api_tags.json |
| 325 | GET | `https://unmatched.cards/auth/current_user` | 200 | application/json | 105 | data/recon/pages/decks_42MIJM/325_unmatched.cards_auth_current_user.json |
| 347 | GET | `https://unmatched.cards/api/card_img/42MIJM/check_images` | 200 | application/json | 88 | data/recon/pages/decks_42MIJM/347_unmatched.cards_api_card_img_42MIJM_check_images.json |
| 349 | GET | `https://unmatched.cards/api/decks/42MIJM/games/summary` | 200 | application/json | 268 | data/recon/pages/decks_42MIJM/349_unmatched.cards_api_decks_42MIJM_games_summary.json |
| 350 | GET | `https://unmatched.cards/api/decks/42MIJM/comments` | 200 | application/json | 3415 | data/recon/pages/decks_42MIJM/350_unmatched.cards_api_decks_42MIJM_comments.json |
| 351 | GET | `https://unmatched.cards/api/decks/42MIJM/games?sortBy=&sortDesc=false&perPage=10&currentPage=1` | 200 | application/json | 1377 | data/recon/pages/decks_42MIJM/351_unmatched.cards_api_decks_42MIJM_games_sortBy_sortDesc_false_perPage_10_currentPage_1.json |
| 352 | GET | `https://unmatched.cards/api/decks/42MIJM` | 200 | application/json | 2196 | data/recon/pages/decks_42MIJM/352_unmatched.cards_api_decks_42MIJM.json |

#### `/umdb/decks`

- Заголовок: "Decks | UmDb | Unmatched Maker"; итоговый адрес: https://unmatched.cards/umdb/decks; HTTP документа: 200; длина видимого текста: 3470
- Всего запросов: 66 (Document: 1, Image: 3, Other: 50, Script: 4, Stylesheet: 2, XHR: 6)

| # | Метод | URL | Статус | MIME | Байт | Тело |
|---|---|---|---|---|---|---|
| 408 | GET | `https://unmatched.cards/auth/current_user` | 200 | application/json | 104 | data/recon/pages/umdb_decks/408_unmatched.cards_auth_current_user.json |
| 409 | GET | `https://unmatched.cards/api/db/decks` | 200 | application/json | 56510 | data/recon/pages/umdb_decks/409_unmatched.cards_api_db_decks.json |
| 410 | GET | `https://unmatched.cards/api/db/cards` | 200 | application/json | 41415 | data/recon/pages/umdb_decks/410_unmatched.cards_api_db_cards.json |
| 411 | GET | `https://unmatched.cards/api/db/sets` | 200 | application/json | 3493 | data/recon/pages/umdb_decks/411_unmatched.cards_api_db_sets.json |
| 412 | GET | `https://unmatched.cards/api/db/boards` | 200 | application/json | 2084 | data/recon/pages/umdb_decks/412_unmatched.cards_api_db_boards.json |
| 413 | GET | `https://unmatched.cards/api/decks?perPage=1` | 200 | application/json | 1395 | data/recon/pages/umdb_decks/413_unmatched.cards_api_decks_perPage_1.json |

#### `/results`

- Заголовок: "All Results | Unmatched Maker"; итоговый адрес: https://unmatched.cards/results; HTTP документа: 200; длина видимого текста: 30924
- Всего запросов: 64 (Document: 1, Image: 1, Other: 50, Script: 3, Stylesheet: 2, XHR: 7)

| # | Метод | URL | Статус | MIME | Байт | Тело |
|---|---|---|---|---|---|---|
| 474 | GET | `https://unmatched.cards/auth/current_user` | 200 | application/json | 104 | data/recon/pages/results/474_unmatched.cards_auth_current_user.json |
| 475 | GET | `https://unmatched.cards/api/db/decks` | 200 | application/json | 56510 | data/recon/pages/results/475_unmatched.cards_api_db_decks.json |
| 476 | GET | `https://unmatched.cards/api/db/cards` | 200 | application/json | 41415 | data/recon/pages/results/476_unmatched.cards_api_db_cards.json |
| 477 | GET | `https://unmatched.cards/api/db/sets` | 200 | application/json | 3493 | data/recon/pages/results/477_unmatched.cards_api_db_sets.json |
| 478 | GET | `https://unmatched.cards/api/db/boards` | 200 | application/json | 2084 | data/recon/pages/results/478_unmatched.cards_api_db_boards.json |
| 479 | GET | `https://unmatched.cards/api/decks?perPage=1` | 200 | application/json | 1395 | data/recon/pages/results/479_unmatched.cards_api_decks_perPage_1.json |
| 482 | GET | `https://unmatched.cards/api/games/grid` | 200 | application/json | 17923 | data/recon/pages/results/482_unmatched.cards_api_games_grid.json |

### Прямые запросы к API без браузера

#### колода pWdg

- `GET https://unmatched.cards/api/decks/pWdg` → HTTP 200, `application/json`, 7016 байт, 1343 мс, попыток: 1
- Верхний уровень: объект: bgg_link, created_on, deck_data, deck_first_published_on, deck_published, family_id, id, liked, likes, name, note, published, published_on, tags, updated_on, user, version_id, version_name, versions
- `Server: nginx`
- `Vary: Accept-Encoding`
- Условные запросы: нет ETag и Last-Modified — условные запросы невозможны, изменения определяем по полям updated_on/version_id
- Сырой ответ: `data/recon/probes/01_api_decks_pWdg.json`

<details><summary>Структура JSON (63 путей)</summary>

| Путь | Тип | Пример |
|---|---|---|
| `bgg_link` | null |  |
| `created_on` | string | "Sun, 03 Sep 2023 01:20:57 GMT" |
| `deck_data` | object | {7 полей} |
| `deck_data.appearance` | object | {5 полей} |
| `deck_data.appearance.borderColour` | string | "#ff0000" |
| `deck_data.appearance.cardbackUrl` | string | "https://i.imgur.com/xEKFZSN.png" |
| `deck_data.appearance.highlightColour` | string | "#121212" |
| `deck_data.appearance.isPNP` | bool | false |
| `deck_data.appearance.patternName` | string | "Death Star" |
| `deck_data.cards` | array | [12 эл.] |
| `deck_data.cards[]` | object | {11 полей} |
| `deck_data.cards[].afterText` | null \| string | "" |
| `deck_data.cards[].basicText` | string | "" |
| `deck_data.cards[].boost` | number | 2 |
| `deck_data.cards[].characterName` | string | "ANY" |
| `deck_data.cards[].duringText` | null \| string | "" |
| `deck_data.cards[].imageUrl` | string | "https://i.imgur.com/M7LeT2W.png" |
| `deck_data.cards[].immediateText` | null \| string | "Cancel all effects on your opponent's card." |
| `deck_data.cards[].quantity` | number | 3 |
| `deck_data.cards[].title` | string | "Feint" |
| `deck_data.cards[].type` | string | "versatile" |
| `deck_data.cards[].value` | null \| number | 2 |
| `deck_data.extraCharacters` | array | [0 эл.] |
| `deck_data.hero` | object | {5 полей} |
| `deck_data.hero.hp` | number | 18 |
| `deck_data.hero.isRanged` | bool | false |
| `deck_data.hero.move` | number | 2 |
| `deck_data.hero.name` | string | "DARTH VADER" |
| `deck_data.hero.specialAbility` | string | "When Darth Vader would be dealt damage, you may discard any …" |
| `deck_data.name` | string | "" |
| `deck_data.ruleCards` | array | [0 эл.] |
| `deck_data.sidekick` | object | {5 полей} |
| `deck_data.sidekick.hp` | null |  |
| `deck_data.sidekick.isRanged` | bool | true |
| `deck_data.sidekick.name` | string | "STORMTROOPERS" |
| `deck_data.sidekick.quantity` | number | 3 |
| `deck_data.sidekick.quote` | null |  |
| `deck_first_published_on` | string | "Fri, 29 Jan 2021 18:05:18 GMT" |
| `deck_published` | bool | true |
| `family_id` | string | "pWdg" |
| `id` | string | "pWdg" |
| `liked` | bool | false |
| `likes` | number | 41 |
| `name` | string | "Darth Vader" |
| `note` | string | "V1.0 - Calling this one complete. The Power of the Dark Side…" |
| `published` | bool | true |
| `published_on` | string | "Sun, 03 Sep 2023 01:21:05 GMT" |
| `tags` | array | [4 эл.] |
| `tags[]` | object | {2 полей} |
| `tags[].name` | string | "Melee Hero" |
| `tags[].slug` | string | "melee-hero" |
| `updated_on` | string | "Sun, 03 Sep 2023 03:31:09 GMT" |
| `user` | string | "JackNorth" |
| `version_id` | string | "-OGFDGG" |
| `version_name` | string | "v1.04" |
| `versions` | array | [8 эл.] |
| `versions[]` | object | {6 полей} |
| `versions[].created_on` | string | "Sun, 03 Sep 2023 01:20:57 GMT" |
| `versions[].id` | string | "-OGFDGG" |
| `versions[].name` | string | "Darth Vader" |
| `versions[].published` | bool | true |
| `versions[].updated_on` | string | "Sun, 03 Sep 2023 03:31:09 GMT" |
| `versions[].version_name` | string | "v1.04" |

</details>

#### колода 42MIJM

- `GET https://unmatched.cards/api/decks/42MIJM` → HTTP 200, `application/json`, 6697 байт, 353 мс, попыток: 1
- Верхний уровень: объект: bgg_link, created_on, deck_data, deck_first_published_on, deck_published, family_id, id, liked, likes, name, note, published, published_on, tags, updated_on, user, version_id, version_name, versions
- `Server: nginx`
- `Vary: Accept-Encoding`
- Сырой ответ: `data/recon/probes/02_api_decks_42MIJM.json`

<details><summary>Структура JSON (63 путей)</summary>

| Путь | Тип | Пример |
|---|---|---|
| `bgg_link` | null |  |
| `created_on` | string | "Sat, 15 Aug 2020 23:44:24 GMT" |
| `deck_data` | object | {7 полей} |
| `deck_data.appearance` | object | {5 полей} |
| `deck_data.appearance.borderColour` | string | "#408080" |
| `deck_data.appearance.cardbackUrl` | string | "https://i.imgur.com/Hl5FPM6.png" |
| `deck_data.appearance.highlightColour` | string | "#408080" |
| `deck_data.appearance.isPNP` | bool | false |
| `deck_data.appearance.patternName` | string | "Signal" |
| `deck_data.cards` | array | [15 эл.] |
| `deck_data.cards[]` | object | {11 полей} |
| `deck_data.cards[].afterText` | null \| string | "If you won the combat, choose 1 effect, then shuffle your de…" |
| `deck_data.cards[].basicText` | string | "" |
| `deck_data.cards[].boost` | number | 2 |
| `deck_data.cards[].characterName` | string | "MANDO" |
| `deck_data.cards[].duringText` | null \| string | "" |
| `deck_data.cards[].imageUrl` | string | " https://i.imgur.com/NwHhdJU.png" |
| `deck_data.cards[].immediateText` | null \| string | "" |
| `deck_data.cards[].quantity` | number | 3 |
| `deck_data.cards[].title` | string | "I CAN BRING YOU IN WARM..." |
| `deck_data.cards[].type` | string | "attack" |
| `deck_data.cards[].value` | null \| number | 3 |
| `deck_data.extraCharacters` | array | [0 эл.] |
| `deck_data.hero` | object | {5 полей} |
| `deck_data.hero.hp` | number | 14 |
| `deck_data.hero.isRanged` | bool | true |
| `deck_data.hero.move` | number | 2 |
| `deck_data.hero.name` | string | "The Mandalorian" |
| `deck_data.hero.specialAbility` | string | "When the Mandalorian plays a card as defense, add 1 to its v…" |
| `deck_data.name` | string | "" |
| `deck_data.ruleCards` | array | [0 эл.] |
| `deck_data.sidekick` | object | {5 полей} |
| `deck_data.sidekick.hp` | number | 5 |
| `deck_data.sidekick.isRanged` | bool | true |
| `deck_data.sidekick.name` | string | "The Child" |
| `deck_data.sidekick.quantity` | number | 1 |
| `deck_data.sidekick.quote` | null |  |
| `deck_first_published_on` | null |  |
| `deck_published` | bool | true |
| `family_id` | string | "lDOM" |
| `id` | string | "lDOM" |
| `liked` | bool | false |
| `likes` | number | 148 |
| `name` | string | "The Mandalorian" |
| `note` | string | "Partial credit for this fan deck goes to BGG user @RomanFarr…" |
| `published` | bool | true |
| `published_on` | null |  |
| `tags` | array | [7 эл.] |
| `tags[]` | object | {2 полей} |
| `tags[].name` | string | "TV" |
| `tags[].slug` | string | "tv" |
| `updated_on` | string | "Sat, 27 Feb 2021 14:27:09 GMT" |
| `user` | string | "msw7c" |
| `version_id` | string | "42MIJM" |
| `version_name` | string | "Version 1.1" |
| `versions` | array | [2 эл.] |
| `versions[]` | object | {6 полей} |
| `versions[].created_on` | string | "Sat, 27 Feb 2021 15:14:25 GMT" |
| `versions[].id` | string | "B4ZIGdn" |
| `versions[].name` | string | "The Mandalorian" |
| `versions[].published` | bool | true |
| `versions[].updated_on` | string | "Sat, 27 Feb 2021 15:15:01 GMT" |
| `versions[].version_name` | string | "Version 1.2" |

</details>

#### список, запрос 1

- `GET https://unmatched.cards/api/decks?perPage=5` → HTTP 200, `application/json`, 24631 байт, 21789 мс, попыток: 1
- Верхний уровень: объект: decks, total
- `Server: nginx`
- `Vary: Accept-Encoding`
- Сырой ответ: `data/recon/probes/03_api_decks_perPage_5.json`

<details><summary>Структура JSON (51 путей)</summary>

| Путь | Тип | Пример |
|---|---|---|
| `decks` | array | [5 эл.] |
| `decks[]` | object | {18 полей} |
| `decks[].bgg_link` | null |  |
| `decks[].created_on` | string | "Fri, 21 Aug 2020 06:19:02 GMT" |
| `decks[].deck_data` | object | {4 полей} |
| `decks[].deck_data.appearance` | object | {4 полей} |
| `decks[].deck_data.appearance.borderColour` | string | "#bfd6be" |
| `decks[].deck_data.appearance.highlightColour` | string | "#e1454a" |
| `decks[].deck_data.appearance.isPNP` | bool | false |
| `decks[].deck_data.appearance.patternName` | string | "Stripes" |
| `decks[].deck_data.cards` | array | [13 эл.] |
| `decks[].deck_data.cards[]` | object | {11 полей} |
| `decks[].deck_data.cards[].afterText` | null \| string | "" |
| `decks[].deck_data.cards[].basicText` | null \| string | "" |
| `decks[].deck_data.cards[].boost` | number | 2 |
| `decks[].deck_data.cards[].characterName` | string | "Any" |
| `decks[].deck_data.cards[].duringText` | null \| string | "" |
| `decks[].deck_data.cards[].imageUrl` | string | "https://i.imgur.com/weBOgUe.png" |
| `decks[].deck_data.cards[].immediateText` | null \| string | "Cancel all effects on your opponent's card." |
| `decks[].deck_data.cards[].quantity` | number | 3 |
| `decks[].deck_data.cards[].title` | string | "feint" |
| `decks[].deck_data.cards[].type` | string | "versatile" |
| `decks[].deck_data.cards[].value` | number | 2 |
| `decks[].deck_data.hero` | object | {5 полей} |
| `decks[].deck_data.hero.hp` | number | 13 |
| `decks[].deck_data.hero.isRanged` | bool | true |
| `decks[].deck_data.hero.move` | number | 2 |
| `decks[].deck_data.hero.name` | string | "Frylock" |
| `decks[].deck_data.hero.specialAbility` | string | "If Frylock and Meatwad start the turn adjacent to each other…" |
| `decks[].deck_data.sidekick` | object | {5 полей} |
| `decks[].deck_data.sidekick.hp` | number | 8 |
| `decks[].deck_data.sidekick.isRanged` | bool | false |
| `decks[].deck_data.sidekick.name` | string | "Meatwad" |
| `decks[].deck_data.sidekick.quantity` | number | 1 |
| `decks[].deck_data.sidekick.quote` | string | "I work best alone" |
| `decks[].deck_first_published_on` | null |  |
| `decks[].deck_published` | bool | true |
| `decks[].family_id` | string | "perZ" |
| `decks[].id` | string | "perZ" |
| `decks[].liked` | bool | false |
| `decks[].likes` | number | 8 |
| `decks[].name` | string | "Frylock" |
| `decks[].note` | string | "" |
| `decks[].published` | bool | true |
| `decks[].published_on` | null |  |
| `decks[].tags` | array | [0 эл.] |
| `decks[].updated_on` | string | "Fri, 21 Aug 2020 17:44:07 GMT" |
| `decks[].user` | string | "uplankton" |
| `decks[].version_id` | string | "2oWcb3" |
| `decks[].version_name` | string | "Initial version" |
| `total` | number | 24107 |

</details>

#### найденный эндпоинт

- `GET https://unmatched.cards/api/db/decks` → HTTP 200, `application/json`, 431476 байт, 1561 мс, попыток: 1
- Верхний уровень: объект: decks, total
- `Server: nginx`
- `Vary: Accept-Encoding`
- Сырой ответ: `data/recon/probes/04_api_db_decks.json`

<details><summary>Структура JSON (45 путей)</summary>

| Путь | Тип | Пример |
|---|---|---|
| `decks` | array | [74 эл.] |
| `decks[]` | object | {11 полей} |
| `decks[].cards` | array | [11 эл.] |
| `decks[].cards[]` | object | {15 полей} |
| `decks[].cards[].afterText` | null \| string | "Draw 1 card. Then, if you have 4 or more cards in your hand,…" |
| `decks[].cards[].basicText` | null \| string | "Draw 2 cards. Then, you may spend an additional action to dr…" |
| `decks[].cards[].boost` | number | 2 |
| `decks[].cards[].card_notes` | null \| string | "Each copy of INTO THE WOODS has one of the three symbols on …" |
| `decks[].cards[].characterName` | string | "MS. MARVEL" |
| `decks[].cards[].deck_card_notes` | null \| string | "The card is [Eat Me](/umdb/cards/eat-me) from [Alice](/umdb/…" |
| `decks[].cards[].duringText` | null \| string | "If Ms. Marvel's space shares no zones with the opposing figh…" |
| `decks[].cards[].image` | null \| string | "https://static.unmatched.cards/images/umdb/decks/ms-marvel/b…" |
| `decks[].cards[].immediateText` | null \| string | "Cancel all effects on your opponent's card." |
| `decks[].cards[].other_decks` | array | [0 эл.] |
| `decks[].cards[].other_decks[]` | object | {2 полей} |
| `decks[].cards[].other_decks[].name` | string | "Alice" |
| `decks[].cards[].other_decks[].slug` | string | "alice" |
| `decks[].cards[].quantity` | number | 3 |
| `decks[].cards[].slug` | string | "big-wind-up" |
| `decks[].cards[].title` | string | "Big Wind Up" |
| `decks[].cards[].type` | string | "attack" |
| `decks[].cards[].value` | null \| number | 4 |
| `decks[].heroes` | array | [1 эл.] |
| `decks[].heroes[]` | object | {5 полей} |
| `decks[].heroes[].attack_type` | string | "melee" |
| `decks[].heroes[].hp` | number | 14 |
| `decks[].heroes[].name` | string | "Ms. Marvel" |
| `decks[].heroes[].quantity` | number | 1 |
| `decks[].heroes[].slug` | string | "ms_marvel" |
| `decks[].movement` | null \| number | 2 |
| `decks[].name` | string | "Ms. Marvel" |
| `decks[].notes` | null \| string | "When you BLIND BOOST, you discard the top card of your deck …" |
| `decks[].quote` | null \| string | "A hero is just somebody who tries to do the right thing even…" |
| `decks[].set` | string | "Teen Spirit" |
| `decks[].setSlug` | string | "teen-spirit" |
| `decks[].sidekicks` | array | [0 эл.] |
| `decks[].sidekicks[]` | object | {5 полей} |
| `decks[].sidekicks[].attack_type` | string | "melee" |
| `decks[].sidekicks[].hp` | number | 1 |
| `decks[].sidekicks[].name` | string | "Harpies" |
| `decks[].sidekicks[].quantity` | number | 3 |
| `decks[].sidekicks[].slug` | string | "harpies" |
| `decks[].slug` | string | "ms-marvel" |
| `decks[].special` | null \| string | "STRETCHY\r At the start of your turn, you may move Ms. Marvel…" |
| `total` | number | 74 |

</details>

#### найденный эндпоинт

- `GET https://unmatched.cards/api/db/cards` → HTTP 200, `application/json`, 304200 байт, 1063 мс, попыток: 1
- Верхний уровень: объект: cards, total
- `Server: nginx`
- `Vary: Accept-Encoding`
- Сырой ответ: `data/recon/probes/05_api_db_cards.json`

<details><summary>Структура JSON (20 путей)</summary>

| Путь | Тип | Пример |
|---|---|---|
| `cards` | array | [652 эл.] |
| `cards[]` | object | {10 полей} |
| `cards[].afterText` | null \| string | "Draw 1 card. Move 1 fog token up to 2 spaces, then your oppo…" |
| `cards[].basicText` | null \| string | "Recover 1 health. Remove Invisible Man from the board. At th…" |
| `cards[].decks` | array | [1 эл.] |
| `cards[].decks[]` | object | {6 полей} |
| `cards[].decks[].boost` | number | 1 |
| `cards[].decks[].characterName` | string | "INVISIBLE MAN" |
| `cards[].decks[].image` | null \| string | "https://static.unmatched.cards/images/umdb/decks/invisible-m…" |
| `cards[].decks[].name` | string | "Invisible Man" |
| `cards[].decks[].quantity` | number | 3 |
| `cards[].decks[].slug` | string | "invisible-man" |
| `cards[].duringText` | null \| string | "Ignore the value of your opponent's card." |
| `cards[].immediateText` | null \| string | "The value of your opponent's attack or defense is 0 and cann…" |
| `cards[].notes` | null \| string | "Even though the card text says _abilities_, the intention is…" |
| `cards[].slug` | string | "covert-preparation" |
| `cards[].title` | string | "Covert Preparation" |
| `cards[].type` | string | "versatile" |
| `cards[].value` | null \| number | 2 |
| `total` | number | 652 |

</details>

#### найденный эндпоинт

- `GET https://unmatched.cards/api/db/sets` → HTTP 200, `application/json`, 13050 байт, 274 мс, попыток: 1
- Верхний уровень: объект: sets, total
- `Server: nginx`
- `Vary: Accept-Encoding`
- Сырой ответ: `data/recon/probes/06_api_db_sets.json`

<details><summary>Структура JSON (18 путей)</summary>

| Путь | Тип | Пример |
|---|---|---|
| `sets` | array | [26 эл.] |
| `sets[]` | object | {9 полей} |
| `sets[].bggLink` | string | "https://boardgamegeek.com/boardgame/274637/unmatched-battle-…" |
| `sets[].boards` | array | [2 эл.] |
| `sets[].boards[]` | object | {2 полей} |
| `sets[].boards[].name` | string | "Marmoreal" |
| `sets[].boards[].slug` | string | "marmoreal" |
| `sets[].decks` | array | [4 эл.] |
| `sets[].decks[]` | object | {2 полей} |
| `sets[].decks[].name` | string | "Medusa" |
| `sets[].decks[].slug` | string | "medusa" |
| `sets[].image` | null \| string | "" |
| `sets[].name` | string | "Battle of Legends, Volume One" |
| `sets[].notes` | null \| string | "" |
| `sets[].releaseDate` | null \| string | "Wed, 18 Sep 2019 00:00:00 GMT" |
| `sets[].released` | bool | true |
| `sets[].slug` | string | "battle-of-legends-volume-one" |
| `total` | number | 26 |

</details>

#### найденный эндпоинт

- `GET https://unmatched.cards/api/db/boards` → HTTP 200, `application/json`, 7868 байт, 309 мс, попыток: 1
- Верхний уровень: объект: boards, total
- `Server: nginx`
- `Vary: Accept-Encoding`
- Сырой ответ: `data/recon/probes/07_api_db_boards.json`

<details><summary>Структура JSON (10 путей)</summary>

| Путь | Тип | Пример |
|---|---|---|
| `boards` | array | [26 эл.] |
| `boards[]` | object | {7 полей} |
| `boards[].image` | string | "https://static.unmatched.cards/images/umdb/boards/t-rex-padd…" |
| `boards[].max_players` | number | 2 |
| `boards[].name` | string | "T. Rex Paddock" |
| `boards[].notes` | null \| string | "Has secret passages which connect distant parts of the map f…" |
| `boards[].slug` | string | "t-rex-paddock" |
| `boards[].spaces_count` | number | 26 |
| `boards[].zone_count` | number | 6 |
| `total` | number | 26 |

</details>

#### найденный эндпоинт

- `GET https://unmatched.cards/api/posts?perPage=6` → HTTP 200, `application/json`, 8297 байт, 329 мс, попыток: 1
- Верхний уровень: объект: posts, total
- `Server: nginx`
- `Vary: Accept-Encoding`
- Сырой ответ: `data/recon/probes/08_api_posts_perPage_6.json`

<details><summary>Структура JSON (15 путей)</summary>

| Путь | Тип | Пример |
|---|---|---|
| `posts` | array | [6 эл.] |
| `posts[]` | object | {12 полей} |
| `posts[].created_on` | string | "Thu, 28 Apr 2022 18:30:46 GMT" |
| `posts[].id` | number | 60 |
| `posts[].image_url` | null \| string | "https://static.unmatched.cards/images/posts/t-rex/malcolm.pn…" |
| `posts[].section_slug` | string | "unmatched-news" |
| `posts[].section_title` | string | "Unmatched news" |
| `posts[].slug` | string | "" |
| `posts[].summary` | null |  |
| `posts[].text` | string | "The long-awaited second Jurassic Park set is [up for preorde…" |
| `posts[].title` | string | "Dr. Sattler vs T. rex up for preorder with bonus Malcolm min…" |
| `posts[].updated_on` | string | "Thu, 28 Apr 2022 18:30:46 GMT" |
| `posts[].user` | string | "Jonathan" |
| `posts[].variant` | null |  |
| `total` | number | 60 |

</details>

#### найденный эндпоинт

- `GET https://unmatched.cards/api/tags` → HTTP 200, `application/json`, 196114 байт, 591 мс, попыток: 1
- Верхний уровень: массив из 3661 элементов
- `Server: nginx`
- `Vary: Accept-Encoding`
- Сырой ответ: `data/recon/probes/09_api_tags.json`

<details><summary>Структура JSON (4 путей)</summary>

| Путь | Тип | Пример |
|---|---|---|
| `[]` | object | {3 полей} |
| `[].count` | number | 8600 |
| `[].name` | string | "Melee Hero" |
| `[].slug` | string | "melee-hero" |

</details>

### Сохранённые файлы

- `testdata/fixtures/api_deck_pWdg.json`
- `testdata/fixtures/api_deck_42MIJM.json`
- `testdata/fixtures/api_decks_page1.json`
- `testdata/fixtures/api_db_decks.json`
- `testdata/fixtures/api_db_cards.json`
- `testdata/fixtures/api_db_sets.json`
- `testdata/fixtures/api_db_boards.json`
- `testdata/fixtures/api_posts_perPage_6.json`
- `testdata/fixtures/api_tags.json`
- `data/recon/recon.json`

<!-- recon:auto:end -->
