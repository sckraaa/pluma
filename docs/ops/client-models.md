# Модели для клиентов: распознавание речи и звонки

Новые клиенты (слой 234 и выше) сами распознают речь: диктовка, расшифровка голосовых, субтитры. Модели они скачивают с сервера методом `messages.getTranscriptionModels`. `messages.getVoipModels` отдаёт веса Opus для восстановления потерянного звука в звонках. Звук для распознавания с устройства не уходит.

- **Что раздаём** — список `pkg/clientmodels/manifest.go`: файл, первая версия библиотеки клиента, которая его читает, адрес, размер и SHA-256.
- **Где лежит** — документы в хранилище, строки в `client_models` (`migrate-20261204-client-models.sql`).
- **Пока ничего не загружено,** сервер отвечает пустым списком. Клиенты распознают голосовые на сервере, а диктовки у них нет.

## Загрузить или обновить

Команды выполняются в контейнере bff. Около 750 МБ скачивается с GitHub, файлы сверяются по SHA-256. Повторный импорт загружает только новое.

```bash
docker compose -f docker-compose.yaml -f docker-compose.public-ip.yaml run --rm --no-deps -v /opt/pluma/client-models:/models bff sh -c './pluma-admin models fetch /models && ./pluma-admin -f ../etc2/bff.yaml models import /models && ./pluma-admin -f ../etc2/bff.yaml models list'
```

Новая модель — новая строка в `manifest.go`. Старые документы не удаляются: клиенты держат у себя список до суток.

## Лицензии

tinyasr и его модели — GPL-3.0-or-later (исходники: <https://github.com/dkaraush/tinyasr>, коммиты — в `manifest.go`), обучены в основном на YODAS v3 (CC BY 3.0). Silero VAD — MIT. Веса Opus — BSD-3-Clause.
