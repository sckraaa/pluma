# Память

Сервер Pluma (Hetzner CX33, 7,6 ГБ) общий: на нём же туннель НАВИгатора (sshd и nginx на `127.0.0.1:8081/8082`), его резервные копии в `/root/neo-backups` и контейнер `lawyer-app-1` с собственным лимитом в 1 ГБ. Pluma не должна отнимать у них память, как бы ни вела себя сама. Защита в три слоя.

## 1. Лимит у каждого контейнера

У каждого сервиса во всех compose-файлах есть `mem_limit` и `memswap_limit` с тем же значением, то есть без подкачки. Если сервис выйдет за лимит, ядро убьёт только его, а Docker перезапустит по `restart`. Тест `pkg/conf` (`TestComposeMemory`) не даёт добавить сервис без лимита.

| Сервис | Лимит | Обычно (p99 за 7 дней, 05.11.2026) |
|---|---|---|
| dfs | 1536m | 93 МБ; дочерние ffmpeg — в том же лимите |
| session, gnetway | 512m | 240 МБ |
| bff, biz | 384m | 125 МБ; bff с картами (задача 100) — около 1 МБ на пузырь чата и до 16–20 МБ на самую большую карту (2048×2048) сверх обычного, не больше 4 одновременно (`MAPS_CONCURRENCY`): оценка, не замер |
| msg, sync, push, media, authsession, migrate | 256m | 90–120 МБ |
| idgen, status | 192m | 85 МБ |
| storage-init | 128m | — |
| releases, iosinstall | 512m | — |
| web, catalog-receiver | 256m | — |
| mysql | 2048m | 380 МБ; под нагрузкой e2e (восстановление дампа и поток сообщений) 1 ГБ не хватило |
| kafka | 1024m | 680 МБ при куче 1 ГБ, теперь куча 512 МБ |
| redis | 1280m | `maxmemory 1gb` с запасом на fork при перезаписи AOF |
| backup | 1024m | mysqldump, временный mysqld для проверки восстановления, restic |
| kafka-init, garage, prometheus, loki, grafana | 512m | |
| alloy | 384m | 130 МБ |
| jaeger | 512m | хранит в памяти последние 10 000 трассировок; 50 000 не помещались в 256 МБ под нагрузкой e2e |
| etcd | 256m | |
| alertmanager, geoipupdate | 128m | |
| alertpush, node-exporter | 64m | |
| stt (необязательный, `docker-compose.stt.yaml`) | 768m (`STT_MEMORY`) | GigaAM-v3 e2e_rnnt int8: 340 МБ после загрузки, пик 415–435 МБ на записях от 90 с до часа — от длины не зависит (замер 2026-11-12 на машине сборки, `docs/ops/transcription.md`); 2 CPU. Parakeet TDT v3 — `STT_MEMORY=2g` (пик 1,27 ГБ) |
| translate (необязательный, `docker-compose.translate.yaml`) | 3584m (`TRANSLATE_MEMORY`) | HY-MT1.5-1.8B `Q8_0`, 4 слота по 4096 токенов: 2 898 МиБ после загрузки, пик 2 967 МиБ; контекст выделяется при запуске, от текстов память почти не растёт (замер 2026-11-16 на машине сборки, `docs/ops/translation.md`). 2 слота — 2 412 МиБ, `Q6_K` с 4 слотами — 2 569 МиБ (пики). До 6 CPU (`TRANSLATE_CPUS`) с `cpu_shares: 256`. Цифры домашнего сервера — замер до включения |
| maps (необязательный, `docker-compose.maps.yaml`) | 2560m (`MAPS_MEMORY`) | tileserver-gl, два стиля (`ru`, `en`), пулы по одному рендереру на стиль и масштаб: около 300 МиБ в простое, пик около 2 ГиБ при всех рендерерах в работе (замер 2026-11-16, `docs/ops/maps.md`, «Память»); пулы по два — до 3 ГиБ; 2 CPU (`MAPS_CPUS`). Каждый новый язык в `MAPS_STYLES` — свои рендереры |
| maps-tiles (необязательный, `docker-compose.maps.yaml`, задача 112) | 512m (`MAPS_TILES_MEMORY`) | tileserver-gl без рендеров: отдаёт стили, шрифты, значки и векторные тайлы для карт выбора места Android и Desktop. Оценка 150–300 МиБ (процесс Node, читающий pmtiles), не замер — замерить после выката (`docs/ops/maps.md`, «Публичная раздача»); 1 CPU (`MAPS_TILES_CPUS`) |
| music (необязательный, `docker-compose.music.yaml`, срез `music.slice`) | 256m (`MUSIC_MEMORY`) | около 100 МБ (стенд 2026-12-22) |
| music-engine (там же) | 768m (`MUSIC_ENGINE_MEMORY`) | в покое 105 МиБ, при 10 потоках 169 МиБ (стенд 2026-12-21); 2 CPU |
| music-ytdlp (там же) | 1024m (`MUSIC_YTDLP_MEMORY`) | в покое 82 МиБ, при 10 потоках 295 МиБ; предел поднят с 384m с запасом: с задачи 158 рядом идут ещё поиск ремиксов и обновление кэша поиска; 2 CPU |
| music-clips (там же, задача 155) | 1024m (`MUSIC_CLIPS_MEMORY`) | в покое 10 МБ, один клип 420 МБ, два сразу 770 МБ (замер 2026-12-22 на машине разработки); при 384m и 640m ядро убивало JavaScript-движок yt-dlp; 2 CPU |
| sfu (необязательный, `docker-compose.sfu.yaml`) | 512m (`SFU_MEMORY`) | не замерялось; оценка: кэш повторов 512 пакетов на слой видео, при 100 участниках с 30 камерами около 150 МБ; 2 CPU (`SFU_CPUS`), `docs/ops/group-calls.md` |

Kafka запускается с кучей 512 МБ (`KAFKA_HEAP_OPTS`) вместо гигабайта по умолчанию.

## 2. Go держит кучу ниже лимита

Все Go-сервисы стартуют через `commands.Run` (`third_party/teamgram-marmota/pkg/commands/memlimit.go`). При старте он читает лимит своего cgroup и задаёт рантайму мягкий лимит в 80% от него, как `GOMEMLIMIT`. Когда процесс подходит к лимиту, сборщик мусора работает чаще, а не ждёт, пока куча вырастет вдвое. Остальные 20% оставлены дочерним процессам (ffmpeg у dfs) и запасу. Явная переменная `GOMEMLIMIT` в окружении сервиса имеет приоритет. В логе при старте: `memory limit N MiB of the container's M MiB`.

## 3. Один потолок на всю Pluma

Сумма лимитов отдельных контейнеров больше, чем можно отдать Pluma: это потолки, а не резерв. Общий потолок задаёт systemd-slice `pluma.slice` (`teamgramd/deploy/systemd/pluma.slice`): `MemoryMax` = память сервера − 2 ГБ хосту − лимиты чужих контейнеров. Для CX33: 7,6 − 2 − 1 = 4,5 ГБ, без подкачки.

Установка (один раз):

```bash
cp /opt/pluma/teamgramd/deploy/systemd/pluma.slice /etc/systemd/system/pluma.slice
systemctl daemon-reload
# в .env:
PLUMA_CGROUP_PARENT=pluma.slice
```

Затем пересоздать контейнеры обычным деплоем (`up -d` обеих команд compose). Проверка:

```bash
systemctl status pluma.slice                    # Memory: … (max: 4.5G)
docker inspect -f '{{.HostConfig.CgroupParent}} {{.HostConfig.Memory}}' pluma-dfs-1
```

**Домашний сервер** (с 2026-11-14 там вся Pluma, кроме края; ADR 0061, `docs/ops/home-server.md`): drop-in `pluma.slice.d/10-home.conf` задаёт `MemoryMax=10G`, `MemoryLow=6G`. Бюджет с переводом: остальная Pluma около 3,6 ГБ (замер 2026-11-14) + `stt` до 0,44 ГБ + `translate` не больше лимита 3584 МиБ (3,76 ГБ) — около 7,8 ГБ из 10 ГиБ (10,7 ГБ), запас около 2,9 ГБ. Карты (задача 100) добавляют около 0,3 ГБ в простое и до `MAPS_MEMORY` (2560 МиБ, 2,7 ГБ) под нагрузкой: без перевода обычно около 3,9 ГБ, в худшем случае около 6,7 ГБ; с переводом и картами в худшем случае около 10,5 ГБ — ещё в пределах 10 ГиБ, но почти без запаса и заметно выше `MemoryLow` (6 ГБ): под давлением памяти хоста ядро сможет отнимать у Pluma всё сверх 6 ГБ. Ни `pluma.slice`, ни `media.slice` (до 12 ГБ) менять не нужно: 10 + 12 ГБ из 32 оставляют хосту около 10 ГБ. Если замер на сервере покажет больше, сначала уменьшить слоты перевода (`TRANSLATE_SLOTS=2`, минус 0,5 ГиБ) или взять `Q6_K`, а не поднимать `MemoryMax`. Публичная раздача тайлов (задача 112) добавляет `maps-tiles` — до 0,5 ГБ (`MAPS_TILES_MEMORY`), по оценке 0,15–0,3 ГБ; в худшем случае с переводом и картами это около 11 ГБ, сверх 10 ГиБ `pluma.slice`: включая раздачу вместе с переводом, сначала замерить `maps-tiles` и при необходимости уменьшить слоты перевода. Вырезка данных карт (`extract.sh`, около 10 ГБ) идёт на хосте вне `pluma.slice` и делит память с медиасервером — перед ней смотреть `free -g` (`docs/ops/maps.md`).

**Музыка — в своём срезе** `music.slice` (`teamgramd/deploy/systemd/music.slice`, ставит `teamgramd/deploy/music/host.sh`), а не в `pluma.slice`: что бы с ней ни случилось, память мессенджера она не возьмёт. `MemoryMax=3200M` — сумма лимитов четырёх контейнеров (3072 МиБ) с небольшим запасом; `CPUWeight` и `IOWeight` 50 — при нехватке процессора или диска мессенджер идёт первым. Вместе: `pluma.slice` 10 ГиБ + `media.slice` 12 ГБ + 3,1 ГиБ из 32 — хосту остаётся около 6 ГБ. Вырезка карт (`extract.sh`, около 10 ГБ вне срезов) при занятом медиасервере в это уже не помещается: перед ней смотреть `free -g`, при нужде остановить `music-engine`, `music-ytdlp` и `music-clips`. Страничный кэш от чтения звука и клипов службой dfs ложится на `pluma.slice`; ядро отдаёт его первым, лимит dfs от него не страдает.

Без `PLUMA_CGROUP_PARENT` (машина разработчика, CI, e2e) контейнеры остаются в cgroup Docker по умолчанию, а их собственные лимиты действуют как обычно.

## Хост

sshd и nginx защищены от OOM drop-in'ами `/etc/systemd/system/{ssh,nginx}.service.d/oom.conf` (`OOMScoreAdjust=-900`). Если память всё же кончится, первыми ядро убьёт контейнеры, а не туннель. Файл `ssh.service.d/nofile.conf` принадлежит туннелю, его не трогать.

## Изменить лимит

Поправить значение в compose-файле (`mem_limit` и `memswap_limit` вместе) и в таблице выше, затем деплой. Чтобы узнать, сколько сервис занимает:

```bash
docker stats --no-stream
# история Go-сервисов в Prometheus:
docker exec prometheus wget -qO- 'http://localhost:9090/api/v1/query?query=max_over_time(process_resident_memory_bytes[30d])'
```

Если контейнер упирается в лимит, Docker показывает у него `OOMKilled: true` (`docker inspect`), а в журнале ядра (`journalctl -k`) появляется `Memory cgroup out of memory`.
