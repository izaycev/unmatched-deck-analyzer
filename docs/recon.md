# Разведка unmatched.cards

**Статус: предварительный.** Разделы ниже написаны вручную 2026-09-28. Сайт был недоступен из моих
окружений (облачная песочница получает 403 от своего прокси, у VM на компьютере нет сети). Поэтому
запись сетевых запросов браузером **ещё не проводилась**. Данные собраны тремя путями:

1. инструмент загрузки страниц (WebFetch) — он получает ответ сервера, но пересказывает его
   через модель, поэтому формат JSON ниже подтверждён, а точность каждого значения — нет;
2. исходники и типы стороннего проекта [unbrewed-p2p](https://github.com/JollyGrin/unbrewed-p2p),
   который импортирует колоды с unmatched.cards;
3. README исходного [репозитория Unmatched Maker](https://github.com/JonathanGuberman/unmatched_maker).

Автоматический раздел в конце файла заполняет команда `umatch recon`: она открывает страницы
в headless Chrome, записывает все запросы и проверяет API напрямую. Ручной текст она не трогает.

## Итог коротко

| Вопрос | Ответ | Уверенность |
|---|---|---|
| Откуда данные | Собственный REST API на том же домене: `https://unmatched.cards/api/...`, JSON | высокая |
| Нужен ли браузер | Нет: `GET /api/decks/{id}` отдаёт JSON без JavaScript, cookie и авторизации | высокая |
| Firebase/GraphQL | Не замечены (проверю через `umatch recon`) | средняя |
| Колода | `GET /api/decks/{id}` | подтверждено |
| Полный список | `GET /api/decks?page=N&perPage=M&sortBy=likes&sortDesc=true` | параметры из unbrewed-p2p, ответ не получен |
| Рейтинг | Звёзд и числа голосов нет, есть только `likes` (число лайков) | высокая |
| Официальные герои | На сайте есть раздел UmDb со всеми официальными наборами и колодами; его API пока не найден | средняя |
| robots.txt | Похоже, файла нет: по адресу `/robots.txt` отдаётся HTML-заглушка SPA | средняя |
| Условия использования | Отдельной страницы не нашёл | низкая, нужна проверка |
| Защита от ботов | Признаков нет: API ответил обычным JSON | средняя |

## robots.txt и условия использования

- **robots.txt.** На запрос `https://unmatched.cards/robots.txt` пришла та же HTML-страница
  «doesn't work without JavaScript», что и на любой другой адрес. Так ведёт себя SPA, у которой нет
  файла robots.txt. Значит, ограничений для роботов нет. Код ответа и Content-Type
  подтвердит `umatch recon`, а сборщик будет проверять robots.txt при каждом запуске.
- **Условия использования.** В README сайта и в поиске страницы Terms/Privacy не нашлось. Отдельного
  запрета на сбор я не встретил. Ссылки из подвала сайта соберёт `umatch recon`
  (раздел «Ссылки на правовые и справочные страницы»). Прочитать их нужно вам.
- **Права на содержимое.** Колоды — творчество их авторов. Unmatched — товарный знак Restoration Games.
  Отсюда ограничения проекта: только личный анализ, без публикации собранных колод и без зеркала.
- **Нагрузка.** Список колод отвечает медленно: мой инструмент дважды не дождался ответа даже при
  `perPage=2`. Поэтому сборщик будет работать последовательно, делать не больше 1 запроса в секунду
  и ждать ответа до 90 секунд.

## Источник данных

Фронтенд — SPA (исходная версия 2020 года была на Vue). Данные идут из JSON API на том же домене,
без авторизации. Проект unbrewed-p2p получает колоды через свой CORS-прокси
`engine.unbrewed.xyz/api/unmatched-deck/{id}`, который пересылает запрос на unmatched.cards. Прямой
запрос к `https://unmatched.cards/api/decks/{id}` мой инструмент тоже выполнил успешно.

## Эндпоинты

| Метод | Путь | Проверка | Назначение |
|---|---|---|---|
| GET | `/api/decks/{id}` | ✅ `pWdg`, `42MIJM` | Колода. `{id}` — ID колоды (`family_id`) **или** ID версии (`version_id`) |
| GET | `/api/decks?page=&perPage=&sortBy=likes&sortDesc=true` | ⚠️ ответ не получен (таймаут инструмента) | Список колод с пагинацией. Параметры `sortBy`/`sortDesc`/`perPage` известны из unbrewed-p2p, `page` — предположение |
| ? | UmDb (`/umdb/decks` в интерфейсе) | ❓ | Официальные наборы, колоды и карты |
| ? | статистика партий (`/results` в интерфейсе) | ❓ | Результаты партий, глобальные и личные |

Что должен выяснить `umatch recon`:

- формат ответа списка: массив или объект с `total`/`pages`, есть ли в элементах `deck_data`
  (тогда хватит одного прохода по страницам без запросов к отдельным колодам), есть ли
  `updated_on`/`version_id` для инкрементального обновления;
- как называется параметр страницы и какой `perPage` допустим;
- поддерживает ли API `ETag`/`Last-Modified` (ответ 304 удешевил бы повторные запуски);
- эндпоинты UmDb и статистики партий.

## Идентификаторы и версии

- `id` и `family_id` — ID колоды, 4–10 символов: `pWdg`, `lDOM`, `5jGPM`, `5jBEXsA55e`.
- `version_id` — ID версии: `-OGFDGG`, `42MIJM`, `WvW4T24Nq`; `version_name` — подпись автора («v1.04»).
- **`42MIJM` — это версия колоды `lDOM` («The Mandalorian», версия «Version 1.1»), а не отдельная колода.**
  Адреса вида `/decks/{deck}/versions/{version}` встречаются в unbrewed-p2p.
- Вывод: колоды надо дедуплицировать по `family_id`. По умолчанию храним текущую версию колоды,
  а `version_id` используем как признак изменения.
- В части ответов, по данным типов unbrewed-p2p, есть массив `versions`:
  `[{id, name, version_name, published, created_on, updated_on}]`. Нужно подтвердить.

## Формат ответа колоды

Пример ниже — ответ `GET /api/decks/pWdg` (Darth Vader, автор JackNorth) в пересказе
инструмента загрузки. Показаны 3 карты из 12. Сырой ответ `umatch recon` сохранит
в `testdata/fixtures/api_deck_pWdg.json`.

```json
{
  "bgg_link": null,
  "created_on": "Sun, 03 Sep 2023 01:20:57 GMT",
  "deck_data": {
    "appearance": {"borderColour": "#ff0000", "cardbackUrl": "https://i.imgur.com/xEKFZSN.png",
                   "highlightColour": "#121212", "isPNP": false, "patternName": "Death Star"},
    "cards": [
      {"title": "Feint", "type": "versatile", "value": 2, "boost": 2, "quantity": 3,
       "characterName": "ANY", "basicText": "", "immediateText": "Cancel all effects on your opponent's card.",
       "duringText": "", "afterText": "", "imageUrl": "https://i.imgur.com/M7LeT2W.png"},
      {"title": "Regroup", "type": "versatile", "value": 1, "boost": 1, "quantity": 3,
       "characterName": "ANY", "basicText": "", "immediateText": "", "duringText": "",
       "afterText": "Draw 1 card. If you won the combat, draw 2 cards instead.",
       "imageUrl": "https://i.imgur.com/glc8hsx.png"},
      {"title": "Exploit", "type": "versatile", "value": 4, "boost": 2, "quantity": 3,
       "characterName": "ANY", "basicText": "", "immediateText": "", "duringText": "",
       "afterText": "Draw 1 card.", "imageUrl": "https://i.imgur.com/DOv9Mvs.png"}
    ],
    "extraCharacters": [],
    "hero": {"name": "DARTH VADER", "hp": 18, "move": 2, "isRanged": false,
             "specialAbility": "When Darth Vader would be dealt damage, you may discard any number of cards to ignore 1 damage for each card you discard. ..."},
    "ruleCards": [],
    "sidekick": {"name": "STORMTROOPERS", "hp": null, "quantity": 3, "isRanged": true, "quote": null}
  },
  "deck_first_published_on": "Fri, 29 Jan 2021 18:05:18 GMT",
  "deck_published": true,
  "family_id": "pWdg",
  "id": "pWdg",
  "liked": false,
  "likes": 41,
  "name": "Darth Vader",
  "published": true,
  "published_on": "Sun, 03 Sep 2023 01:21:05 GMT",
  "tags": [{"name": "Melee Hero", "slug": "melee-hero"}, {"name": "Star Wars", "slug": "star-wars"},
           {"name": "Feedback wanted", "slug": "feedback-wanted"}, {"name": "Movie", "slug": "movie"}],
  "updated_on": "Sun, 03 Sep 2023 03:31:09 GMT",
  "user": "JackNorth",
  "version_id": "-OGFDGG",
  "version_name": "v1.04"
}
```

## Соответствие полей API модели данных

| Модель | Поле | Откуда в API | Примечание |
|---|---|---|---|
| Deck | id | `family_id` (= `id`) | |
| Deck | url | `https://unmatched.cards/decks/{family_id}` | |
| Deck | версия | `version_id`, `version_name` | признак изменения |
| Deck | название | `name` (есть ещё `deck_data.name`) | |
| Deck | автор | `user` | имя пользователя |
| Deck | язык | — | **в API нет**, определяем по текстам карт (кириллица/латиница и т.п.) |
| Deck | теги | `tags[].name`, `tags[].slug` | |
| Deck | даты | `created_on`, `updated_on`, `published_on`, `deck_first_published_on` | RFC 1123 в GMT, бывают `null` |
| Deck | рейтинг, голоса | `likes` | звёзд и числа голосов нет, см. ниже |
| Deck | официальная | — | для фанатских всегда `false`; официальные — из UmDb |
| Deck | ссылки на картинки | `deck_data.appearance.cardbackUrl`, `cards[].imageUrl` | картинки не скачиваем |
| Hero | имя, здоровье, движение | `deck_data.hero.name`, `.hp`, `.move` | |
| Hero | дальний бой | `deck_data.hero.isRanged` | |
| Hero | особая способность | `deck_data.hero.specialAbility` | |
| Sidekick | имя, здоровье, количество, дальний бой | `deck_data.sidekick.name`, `.hp`, `.quantity`, `.isRanged` | `hp` бывает `null` |
| Card | название, тип | `title`, `type` ∈ `attack`, `defence`, `versatile`, `scheme` | «defence» — британское написание |
| Card | значение, boost, копии | `value` (`null` у схем), `boost`, `quantity` | |
| Card | кому доступна | `characterName`: `ANY` или имя бойца | нужна нормализация, см. ниже |
| Card | эффект по моменту | `basicText` (без момента), `immediateText` (сразу), `duringText` (во время боя), `afterText` (после боя) | |
| доп. | дополнительные бойцы | `deck_data.extraCharacters[] = {hero, sidekick}` | призываемые юниты и т.п. |
| доп. | карты правил | `deck_data.ruleCards[] = {title, content}` | |
| доп. | карты вне колоды | `deck_data.extraCards[]` (редко) | в 30 карт не входят |

## Рейтинг и голоса

У колод нет оценки звёздами и числа голосов. Есть только `likes` — сколько пользователей
лайкнули колоду — и `liked` (лайкнул ли текущий пользователь; без входа всегда `false`).
Классическое байесовское среднее оценок здесь неприменимо. Варианты (решим после `umatch recon`):

1. Если API отдаёт просмотры или скачивания — байесовская доля лайков:
   `(likes + m·p) / (views + m)`, где `p` — средняя доля по базе, `m` — сила априорного распределения.
2. Если нет — «популярность со сжатием»: лайки в год с момента первой публикации,
   сглаженные к среднему по базе, чтобы новая колода с 2 лайками за неделю не оказалась первой.
3. Если у раздела статистики партий есть данные по колодам (победы и поражения) — байесовская доля
   побед. Для баланса это самая ценная метрика; она основана на реальных партиях.

## Официальные герои

README сайта описывает раздел **UmDb**: «база всех официальных наборов, колод и карт». Интерфейс —
`https://unmatched.cards/umdb/decks`. Значит, фаза 2 может взять официальных героев с сайта, а не
заполнять `data/official/` вручную. Эндпоинт UmDb и формат ответа покажет `umatch recon`.
Ещё одна находка: статистика партий (`/results`) может дать реальные доли побед официальных героев.

## Особенности данных

Выявлены по 37 снимкам колод в unbrewed-p2p и по ответам API. Учесть их нужно в фазе 1.

- `characterName` непоследователен: `ANY`/`Any`, разный регистр, хвостовые пробелы, неразрывный
  пробел, перевод строки (`"KONG\n"`), сокращения (карты с `MANDO` у героя `The Mandalorian`).
  Правило: `ANY` → любой боец. Совпадение с именем помощника → помощник. Иначе → герой, с отметкой
  «не распознано», если имя не похоже на имя героя.
- `value` = `null` у схем; у атак и защит бывает `0`.
- У помощника `hp` = `null` при `quantity` > 1 (Stormtroopers ×3). Похоже, это «по 1 здоровью»,
  как у официальных помощников-миньонов. Для колод без помощника встречается заглушка
  `{name: "", hp: null, quantity: 0}` или `{name: "Sidekick", quantity: 0}`.
- Сумма `quantity` бывает не 30 (например, 34) — такие колоды будем отмечать.
- Даты в формате RFC 1123 (`Sun, 03 Sep 2023 01:20:57 GMT`), `published_on` и
  `deck_first_published_on` могут быть `null`.
- Язык не хранится — определяем по текстам.

## Выводы для фазы 1

1. Браузер для сбора не нужен: только `net/http` к `/api/...`. Chrome нужен только команде `recon`.
2. Сначала проходим по страницам списка. Если в элементах есть `version_id`/`updated_on`, сравниваем
   их с базой и скачиваем только новые и изменённые колоды. Если в списке уже есть `deck_data` —
   отдельные запросы к колодам вообще не нужны.
3. Сырые ответы храним в SQLite как есть (`raw_json`, хеш, время загрузки), затем нормализуем.
4. По умолчанию 1 запрос/с, таймаут 90 с (список медленный), повторы с экспоненциальной паузой,
   Retry-After, при 429 скорость снижается, при капче — остановка.

## Как проверить самостоятельно

```bash
make build
./bin/umatch recon            # нужен установленный Chrome или Chromium
./bin/umatch recon --headful  # то же, но с окном браузера
./bin/umatch recon --no-browser  # только прямые запросы к API
```

Результат: этот файл (автоматический раздел ниже), сырые ответы в `data/recon/`, фикстуры
для тестов в `testdata/fixtures/`.

<!-- recon:auto:start -->
## Автоматический отчёт `umatch recon`

Ещё не запускался.

<!-- recon:auto:end -->
