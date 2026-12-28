# Бот кружков `@round`

Служебный бот Pluma (задача 172): присланное видео возвращает кружком. Аккаунт 1000104 «Round Video» заводит `z_pluma-round-bot.sql`, фото ставит `pluma-admin inline-bots photos`. В отличие от `@gif` и `@pic` это обычный бот с токеном и своим контейнером `roundbot` (`app/ops/roundbot`, образ сервера, `docker-compose.roundbot.yaml`).

## Что делает
- Берёт видео любой формы, в том числе файлом, до 4 ГБ. В кружок входит середина кадра, 640×640, до 100 минут — столько же пишут приложения.
- Видео обрабатываются по одному, от одного человека ждут не больше 20. Пока идёт работа, человек видит «записывает видеосообщение».
- Описание и ответы — на языке человека (`pkg/langpack/roundbot.json`).
- Перезапуск ничего не теряет: видео, которые ждали, бот возьмёт снова.

## Первый запуск
1. Имя свободно: `SELECT peer_type, peer_id FROM username WHERE username = 'round'` пусто или `2, 1000104`.
2. `install -d -m 700 /opt/pluma/roundbot`; открытый ключ сервера (тот, что зашит в приложения) — в `/opt/pluma/roundbot/server.pub`.
3. Токен сразу в файл, не на экран:
   ```
   (umask 077; docker compose exec -T bff ./pluma-admin -f ../etc2/bff.yaml bot token round | head -1 >/opt/pluma/roundbot/token)
   ```
4. Фото: `docker compose exec bff ./pluma-admin -f ../etc2/bff.yaml inline-bots photos`.
5. Выкат запускает контейнер, если файл токена есть. В журнале — `roundbot: ready`.

Новый токен — шаг 3 и перезапуск контейнера: старый перестаёт работать сразу.

## Если не отвечает
`docker compose logs roundbot`: `ACCESS_TOKEN_INVALID` — выдать новый токен; `the connection` — нет связи с `gnetway`, бот подключается снова сам. В журнал не попадают ни люди, ни тексты.
