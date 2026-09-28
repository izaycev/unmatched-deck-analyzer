# umatch — баланс фанатских колод Unmatched

Собирает фанатские колоды с [unmatched.cards](https://unmatched.cards) (Unmatched Maker) в локальную
SQLite-базу, считает метрики и сравнивает колоды между собой и с официальными героями.

> Проект для личного анализа. Не публикуйте собранные колоды и не делайте из них зеркало сайта.
> Сборщик работает последовательно, не чаще 1 запроса в секунду, и останавливается,
> если сайт включает защиту от ботов.

## Статус

| Фаза | Что | Состояние |
|---|---|---|
| 0 | Разведка сайта: `umatch recon`, [docs/recon.md](docs/recon.md) | готово, ждёт локального прогона |
| 1 | Сборщик: `umatch crawl` | — |
| 2 | Официальные герои | — |
| 3 | Анализ: `umatch analyze` | — |
| 4 | Отчёты: `umatch report`, `umatch export` | — |

## Требования

- Linux, Go **1.24** или новее (`go version`).
- Chrome или Chromium — только для `umatch recon` (запись запросов браузера).
  Путь можно задать в `UMATCH_CHROME_PATH`, если браузер не находится сам.
- Для разработки: [golangci-lint](https://golangci-lint.run/) v2 и `make`.

## Установка

```bash
cd ~/projects/unmatched
go mod download        # зависимости
make build             # соберёт bin/umatch
cp .env.example .env   # при необходимости поправьте настройки
./bin/umatch --help
```

Можно установить в `$GOPATH/bin`: `go install ./cmd/umatch`, после этого команда доступна как `umatch`.

## Команды

```text
umatch recon              # разведка, обновляет docs/recon.md
umatch crawl [--limit N]  # сбор колод (фаза 1)
umatch analyze            # метрики и сравнения (фаза 3)
umatch report             # HTML-отчёт (фаза 4)
umatch export             # CSV/XLSX (фаза 4)
umatch all                # crawl + analyze + report + export
```

### Разведка

```bash
./bin/umatch recon                 # headless Chrome + прямые запросы к API
./bin/umatch recon --headful       # с окном браузера
./bin/umatch recon --no-browser    # только прямые запросы к API
./bin/umatch recon --page / --page /decks --deck pWdg   # свои страницы и колоды
```

Что делает:

1. проверяет `robots.txt`;
2. открывает главную, список колод, тестовые колоды `pWdg` и `42MIJM`, UmDb и статистику;
   записывает все сетевые запросы, тела JSON-ответов и ссылки на правовые страницы;
3. повторяет найденные запросы к API напрямую, без браузера, и проверяет заголовки кэширования
   и ответ 304;
4. пишет автоматический раздел в `docs/recon.md`, сырые ответы — в `data/recon/`,
   фикстуры для тестов — в `testdata/fixtures/`.

Если сайт показывает капчу или проверку браузера, разведка останавливается.

## Настройки

Все настройки — переменные окружения `UMATCH_*` или файл `.env`, описание в [.env.example](.env.example).
Главные: `UMATCH_RATE` (запросов в секунду, по умолчанию 1, максимум 5) и `UMATCH_CONTACT`
(ваш контакт в User-Agent, по желанию).

Логи пишутся в консоль и в `logs/umatch.log`.

## Разработка

```bash
make test        # все тесты (тест браузера пропускается, если нет Chrome)
make test-short  # без браузера
make lint        # golangci-lint
make fmt         # форматирование
```

Тесты работают без сети: на локальном тестовом сервере и на фикстурах из `testdata/`.

## Структура

```text
cmd/umatch/           точка входа
internal/cli/         команды CLI (cobra)
internal/config/      настройки из .env и окружения
internal/logx/        логи в консоль и файл
internal/httpc/       вежливый HTTP-клиент: лимит скорости, повторы, 429, защита от ботов
internal/robots/      разбор robots.txt
internal/recon/       разведка: chromedp, прямые запросы, отчёт
docs/recon.md         результаты разведки
testdata/fixtures/    сохранённые ответы сайта для тестов
data/                 база и сырые данные (не в git)
out/, logs/           отчёты и логи (не в git)
```

## Почему такой стек

| Задача | Библиотека | Почему |
|---|---|---|
| CLI | spf13/cobra | стандарт для CLI в Go |
| HTTP | net/http + свой лимитер | нужны только GET, лимит, повторы и Retry-After |
| Браузер (только recon) | chromedp | чистый Go через DevTools Protocol, использует установленный Chrome, не нужен Node-драйвер |
| Настройки | joho/godotenv | чтение `.env` |
