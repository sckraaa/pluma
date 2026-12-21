# Музыка: сервис и движок

Раздел «Музыка» (ADR 0077, задача 128). Клиенты говорят с ним только по MTProto: методы `plumaMusic.*` обслуживает bff (`app/bff/music`), а он передаёт каталог сервису `music` (`app/service/music`). Сервис `music` — единственный, кто вызывает музыкальный движок: сервер OpenSubsonic с каталогом, поиском и потоком с YouTube. Движок не виден ни из интернета, ни клиентам, ни другим сервисам Pluma. Мессенджер от музыки не зависит: без сервиса или без движка bff отвечает на методы музыки `400 MUSIC_UNAVAILABLE`, всё остальное работает как раньше.

Этот документ — стенд и запуск (задачи 132, 134). Дом — срез `music.slice`, том кэша, адрес выхода на YouTube, метрики и алерты, порядок обновления образов — дописывает задача 133.

## Состав (`docker-compose.music.yaml`)
| Контейнер | Образ | Сети | Память по умолчанию | Что делает |
|---|---|---|---|---|
| `music` | образ сервисов Pluma (`TEAMGRAM_IMAGE`) | `teamgram_net` (адрес `PLUMA_MUSIC_IP`, по умолчанию 172.20.255.11), `music_net` | `MUSIC_MEMORY` = 256m | реестр каталога в MySQL, обложки через dfs и media, вызовы движка |
| `music-engine` | движок, официальный образ по digest (`MUSIC_ENGINE_IMAGE`) | `music_net` | `MUSIC_ENGINE_MEMORY` = 768m, `MUSIC_ENGINE_CPUS` = 2 | каталог, поиск, обложки, поток с YouTube |
| `music-ytdlp` | помощник движка для YouTube (yt-dlp за HTTP), официальный образ по digest (`MUSIC_YTDLP_IMAGE`) | `music_net` | `MUSIC_YTDLP_MEMORY` = 384m, `MUSIC_YTDLP_CPUS` = 2 | адреса и поток звука с YouTube |

- Портов наружу нет ни у одного контейнера. Все три — `read_only`; пишут только в свои тома: движок — в `music_engine_data` (`/app/config`: его база, учётная запись сервиса, кэш обложек), помощник — в `music_ytdlp_bin` (yt-dlp, который он сам обновляет при поломках YouTube), `music_ytdlp_cache` и `music_ytdlp_meta`. Каталог музыки движка (`/music`) — tmpfs на 16 МиБ: в режиме «только поток» туда не пишется ничего, и попытка сохранить файл упадёт, а не займёт диск.
- `mem_limit` = `memswap_limit` у всех, как у остальных контейнеров (`docs/ops/memory.md`). Числа — из замеров стенда 2026-12-21: в покое движок около 105 МиБ, помощник около 82 МиБ; при 10 одновременных холодных потоках движок до 169 МиБ, помощник до 295 МиБ (`music-prototype/eval/youtube/summary.md`, «Нагрузка»).
- Сервису на двух сетях нужен постоянный адрес в `teamgram_net` и `POD_IP` с ним: иначе go-zero может записать в etcd адрес из `music_net`, и bff до сервиса не дозвонится (так было с bff и картами, `docker-compose.maps.yaml`).

### Образы
Закреплены по digest, а не по тегу — те же, на которых 2026-12-21 мерился стенд (`~/pluma-work/octo-lab/README.md` на сборочном хосте), выпуск движка `2026.12.18`:

- движок: `sha256:50248ce9a5d060d58efc469ac49766f92b07a4a27da62273915b3a4d321f50ed`;
- помощник: `sha256:6018d31e36f53bff93ed6b223894206189e65e8339784b3e2d209a7854c82a5d`.

Анализатор звука движка и Soulseek (slskd) не разворачиваются: в выпуске их нет (ADR 0077 §2, §3). Новые digest ставятся в `.env` (`MUSIC_ENGINE_IMAGE`, `MUSIC_YTDLP_IMAGE`) только после проверки на стенде: сервис отвечает, `getAlbum`, `getArtist`, `getTopSongs` и обложки разбираются (интеграционные тесты `app/service/music/internal/registry` с двойником движка и e2e со стендом, ниже).

### Настройки движка
Задаются переменными окружения самого движка в `docker-compose.music.yaml`, а не в `.env`; панель движка не используется. Всё по ADR 0077 §3:

- `Server__Mode` — свой сервер движка, без Navidrome;
- `Subsonic__OutsideMusic=StreamOnly` — искать и отдавать поток, ничего не сохранять; `Subsonic__DownloadOnPlay=false`, `Subsonic__WaitForLosslessOnPlay=false`, `Prefetch__Enabled=false`;
- `Soulseek__Enabled=false`; `RadioSources__SoundsAlike=false` (анализатора нет);
- Last.fm выключен: оба ключа пустые; `Updates__Check=false`;
- помощнику — `YTDLP_AUDIO_FORMAT=140/bestaudio[ext=m4a]`: только m4a (AAC), без запасного WebM; эту переменную читает сам помощник (`yt-dlp-shim/app.py` движка, `_AUDIO_FORMAT`).

Ещё одна настройка, которой в ADR нет: `Subsonic__CoverBadge=false`. Без неё движок рисует свой логотип на обложках музыки не из библиотеки для всех клиентов, кроме своих приложений (`controllers/subsonic/media.rs` движка, `getCoverArt`); сервис хранит обложки как фото Pluma, и логотип чужого продукта попал бы во все клиенты.

## Учётная запись сервиса в движке
Одна служебная запись (ADR 0077 §3); движок не знает ни пользователей, ни номеров. Имя — `pluma` (`Engine.User` в `music.yaml`), пароль — `MUSIC_ENGINE_PASSWORD` из `.env` (не короче 16 знаков, `openssl rand -hex 32`).

- Запись создаёт сам сервис: при первом отказе движка в учётных данных он вызывает создание первого владельца (`POST /api/admin/accounts/bootstrap`, которое движок принимает, только пока у него нет ни одной записи), затем повторяет вызов. Делать ничего не нужно: новый движок или движок с потерянными данными получает запись при первом же запросе сервиса.
- Если у движка уже есть запись, а пароль не подходит (сменили `MUSIC_ENGINE_PASSWORD`), сервис пишет в журнал ошибку «the engine has an account already and refuses the credentials of MUSIC_ENGINE_PASSWORD», каталог отвечает `MUSIC_UNAVAILABLE`, создать запись снова он пробует не чаще раза в минуту. Исправление — вернуть прежний пароль либо сбросить данные движка: остановить `music-engine`, удалить том `music_engine_data` (`docker volume rm <проект>_music_engine_data`), запустить снова. Потеря данных движка ничего не стоит: реестр, медиатеки и обложки — в MySQL и dfs Pluma, движок отдаст те же id.
- Подпись запросов Subsonic (`u`, `t = md5(пароль + соль)`, `s`) идёт в адресе запроса внутри `music_net`; сервис не пишет адреса запросов ни в журнал, ни в ошибки.
- Сервис называет себя своим именем клиента `pluma-music` и User-Agent `Pluma-Music/1.0`, не именем движка: это запрещают правила товарного знака движка; закреплено тестом `TestOwnName`.

## Включение
1. Миграция `teamgramd/deploy/sql/migrate-20261221-music.sql` (реестр: `music_tracks`, `music_albums`, `music_artists` и служебные таблицы); сервис migrate применяет её сам, повторный запуск безопасен.
2. В `.env`: `MUSIC_ENGINE_PASSWORD=<openssl rand -hex 32>`; пределы и адрес — по умолчанию (`.env.example`, раздел «Music»).
3. Запуск — файл добавляется к команде сервисов последним:

   ```bash
   docker compose -f docker-compose.yaml -f docker-compose.public-ip.yaml -f docker-compose.music.yaml up -d music-ytdlp music-engine music
   docker compose -f docker-compose.yaml -f docker-compose.public-ip.yaml up -d bff session
   ```

   bff и session перезапускаются ради маршрута `/mtproto.RPCPlumaMusic` и клиента `MusicClient` (`bff.yaml`); без запущенного `music` bff работает и отвечает `MUSIC_UNAVAILABLE`.
4. Проверка: в журнале `music` нет «the engine does not answer yet» после старта движка (первый запуск движка занимает десятки секунд); метрики `music_engine_calls_total{result}`, `music_engine_inflight`, `music_engine_queued` на порту 20681.

## Защита движка
- Общий предел одновременных вызовов движка на весь сервис и очередь за ним (`Engine.Slots` = 4, `Engine.Queue` = 64 в `music.yaml`): вызов сверх очереди сразу получает `MUSIC_UNAVAILABLE`, а не ждёт за медленным движком. Каждый вызов ограничен `Engine.Timeout` = 15 с, ожидание в очереди включено.
- Подсказки при наборе (`plumaMusic.getSuggestions`) движок не спрашивают: только реестр.
- Альбом и исполнитель читаются из движка один раз и затем раз в 30 и 7 дней; пока движок не отвечает, отдаётся прочитанное раньше. Чтение, начатое запросом, доводится до конца в фоне, даже если запрос перестал ждать; одновременные запросы одного альбома ждут одно чтение.
- Обложка скачивается из движка один раз, проходит через `webfetch.PictureJPEG` (не больше 1280 px) и сохраняется как фото Pluma через dfs и media; клиент получает `Photo`, а не адрес. Ответ ждёт недостающие обложки не дольше `CoverWait` = 2 с, остальные сохраняются в фоне к следующему ответу. Картинку «нет обложки», которую движок рисует вместо отсутствующей, сервис узнаёт по байтам и обложкой не считает; такой альбом спрашивается снова через 7 дней, неудачная попытка — через час.
- Ответ сессии на `getAlbum` и `getArtist` ждёт до 25 с и не задерживает другие запросы того же ключа (session `runsAside`): bff ждёт сервис 20 с, сервис ждёт движок 15 с.

## Стенд e2e
`test/e2e/run.sh` всегда подключает `docker-compose.music.yaml` и запускает сервис `music`; у стенда нет постоянной подсети, поэтому `docker-compose.e2e.yaml` переводит музыку на одну сеть `teamgram_net` и убирает `POD_IP`. Движок и помощник запускаются только с `E2E_MUSIC_ENGINE=1`: им нужен интернет (каталоги, YouTube), а тесты, которым нужен настоящий каталог, читают `PLUMA_E2E_MUSIC_ENGINE`. Без движка сервис работает и отвечает из реестра, на остальное — `MUSIC_UNAVAILABLE`.

```bash
E2E_MUSIC_ENGINE=1 E2E_GOTEST_FLAGS='-run TestMusic' test/e2e/run.sh all
```

Образы движка и помощника скачиваются один раз и остаются после `down`, как образы MySQL и Kafka; удалить их — `docker image rm` по digest из таблицы выше. Пароль движка стенд создаёт сам (`MUSIC_ENGINE_PASSWORD` в файле окружения прогона).
