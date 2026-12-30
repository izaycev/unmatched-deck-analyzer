# CI/CD и развёртывание на VPS

На pull request и при push в `main` GitHub Actions проверяет Go, импорт официальных колод в PostgreSQL, сборку Vue и конфигурацию Compose. После успешных проверок `main` публикует образы API и веб-интерфейса в GHCR для `linux/amd64` и `linux/arm64`. Тег каждого образа совпадает с полным SHA коммита.

## 1. Подготовьте VPS

1. Установите Docker Engine и плагин Docker Compose. Используйте инструкцию для своей системы. [Установка Docker Engine](https://docs.docker.com/engine/install/)
2. Создайте отдельного пользователя `deploy` для SSH и выдайте ему доступ к Docker. Для обычной установки Docker на Linux это `sudo usermod -aG docker deploy`. Доступ к Docker даёт права уровня root. Переподключитесь через SSH и проверьте `docker info` и `docker compose version`. [Права группы docker](https://docs.docker.com/engine/install/linux-postinstall/)
3. Под пользователем `deploy` создайте каталог проекта и пароль базы. Выполните блок один раз для новой установки.

   ```bash
   install -d -m 700 "$HOME/unmatched-deck-analyzer"
   cd "$HOME/unmatched-deck-analyzer"
   umask 077
   test ! -e .env && printf 'POSTGRES_PASSWORD=%s\n' "$(openssl rand -hex 32)" > .env
   ```

   В `.env` можно задать `UMATCH_WEB_PORT=8081`, если нужен другой порт на VPS. Для форка задайте `UMATCH_IMAGE_PREFIX=ghcr.io/владелец/репозиторий` в нижнем регистре. Если заменяете существующую установку, сделайте резервную копию PostgreSQL и перенесите данные в проект Compose `unmatched-production` до переключения пользователей на новый экземпляр.

## 2. Настройте SSH и GitHub

1. На своём компьютере создайте отдельный ключ для workflow. Для этого ключа используется пустая парольная фраза, чтобы GitHub Actions мог подключаться автоматически.

   ```bash
   ssh-keygen -t ed25519 -N '' -f ~/.ssh/umatch-github-deploy
   ssh-copy-id -i ~/.ssh/umatch-github-deploy.pub deploy@VPS_HOST
   ssh -o IdentitiesOnly=yes -i ~/.ssh/umatch-github-deploy deploy@VPS_HOST true
   ```

2. Получите открытый ключ SSH-сервера через консоль VPS или уже проверенное SSH-подключение. Если сервер использует Ed25519, строку для `known_hosts` можно собрать на VPS так.

   ```bash
   awk -v host='VPS_HOST' '{print host, $1, $2}' /etc/ssh/ssh_host_ed25519_key.pub
   ```

   Подставьте имя или IP из `VPS_HOST`. Для нестандартного порта в первом столбце нужен формат `[VPS_HOST]:2222`. Сохраните полученную строку целиком.
3. В GitHub откройте **Settings → Environments → New environment** и создайте `production`. Добавьте переменные и секреты в это окружение.

   | Тип | Имя | Значение |
   |---|---|---|
   | Variable | `VPS_HOST` | DNS-имя или IPv4-адрес VPS |
   | Variable | `VPS_USER` | `deploy` |
   | Variable | `VPS_PORT` | SSH-порт, по умолчанию `22` |
   | Secret | `VPS_SSH_KEY` | Содержимое `~/.ssh/umatch-github-deploy` |
   | Secret | `VPS_KNOWN_HOSTS` | Проверенная строка ключа сервера |

4. Добавьте `DEPLOY_ENABLED=true` в **Settings → Secrets and variables → Actions → Variables** репозитория, отдельно от окружения `production`. Этот флаг включает задание Deploy после публикации образов. [Переменные GitHub Actions](https://docs.github.com/en/actions/learn-github-actions/variables)

## 3. Выполните первый деплой

1. Выполните `git push origin main`. В GitHub Actions дождитесь завершения проверок и публикации образов. [Публикация Docker-образов в GHCR](https://docs.github.com/en/actions/tutorials/publish-packages/publish-docker-images)
2. Для закрытых пакетов войдите в GHCR на VPS под пользователем `deploy`. Вводите токен classic с `read:packages` и доступом к обоим пакетам при запросе пароля. Затем перезапустите неудавшееся задание Deploy или запустите workflow вручную для `main`. [Доступ к образам GHCR](https://docs.github.com/en/packages/working-with-a-github-packages-registry/working-with-the-container-registry#authenticating-to-the-container-registry)

   ```bash
   docker login ghcr.io -u GITHUB_USER
   ```

3. На VPS загрузите официальные колоды и посчитайте метрики. Для перенесённой базы этот блок обновляет официальный каталог и пересчитывает анализ всех имеющихся колод.

   ```bash
   cd "$HOME/unmatched-deck-analyzer"
   compose=(docker compose --project-name unmatched-production --env-file .env --env-file .release.env -f current/compose.production.yml)
   "${compose[@]}" ps
   "${compose[@]}" run --rm api official --doc=
   "${compose[@]}" run --rm api analyze
   curl -fsS 'http://127.0.0.1:8081/api/v1/decks?source=official&page_size=1'
   ```

   Свежая база пополняется фанатскими колодами отдельно, например командой `"${compose[@]}" run --rm api crawl --limit 20` с последующим `analyze`.
4. Откройте веб-интерфейс через SSH-туннель. Если выбрали другой `UMATCH_WEB_PORT`, подставьте его после `127.0.0.1`.

   ```bash
   ssh -N -L 8081:127.0.0.1:8081 deploy@VPS_HOST
   ```

   Откройте [http://127.0.0.1:8081](http://127.0.0.1:8081). Для доступа по домену поставьте перед этим портом HTTPS-прокси с аутентификацией. API умеет запускать фоновые задачи и рассчитывает на доступ доверенных пользователей. PostgreSQL и API доступны контейнерам по внутренней сети, веб-порт слушает loopback VPS.

## Обновление и откат

Новый push в `main` проходит те же проверки, публикует образы по SHA и обновляет VPS. Скрипт проверяет готовность PostgreSQL, API и запрос к API через веб-контейнер. Успешная версия записывается в `.release.env`. Для ручного отката на VPS запустите скрипт из каталога предыдущего релиза.

```bash
cd "$HOME/unmatched-deck-analyzer"
ls releases
bash releases/ПРЕДЫДУЩИЙ_SHA/deploy.sh ПРЕДЫДУЩИЙ_SHA
```

Смена образов сохраняет том базы. Если новый релиз применил несовместимую миграцию, восстановите базу из резервной копии, соответствующей версии приложения.
