# Своя машина для сборок

Проверки и образы сервера собирает виртуальная машина на Mac владельца (задача 165), а не раннеры GitHub: она в несколько раз быстрее и хранит кэши между прогонами. Pull request из чужих форков на ней не запускаются: их job идут на `ubuntu-24.04`, а `guard.sh` отказывает всему, кроме `push`, `schedule` и `workflow_dispatch` самого репозитория.

## Как устроено
- Профиль colima `ci`: 12 CPU, 24 ГБ, диск до 120 ГБ. Внутри — три раннера `pluma-mac-1…3` (метка `pluma-mac`), то есть до трёх job сразу. Docker у неё свой, с рабочим профилем `default` он не общий.
- Какие job идут сюда, решает переменная репозитория `CI_RUNNER` (`.github/workflows/ci.yml`). Удалить её — всё вернётся на машины GitHub.
- Содержимое, которое уже прошло проверки, второй раз не проверяется: после слияния master только собирает образы.
- e2e идёт двумя частями рядом (`E2E_SHARD`, `docs/ops/testing.md`).
- `tidy.sh` после каждого job чистит то, чем не пользовались трое суток, если диск занят на две трети.

## Включается только на время сборок
`tools/cirunner/watch.sh` раз в минуту запускает launchd. Есть прогон в очереди или в работе — машина включается; четверть часа без прогонов — выключается. Пока она выключена (или Mac спит), job ждут в очереди GitHub до суток.

```bash
tools/cirunner/watch.sh install sckraaa/pluma ci
```

Журнал включений: `~/Library/Application Support/pluma-ci/watch.log`. Убрать: `launchctl bootout gui/$(id -u)/chat.pluma.ci-machine` и удалить `~/Library/LaunchAgents/chat.pluma.ci-machine.plist`.

## Поставить заново
1. `colima start --profile ci --cpu 12 --memory 24 --disk 120`.
2. Скопировать `tools/cirunner/` в машину и запустить `setup.sh sckraaa/pluma 3`. Токен регистрации (GitHub → Settings → Actions → Runners) он читает со стандартного ввода; в аргументы и журнал токен не попадает.
3. Поставить переменную `CI_RUNNER=pluma-mac` и `watch.sh install`.
