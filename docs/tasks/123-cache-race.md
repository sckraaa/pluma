# 123. Устаревшая запись в кэше после транзакции

- Статус: done
- Зависит от: —
- ADR: 0021 (транзакции ящика и события inbox)
- Найдена 2026-12-09: e2e на master упал на `TestMentionAllBasicGroup/admins_only` (`mention_all_test.go:337`, run 48330149552). Группе снова разрешили `@all`, а отправка участника всё ещё отвечала `CHAT_SEND_MENTION_ALL_FORBIDDEN`.

## Что происходит
- `RunBox` (`app/service/biz/chat/internal/dao/box.go:52-63`, так же в user, dialog, channel) удаляет ключи кэша до транзакции и ещё раз после фиксации.
- Читатель через `CachedConn.QueryRow` (go-zero `sqlc`) при промахе читает базу и кладёт результат в кэш. Если он прочитал базу до фиксации, а записал в кэш после второго удаления, в кэше остаётся старое значение. Живёт оно до истечения срока: у go-zero по умолчанию 7 дней (`sqlc.NewConn(db, c.Cache)` без срока, `dao.go:74`).
- Кто читает в это окно: потребитель inbox строит чаты для событий предыдущей транзакции из `biz chat` (ADR 0021). В тесте это события первого `setDefaults`, которые применяются, пока идёт второй.
- Последствие на проде: изменённые права группы (и всё, что хранится в этих ключах: участники, настройки) могут не действовать до недели, пока запись не истечёт.

## Проверено
- Механизм прочитан в коде (выше). Под изолированной нагрузкой на CachyOS не воспроизвелось: `-run TestMentionAll -count=25`, 50 из 50 прошли. В CI под полной параллельной нагрузкой воспроизвелось один раз.

## Что сделать
- Отложенное третье удаление ключей после фиксации (дольше, чем у читателя проходит время между чтением базы и записью в кэш), и ограниченный срок кэша для ключей этих сервисов. Так устаревшая запись живёт не дольше задержки, а при перезапуске процесса — не дольше срока кэша.
- Интеграционный тест на настоящих MySQL и Redis (`pkg/testinfra`): читатель читает базу до фиксации и пишет в кэш после неё. Без исправления тест должен падать.
- Пройти по всем `RunBox` и прочим путям, которые удаляют ключи после записи: chat, user, dialog, channel.

## Результат
Читатели ключей кэша, которые удаляются после фиксации транзакции ящика или `CachedConn.Exec`, в biz chat, user и dialog переведены на арендованные чтения marmota (`QueryRowLeased`/`QueryRowsLeased`, `third_party/teamgram-marmota/pkg/stores/cache/batchlease.go`): загрузка, прочитавшая строку до фиксации, больше не кладёт её в кэш после удаления ключа, а запрос после фиксации не ждёт загрузку, начатую до неё (в арендованном пути нет singleflight). Это причина падения `TestMentionAllBasicGroup/admins_only`: `chat_cache.go` читал чат и участников обычным `QueryRow`, и старые права группы оставались в кэше на 7 дней. Срок записей кэша этих трёх сервисов ограничен `userbox.CacheExpiry` = 1 ч. Отложенное третье удаление из брифа не сделано: по плану (`~/pluma-work/research/2026-12-09/cache-race-plan.md`) оно не закрывает e2e-случай и не лечит singleflight go-zero; аренда закрывает гонку без изменения писателей.

- **chat** (`chat_cache.go`): ключ чата и ключ участника — арендованные.
- **user**: контакты (`user_contact.go` ×2, `user.go` ×2 — там же ключи присутствия), присутствие `GetLastSeenAt` (`user_status.go`, вместе с `user.go`: обычное чтение снимало бы чужую аренду), блокировка (`user_block.go`, ошибка чтения теперь логируется), приватность, настройки уведомлений и собеседника, телефон → id (`cache_user_data.go`). Для тестов экспортированы генераторы ключей присутствия, приватности и блокировки (как уже экспортированные `GenContactCacheKey`).
- **dialog**: списки закреплённых/незакреплённых/папок (`cache_dialog.go` ×4), `getMyDialogsData` ×3, список черновиков (`draft.go`), фильтры — `getDialogFilters`, `getDialogFilter`, `createDialogFilter` вместе; `createDialogFilter` при ошибке чтения папок теперь отвечает ошибкой (раньше продолжал и мог перезаписать папку).
- **Срок**: `pkg/userbox.CacheExpiry`, `cache.WithExpiry` в `NewConn` chat, user, dialog; комментарии `RunBox` уточнены (go-zero `DelCtx` всегда возвращает nil и повторяет удаление в памяти).
- **ADR 0021**: дополнение о правиле арендованных чтений и сроке. **Страж** `tools/cacheaudit`: `go test ./tools/...` падает на обычном `CachedConn.QueryRow`/`QueryRows` в biz chat/user/dialog без пометки `// cacheaudit:ok <причина>` (пометка в отдельной строке относится к строке ниже, после кода — только к своей); помечен один `user.getAccountUsername_handler.go` (`username_%d` никто не удаляет).
- **Тесты** (testinfra MySQL + Redis, ворота `gatedCache` по образцу dialog): `TestChatLoadOverlappingAChangeDoesNotFillTheCache` (chat: `mention_all` в правах по умолчанию; participant: назначение админом), `TestChatCacheExpiry`, `TestUserLoadOverlappingAChangeDoesNotFillTheCache` (contact, presence, privacy, block), `TestDialogListLoadOverlappingAChangeDoesNotFillTheCache` (pinned, drafts), `TestHandlerLoadOverlappingAChangeDoesNotFillTheCache` в новом интеграционном пакете `dialog/internal/core` (dialogFilters, myDialogsData).

Проверка (CachyOS):
- Каждый новый тест падает без исправления (временно возвращались только читатели этого сервиса): chat — обе подпроверки (чтение после изменения ждёт удерживаемую загрузку 5 с; после неё в кэше `mention_all:true` / участник не админ, как в e2e); user — все 4 случая; dialog — все 4 случая; `TestChatCacheExpiry` с прежним сроком — TTL ~7 дней против предела 3780 с; `tools/cacheaudit` с прежним `chat_cache.go` — 2 находки. С исправлением все проходят.
- `go build ./...` — ок; `go vet -tags integration,e2e -unreachable=false` chat/user/dialog/userbox/cacheaudit — ок; `go test` `./app/service/biz/... ./pkg/userbox/ ./app/messenger/... ./app/bff/bff/...` — ок; `-race` chat/user/dialog/userbox/cacheaudit — ок; `go test ./tools/...` (с logaudit, boxaudit) — ок; `make lint` — 0 issues.
- Интеграционные пакеты по одному, целиком: `chat/internal/core`, `user/internal/core`, `dialog/internal/dao`, `dialog/internal/core`, `pkg/userbox` — ок.
- e2e `TestMentionAllBasicGroup` не гонялся: в изоляции он не воспроизводит гонку (50/50), его место — общий прогон пачки.

Остаточный риск (из плана):
- Неудачный `DEL` после фиксации одновременно с перекрывающей загрузкой: аренда выживает, загрузка кладёт старое; ограничено повтором go-zero и сроком 1 ч.
- Окно между фиксацией и `DEL` (миллисекунды): чтение может вернуть значение, залитое по чтению до фиксации; при падении писателя в этом окне — до 1 ч. Закрывается только забором писателя или удалением через outbox — не делалось.
- Загрузка, перекрывшая изменение, отдаёт своему вызывающему прочитанное (это не устаревание кэша).
- Без singleflight параллельные промахи горячего ключа не объединяются, плюс `SETNX` и `EVAL` на промах; при ~100 пользователях пренебрежимо.
- Записи, уже лежащие в проде со сроком 7 дней, живут до своего срока; разовая чистка не делается.

Решения на подтверждение: срок 1 ч (а не 24 ч) константой без конфигурации; страж `tools/cacheaudit` (пометка-комментарий вместо списка исключений, как у logaudit/boxaudit); без разовой чистки старых записей при выкладке; writer fence не делаем.

Найдено и не исправлено (вне задачи): `username_%d` (`user.getAccountUsername`) никто не инвалидирует — устаревание до 1 ч; `chat_cache.go` глотает ошибку `MediaGetPhoto` и кэширует чат без фото, а ошибку запроса участника превращает в «не найдено» на минуту; ветви ошибок `deleteCache` мертвы (go-zero `DelCtx` всегда nil), включая `metricPostCommitErrors("cache")` в msg; `PutMutableChat` — мёртвый код со слепым `SetCache`; `createDialogFilter` не проверяет ошибку `Exec` вставки папки.
