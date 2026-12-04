# 119. Упоминание всех: @all в группах

- Статус: в работе (2026-11-21). Сервер (части 1–6) сделан на ветке `task/119-mention-all`; клиенты (часть 7) не начаты.
- Поставлена владельцем 2026-11-21. Функция Pluma, у Telegram её нет.
- Зависит от: 047 (переход группы в супергруппу), 048 (треды и комментарии), 084 (монофорумы), ADR 0009 (свои правки proto), 0045 (генератор слоёв `tools/tllayergen`), 0046 (свои строки в языковых пакетах), 0048 (призрак поддержки).
- ADR: 0076 (`docs/adr/0076-mention-all.md`).
- Ветка: `task/119-mention-all`.

## Цель
В обычной группе и в супергруппе на любом из четырёх клиентов:
- после «@» в поле ввода первой строкой подсказок идёт «@all — упомянуть всех»;
- `@all` в отправленном сообщении подсвечено как упоминание;
- каждый участник получает его как личное упоминание: счётчик непрочитанных упоминаний, переход к упоминанию, уведомление даже в заглушённой группе;
- в настройках группы («Разрешения») админ может запретить @all участникам — тогда им пользуются только админы.

## Решения владельца (2026-11-21)
1. **Кто может писать @all.** По умолчанию все участники. В настройках группы должна быть возможность это ограничить.
2. **Пробивает заглушение.** Работает как обычное упоминание конкретного человека.
3. **Только группы:** обычные и супергруппы. Не каналы и не комментарии каналов.

## Решения владельца 2026-11-21
- Технические решения 1–10 (раздел «Решения к подтверждению») приняты по рекомендациям, к подтверждению.
- В этой же задаче исправить найденное попутно: обычная группа не проверяла права по умолчанию при отправке; бит `manage_linked_peers` терялся в `chat_banned_rights.go`.

## Источники
Закреплённые апстримы (layer 233), чистые копии в `~/pluma-work/reference-src-new`. Сокращения путей:
- `AND` — Android, `android/TMessagesProj/src/main/java/org/telegram/`;
- `IOS` — Telegram-iOS, `ios/submodules/`;
- `TD` — tdesktop, `tdesktop/Telegram/SourceFiles/`;
- `TWEB` — tweb, `tweb/src/`.

Схема сервера — `third_party/teamgram-proto` (v0.233.0), копия схемы tdesktop — `tools/tllayergen/schema/api_233.tl`. Патчи клиентов — `ci/patch.py` рабочих копий `wt-pluma-<client>-109-<client>`, реестры `clients/patches/*.md`.

## Как сейчас

### Упоминание становится сущностью
- `app/messenger/msg/msg/plugin/message_entities_util.go:105-141` (`RemakeMessage`): каждый `@tag` текста становится `messageEntityMention`, прислал клиент сущность или нет. Тег ищется как имя пользователя, id найденного кладётся в нестандартное поле `UserId_INT64`. `inputMessageEntityMentionName` становится `messageEntityMentionName` (`:84-98`).
- Где вызывается:
  - обычные группы — `msg.sendMessageV2_handler.go:540-543`;
  - супергруппы и каналы — `msg/internal/core/channel_send.go:51-61`;
  - отложенное сообщение получает сущности при постановке в очередь (`opt.queued`).
- Разбор тегов `pkg/mention/mention.go:30-64` режет только по пробелу. Из `@all,` выходит тег `all,`, из `@allison` — `allison`. Регистр учитывается.
- Имени пользователя `all` быть не может: имя не короче 5 знаков (`MinUsernameLen`, `account.updateUsername_handler.go:75`; регэксп `links/route.go:87`).
- Значит, сегодня `@all` уже получает `messageEntityMention` без пользователя, и клиенты рисуют его как упоминание.

### Обычные группы: копия на каждого получателя
- `sendChatMessages` (`msg.sendMessageV2_handler.go:505-632`) проверяет только членство и состояние группы (`:517-521`), затем шлёт по `inbox.sendUserMessageToInboxV2` на участника (`:597-620`).
- Права по умолчанию группы (`chats.default_banned_rights`) на этом пути **не проверяются**: поиск `DefaultBannedRights` в `app/messenger/msg/msg` и `app/bff/messages` пуст. См. «Найдено попутно».
- Копия получателя пишется в `ReceiveIncoming` (`msg/internal/dao/send.go:166-316`):
  - `Mentioned` и `MediaUnread` — из `mtproto.CheckHasMention(entities, userId)` (`send.go:223-227`). Хелпер `third_party/teamgram-proto/mtproto/message_box_helper.go:138-163` сравнивает id пользователя сущности;
  - `unread_mentions_count` растёт в `upsertIncomingDialog` (`send.go:248-250, 315`; `box_store.go:36-38`).
- Всё остальное читает эти поля:
  - `getUnreadMentions` и `readMentions` (`dao/read.go:301-345`, условие `mentioned = 1 AND media_unread = 1 AND sender_user_id <> ?`);
  - счётчик диалога и пуш.
- Предел группы — 200 участников (`biz/chat/internal/core/chat_tx.go:203-204`).

### Супергруппы: одна копия и строка на упомянутого
- `SendChannel` (`msg/internal/dao/channel_send.go:572-871`) собирает `who` из id пользователей сущностей и автора сообщения, на которое ответ (`:694-765`). Монофорум ставит `who = nil` (`:712`).
- По строке на упомянутого — `INSERT IGNORE INTO channel_message_mentions` (`:804-817`). Таблица — `migrate-20261103-channels.sql:125`, ключ `(channel_id, user_id, message_id)`, флаг `read`.
- Строки читают:
  - счётчик непрочитанных — `biz/channel/internal/dao/dialogs.go:113-116`;
  - история и поиск непрочитанных — `history.go:256,263`, `search.go:192`;
  - прочтение — `read.go:160,188,195,303`;
  - темы форума — `forum.go:803-1011`;
  - удаление — `delete.go:239`;
  - `mentioned` и `media_unread` для смотрящего — `pkg/channelcontents/contents.go:158-200`.
- `EmitChannelPush` (`channel_send.go:1119-1136`) кладёт `Mentioned []int64` JSON-ом в событие Kafka для Sync. `sync.pushChannelUpdates` (`sync/internal/core/sync.pushChannelUpdates_handler.go:118-190`) и `Channels.Recipients` пушей (`push/internal/dao/dao.go:129-209`) ищут каждого участника в этом списке через `slices.Contains`.
- Предел супергруппы — 200 000 (`MembersMax`, `channel/channel/settings.go:44-48`). Событие Kafka — не больше 8 МБ (`pkg/outbox/kafka.go:14-16`).

### Заглушённый чат
- Пуш сервера проходит сквозь заглушение, если `n.Mention` (`push/internal/core/core.go:335`). `n.Mention = m.GetMentioned()` (`notify/notification.go:307`). Android получает `mention=1` (`notify/android.go:161-162`). В супергруппах `Mentioned` ставится на каждого участника (`push/internal/dao/dao.go:194-198`), в обычных берётся из копии.
- Клиент в сети решает по настройкам отправителя, а не заглушённой группы:
  - Android — `AND/messenger/NotificationsController.java:1257-1264` (`dialogId = getFromChatId()` для `mentioned`);
  - tdesktop — `specialNotificationPeer`, `TD/history/history_item.cpp:2270-2274`, и `TD/window/notifications_manager.cpp:377-392`;
  - Web K — `TWEB/lib/appManagers/appMessagesManager.ts:10986` (`muted && !mentioned` не уведомляет);
  - iOS — не читал.
- Значит, @all пробивает заглушение ровно как личное упоминание, если сервер ставит `mentioned` каждому участнику. Клиентам тут патч не нужен.

### Права
- Хранение: `chats.default_banned_rights bigint` (`1_teamgram.sql:181`), `channels.default_banned_rights int` со знаком (`migrate-20261103-channels.sql:32`), плюс права отдельного участника супергруппы.
- В `BannedRights` младшие 32 бита — флаги, старшие — `until_date` (`third_party/teamgram-proto/mtproto/chat_banned_rights.go:25-46`).
- Неизвестные биты теряются везде:
  - кодек разбирает только известные флаги 0–28 (`codec_schema.tl.pb.go:43931-44020`);
  - `ToBannedRights` переносит только известные поля (`chat_banned_rights.go:88+`);
  - `channelperm.BannedMask` отвергает лишние биты (`pkg/channelperm/rights.go:391, 569`).
- `chatBannedRights#9f120418` слоя 233 занимает биты 0–8, 10, 15, 17–28 (`tools/tllayergen/schema/api_233.tl:1306`). Свободны 9, 11–14, 16, 29–31. Новые биты Telegram добавляет по порядку: 26 `edit_rank` → 27 `send_reactions` → 28 `manage_linked_peers`.

## Как клиенты ведут упоминания и права (прочитано 2026-11-21)

### Подсказки после «@»
Ни в одном клиенте строка подсказки не может быть «не пиром». Строку «@all» добавляет патч в каждом из четырёх клиентов.
- **Android.**
  - Участники собираются в `AND/ui/Adapters/MentionsAdapter.java:1310`, только для групп и мегагрупп (`!ChatObject.isChannel(chat) || chat.megagroup`). Поиск на сервере в мегагруппе — отдельно, `:1493-1525`.
  - Оба пути идут через `showUsersResult` (`:1653-1676`), список — `ArrayList<TLObject>`, фильтр убирает ботов и чаты.
  - Ячейка (`:2033-2040`) умеет `setUser`, `setChat`, `setText`.
  - Выбор — `AND/ui/ChatActivity.java:7332-7406`: есть имя пользователя — вставляется `"@"+username+" "`, нет — имя со `URLSpanUserMention`.
- **iOS.**
  - Запрос — `IOS/TelegramUI/Sources/ChatInterfaceStateContextQueries.swift:136-199` (`searchPeerMembers(... scope: .mention)`), результат `.mentions([EnginePeer])`.
  - Панель `MentionChatInputContextPanelNode.swift:123-135` строит записи только из `EnginePeer`, вставка — `:161-173`.
- **tdesktop.**
  - `TD/chat_helpers/field_autocomplete.cpp:220-232`: `MentionRow` держит `not_null<UserData*>`.
  - Строки собираются в `updateFiltered` (`:491, 596-660`).
  - Выбор — `:1609`, `MentionChosen{user, mention}` (`field_autocomplete.h:77-81`); вставка — `:2033-2044`, `field->insertTag('@' + data.mention)`.
- **Web K.**
  - `TWEB/components/chat/mentionsHelper.ts:28-68`: `getMentions`, затем `render([{peerId, description}])`, клик — `chatInput.mentionUser(peerId)` (`:20-22`).
  - Вставка — `TWEB/components/chat/input.ts:2897-2921`.

### Сущность при отправке
- tdesktop локальные Mention не шлёт: `TD/api/api_text_entities.cpp:300-312`.
- iOS сам ставит `.mention` при отправке: `ChatControllerNode.swift:5021` вызывает `generateTextEntities(.all)`, `.mention` входит в `.all` (`IOS/TextFormat/Sources/GenerateTextEntities.swift:105`).
- Android по пути выбора упоминаний их не шлёт (вывод, `getEntities` целиком не читал).
- Итог: сервер сам строит сущность над `@all` и не дублирует пришедшую от iOS.

### Показ
- Android подсвечивает сам регэкспом `(^|\s|\()@[a-zA-Z\d_]{1,32}` (`AND/messenger/MessageObject.java:7965`); сущность Mention — `URLSpanNoUnderline` (`:8539-8542`).
- iOS, tdesktop и Web K подсвечивают по сущности сервера (iOS: `ChatMessageTextBubbleContentNode.swift:476-490`; Web K: `TWEB/lib/richTextProcessor/wrapRichText.ts:797-809`).
- Нажатие сейчас везде ищет имя пользователя `all` и кончается ошибкой «не найдено»:

| Клиент | Путь |
|---|---|
| Android | `AND/ui/ChatActivity.java:37208-37218` → `openByUserName("all")` |
| iOS | `IOS/TelegramUI/Sources/ChatController.swift:9854-9918` `openPeerMention` → `resolvePeerByName` → `Resolve_ErrorNotFound` |
| tdesktop | `TD/core/click_handler_types.cpp:745-762` `MentionClickHandler` → `showPeerByLink{usernameOrId="all"}` |
| Web K | ссылка `t.me/all` из `wrapRichText.ts:803` |

### Упомянули меня
- Счётчик и переход: Android `AND/messenger/MessagesStorage.java:12372` (`mentioned && media_unread`), tdesktop `TD/history/history_item.cpp:1855-1857, 1891-1897`, Web K `appMessagesManager.ts:9466-9469`.

### Экран «Разрешения»

| Клиент | Строки прав | Как флаги переходят в TL |
|---|---|---|
| Android | `AND/ui/ChatUsersActivity.java:424-431` (права по умолчанию), `:1223` (переключение), `:1131`, `:2295` (`messages.editChatDefaultBannedRights`) | `AND/tgnet/TLRPC.java:208-320`: `readParams` хранит сырые `flags`, `serializeToStream` меняет только известные биты; но экран копирует права по полю в новый объект (`ChatUsersActivity.java:124, 289-311`) — неизвестный бит теряется. `FLAG_31` есть (`AND/tgnet/TLObject.java:46`). |
| iOS | `IOS/PeerInfoUI/Sources/ChannelPermissionsController.swift:603-616` (`allGroupPermissionList`), правка `:694-698, 791-795` | `IOS/TelegramCore/Sources/ApiUtils/TelegramChannelBannedRights.swift:8-22`: сырые флаги сохраняются (`rawValue: flags`, `Int32`, `SyncCore_TelegramChatBannedRights.swift:6`), известные — до `1 << 28` (`:27-37`). |
| tdesktop | `TD/boxes/peers/edit_peer_permissions_box.cpp:75-105` | `ChatRestriction` до `1 << 28` (`TD/data/data_chat_participant_status.h:51-76`); `ChatBannedRightsFlags` и `RestrictionsToMTP` (`.cpp:65-77, 147-176`) собирают флаги заново — неизвестный бит теряется. |
| Web K | `TWEB/components/sidebarRight/tabs/groupPermissions/sharedPermissions.ts:82-86` | `takeOut()` (`:135-160`) собирает `pFlags` с нуля — неизвестный бит теряется. |

### Ошибка отправки
- Android показывает ошибку `CHAT_SEND_*_FORBIDDEN` плашкой; незнакомый код этого вида — сырым текстом ошибки (`AND/ui/Components/AlertsCreator.java:524-560`).
- tdesktop, iOS, Web K — не читал.

## Дизайн

### 1. Что такое @all в тексте
- Новый пакет `pkg/mentionall`: `Find(text, entities) []Span`. Правило:
  - `@all` в любом регистре (`@all`, `@All`, `@ALL`), как имена пользователей Telegram;
  - перед ним начало текста, пробельный знак или `(` — как в регэкспе Android (`MessageObject.java:7965`);
  - после — конец текста или знак не из `[A-Za-z0-9_]`: `@all,` и `@all!` — да, `@allison` и `@all_team` — нет;
  - не внутри сущностей `code`, `pre`, `url`, `textUrl`.
- `RemakeMessage` для каждого найденного места ставит `messageEntityMention` ровно над `@all` (4 единицы UTF-16) без пользователя. Сущность Mention клиента над тем же местом (iOS) заменяется, а не дублируется. Имя `all` как пользователь не ищется.
- Сообщение «с @all» — новое сообщение (не пересланное, без `fwd_from`) в группе или супергруппе, где `Find` нашёл хотя бы одно место. Медиа с подписью и альбом (подпись одного из сообщений) считаются.
- Где @all ничего не делает (решение владельца 3):
  - канал (broadcast), монофорум, личный чат, секретный чат;
  - тред комментариев: сообщение в группе обсуждения, чья вершина треда — копия поста канала (`reply_top_id` на `postCopy`, задача 048).
  
  Там `@all` остаётся текстом с обычной сущностью Mention без пользователя, как любое `@слово` сейчас. Права не проверяются, разворота нет.

### 2. Кто упомянут
- Все участники группы на момент записи сообщения, кроме:
  - автора;
  - ботов (иначе бот в режиме приватности получал бы каждое такое сообщение: `forBot`, `sync.pushChannelUpdates_handler.go:137`; `botprivacy`, `msg.sendMessageV2_handler.go:706`);
  - скрытых участников — призрака поддержки (`channel_participants.hidden`, `chat_participants.hidden`, ADR 0048). @all не вызывает `mentionedGhostsJoin` (`channel_send.go:435`);
  - не участников: вышедших, исключённых, гостей обсуждения (`StateLinked`).
- Личные упоминания и ответ в том же сообщении работают как сейчас. Кто упомянут и лично, и через @all, получает одно упоминание.

### 3. Обычные группы
- `ReceiveIncoming`, ветка `PEER_CHAT`: сообщение с @all и получатель не автор, не бот, не скрытый → `Mentioned = true`, `MediaUnread = true`.
- Флаг «с @all» считает `sendChatMessages` один раз и передаёт в `inbox.sendUserMessageToInboxV2` вместе с сообщением (новое поле запроса inbox), а не каждый получатель заново. Список ботов и скрытых у `sendChatMessages` уже есть (`chat.Walk`, `hasBot`).
- Дальше без изменений: `unread_mentions_count`, `getUnreadMentions`, `readMentions`, пуш сквозь заглушение.
- Цена — та же копия на получателя, что и сейчас; не больше 200 строк.

### 4. Супергруппы
- В той же транзакции `SendChannel` под блокировкой канала, после строк личных упоминаний:
  `INSERT IGNORE INTO channel_message_mentions (channel_id, user_id, message_id, ...) SELECT ... FROM channel_participants p JOIN users u ON u.id = p.user_id WHERE p.channel_id = ? AND p.state = <участник> AND p.user_id <> ? AND p.hidden = 0 AND u.is_bot = 0`.
  Отметки бота в `channel_participants` нет, она в `users.is_bot` (`1_teamgram.sql:583`); `hidden` — `migrate-20261113-support-ghost.sql:22`. Индекс `channel_members (channel_id, state, role)` есть (`migrate-20261103-channels.sql:120`).
- Тогда без изменений работают: счётчик непрочитанных упоминаний, история и поиск непрочитанных, прочтение, темы форума (`forum.go:1011`), удаление.
- **Рассылка.** Список всех участников в событие Kafka не кладётся. Новое поле `mention_all bool` в событии канала (`EmitChannelPush`), в `sync.pushChannelUpdates` и в `ChannelEvent` пушей. Получатель упомянут, если он в `Mentioned` или `mention_all` и он не автор, не бот, не скрытый и вступил не позже даты сообщения (`channel_participants.date`). Так флаг в обновлении совпадает со строками упоминаний.
- **Предел.** Строки пишутся в транзакции с блокировкой канала. Для 200 000 участников это секунды (оценка, не замер). Поэтому @all в супергруппе, где участников больше `mention_all_max_members`, отклоняется той же ошибкой, что и запрет (п. 6). Значение по умолчанию — 10 000, в настройке `msg` (решение 6). При ≤100 пользователях Pluma предел не достигается, но держит худший случай в известных рамках.
- Гигагруппа: писать там могут только админы (`pkg/channelperm/channelperm.go:208-213`), предел тот же.

### 5. Правка, удаление, пересылка, отложенные
- **Правка.** Упоминания при правке не пересчитываются (`msg/internal/dao/edit.go:49` оставляет `row.Mentioned`). @all ведёт себя как личное упоминание: добавленный правкой не упоминает и не уведомляет; убранный правкой не снимает уже записанные упоминания. Подсветка следует тексту. Право проверяется и при правке: участник с запретом не может правкой добавить @all (`CHAT_SEND_MENTION_ALL_FORBIDDEN`), иначе он показал бы подсвеченное @all, которое ему запрещено. Как Telegram пересчитывает личные упоминания при правке — не проверено (решение 5).
- **Удаление.** Как у личных упоминаний: в супергруппе строки `channel_message_mentions` удаляются вместе с сообщением (`biz/channel/internal/dao/delete.go:239`), в обычной группе удаляются копии получателей. Счётчики пересчитываются тем же кодом. Отдельного кода нет, но нужен тест.
- **Пересылка.** Пересланное сообщение с `@all` никого не упоминает: `fwd_from` исключает его в п. 1. Сущность Mention остаётся, как у пересланного личного упоминания.
- **Отложенные.** Разворот — в момент настоящей отправки, по участникам на этот момент. Право проверяется дважды: при постановке в очередь и при отправке. Если при отправке права уже нет, сообщение уходит без разворота (сущность остаётся). Отклонять отложенное в момент отправки некому: автора рядом нет (`scheduled.go:334`, решение 7).

### 6. Кто может писать @all и ошибка
- **Хранение — бит прав группы.** Новый флаг `mention_all:flags.31?true` в `chatBannedRights`. Смысл как у остальных: бит стоит — запрещено. Подробно и почему так — ADR 0076.
  - Права по умолчанию группы (`messages.editChatDefaultBannedRights`): бит не стоит — @all могут все (по умолчанию), стоит — только админы.
  - Права отдельного участника супергруппы (`channels.editBanned`): запрет одному человеку.
  - Создатель и админы ограничениям по умолчанию не подчиняются, как в Telegram: ровно «только админы».
  - В обычной группе прав отдельного участника нет; админ обычной группы — `chat_participants` с правами админа или создатель.
- **Маркер.** Клиенты Pluma с этой функцией в каждом исходящем `chatBannedRights` ставят бит 30 `mention_all_known:flags.30?true`. Сервер в `messages.editChatDefaultBannedRights` и `channels.editBanned`:
  - бит 30 стоит — берёт бит 31 из запроса;
  - бита 30 нет — оставляет сохранённый бит 31;
  - бит 30 не хранит и никому не отдаёт.
  
  Так старая сборка клиента, которая при любой правке «Разрешений» или исключений присылает права без бита 31 (Android, tdesktop, Web K, см. таблицу выше), не сбрасывает «только админы» на «все».
- **Проверка.**
  - Супергруппа: новое действие `channelperm.MentionAll` (бит в `BannedMask`, `memberBits`), проверка в `checkSend` (`channel_send.go:459-475`) по `channelperm.MessageActions`, если в сообщении есть @all по п. 1.
  - Обычная группа: проверка в `sendChatMessages` до `RunBox`: участник не создатель и не админ, а в `chat.DefaultBannedRights` стоит бит 31.
  - Правка (`msg.editMessageV2`) — та же проверка, если в новом тексте есть @all.
- **Ошибка — `CHAT_SEND_MENTION_ALL_FORBIDDEN` (400).** Вид `CHAT_SEND_*_FORBIDDEN` Android уже показывает плашкой (`AlertsCreator.java:524`). Патч Android подставляет свой текст ключом, остальные клиенты — по своему разбору ошибок (часть 7). Клиент с патчем запрещённому участнику строку подсказки не показывает и до отправки сам показывает тот же текст. Ошибка сервера — защита от старой сборки и ручного ввода. Решение 2.
- **Супергруппа больше `mention_all_max_members`** — та же ошибка (п. 4).
- Журнал действий супергруппы пишет смену прав по умолчанию как сейчас (`channelAdminLogEventActionDefaultBannedRights`), клиенты с патчем покажут новую строку в разнице прав.

### 7. Протокол и proto
- TL-поле не попадает в копию схемы tdesktop `tools/tllayergen/schema/api_233.tl`. Свои поля — в отдельном файле `tools/tllayergen/schema/pluma.tl`; генератор накладывает их на конструкторы слоя (он уже добавляет `flags.N?true` известным конструкторам, ADR 0045:11). Повторный запуск ничего не меняет.
- Правки копии proto — коммитами `third_party(proto):` с пометкой `// pluma:` (ADR 0009):
  - поля `MentionAll`, `MentionAllKnown` в `ChatBannedRights`, кодек;
  - `BANNED_MENTION_ALL = 1 << 31` в `chat_banned_rights.go`, `ToBannedRights` и `ToChatBannedRights`;
  - разбор бита 30 только на входе.
- Тест генератора падает, если очередной `api_*.tl` займёт у `chatBannedRights` бит 30 или 31.
- `channels.default_banned_rights` и `channel_participants.banned_rights` — `int(11)` со знаком (`migrate-20261103-channels.sql:32, 108`): бит 31 даёт отрицательное число. Чтение и запись идут через `uint32`; тест на круг «записать — прочитать» с битом 31 обязателен. Колонку не меняем.
- `help.getAppConfig` получает `pluma_mention_all_max_members` (п. 4), чтобы клиенты не предлагали @all в слишком большой группе.

### 8. Клиенты
Патчи — в `ci/patch.py` каждого клиента, записи в `clients/patches/*.md`. Тексты — только ключами локализации во всех 42 языках (`pkg/langpack/own.json`, ADR 0046; ключи: Android `PlumaMentionAll*`, iOS и Web K `Pluma.MentionAll.*`, tdesktop `lng_pluma_mention_all_*`).
- **Схема.** Поле `mention_all` (бит 31) и маркер (бит 30) в `chatBannedRights`: Android `TLRPC.java` (`TL_chatBannedRights`), tdesktop `api.tl` и `ChatRestriction`, Web K `layer.d.ts` и схема, iOS — флаг в `TelegramChatBannedRightsFlags` (сырые флаги уже проходят, `TelegramChannelBannedRights.swift:10, 22`). Маркер ставится в одном месте сборки: Android `serializeToStream` `TL_chatBannedRights`, tdesktop `RestrictionsToMTP`, Web K `takeOut()`, iOS — при отправке в `TelegramChannelBannedRights.swift`.
- **Строка подсказки.** Первая строка, если:
  - чат — обычная группа или мегагруппа; не канал, не монофорум, не тред комментариев;
  - запрос пуст или начало слова `all` без учёта регистра (`@`, `@a`, `@al`, `@all`);
  - пользователь может писать @all (создатель, админ или нет запрета по умолчанию и своего);
  - в мегагруппе участников не больше `pluma_mention_all_max_members`.
  
  Вид: аватар группы, имя — «Упомянуть всех» (ключ), вторая строка — `@all`. Выбор вставляет текст `@all ` без `mentionName`. Места: Android `MentionsAdapter` (оба пути, свой тип элемента) и `ChatActivity.java:7332-7406`; iOS — своя запись панели `MentionChatInputContextPanelNode`; tdesktop — вариант `MentionRow` без пользователя и выбор `MentionChosen`; Web K — элемент без `peerId` в `mentionsHelper.ts`.
- **Показ.** Отдельного патча нет: подсвечивает сущность сервера (iOS, tdesktop, Web K) и регэксп Android.
- **Нажатие на `@all`.** Ничего не делает (решение 3). Перехват в четырёх местах таблицы «Показ». Имя `all` на сервере в `contacts.resolveUsername` не занимается: это открыло бы пира.
- **Переключатель в «Разрешениях».** Строка «Упоминать всех (@all)» в правах по умолчанию группы и супергруппы, после «Закрепление сообщений». В супергруппе — та же строка в исключениях участника (решение 4). Счётчик «N/M» разрешений на экране группы учитывает её. Места — таблица «Экран Разрешения».
- **Ошибка.** `CHAT_SEND_MENTION_ALL_FORBIDDEN` — свой текст ключом во всех четырёх. Android — ветка в `AlertsCreator.java:524-560`; остальные — где клиент разбирает ошибки отправки (найти при реализации).
- **Тексты (ключи):** имя строки подсказки; название права; текст ошибки «Упоминать всех в этой группе могут только админы».

## Части работы и порядок
1. **Протокол.** `pluma.tl` и наложение в `tllayergen`, правки proto (`third_party(proto):`), тест генератора на биты 30/31, `chat_banned_rights.go`.
2. **Права на сервере.** `channelperm.MentionAll`, маркер в `messages.editChatDefaultBannedRights` и `channels.editBanned`, проверка в отправке обычной группы и супергруппы, в правке и в отложенных, ошибка `CHAT_SEND_MENTION_ALL_FORBIDDEN`, `pluma_mention_all_max_members` в app config.
3. **Распознавание.** `pkg/mentionall`, сущность в `RemakeMessage`, исключения: пересылка, каналы, монофорумы, треды комментариев.
4. **Разворот в обычных группах.** Флаг в inbox, `ReceiveIncoming`.
5. **Разворот в супергруппах.** `INSERT … SELECT`, `mention_all` в событиях Sync и пушей, правило даты вступления, предел.
6. **Тесты сервера** (раздел «Тесты»), `go run ./tools/apicoverage`, `TESTING-BACKLOG.md`.
7. **Клиенты.** Четыре патча (раздел 8 дизайна), ключи в `own.json` на 42 языка, записи реестров `clients/patches/*.md`. Клиенты делаются вместе, без одной платформы впереди.

Части 1–6 — ветка сервера, часть 7 — ветки клиентов `task/119-*`.

## Тесты
- **Модульные.**
  - `pkg/mentionall`: регистр, границы (`@all,`, `(@all)`, `@allison`, `@all_x`, `e@all`), UTF-16 смещения с эмодзи перед `@all`, внутри `code`/`pre`/`url`, замена сущности клиента без дубля.
  - `channelperm`: `MentionAll` — участник с запретом по умолчанию, со своим запретом, админ, создатель.
  - Маркер: правка прав без бита 30 сохраняет бит 31; с битом 30 — ставит и снимает; бит 30 не возвращается.
  - Кодек: круг бит 31 и 30 в `chatBannedRights`; тест генератора на занятость битов.
- **Интеграционные** (`pkg/testinfra`, MySQL, Redis, Kafka).
  - Обычная группа: @all → у каждого участника кроме автора, бота и призрака `mentioned`, `media_unread`, `unread_mentions_count` +1; `getUnreadMentions`, `readMentions`; удаление с `revoke` пересчитывает счётчик.
  - Супергруппа: строки `channel_message_mentions` на участников, счётчик диалога и темы форума, `readMentions`, удаление.
  - Исключения: пересланное, тред комментариев, канал, монофорум — без упоминаний.
  - Права: запрет по умолчанию → `CHAT_SEND_MENTION_ALL_FORBIDDEN` участнику, админ проходит; запрет участнику через `editBanned`; правка с добавлением @all; отложенное при потере права.
  - `channels.default_banned_rights` с битом 31: запись, чтение, переход обычной группы в супергруппу сохраняет бит.
  - Предел `mention_all_max_members`.
  - Sync и пуш: `mention_all` в событии, участник, вступивший после сообщения, не упомянут; пуш в заглушённой группе проходит (`push/internal/core`).
- **e2e** (`test/e2e`, `pkg/mtclient`): группа и супергруппа из трёх пользователей; второй заглушил группу; первый пишет «привет @all» → у второго и третьего `updateNewMessage`/`updateNewChannelMessage` с `mentioned`, `media_unread`; `messages.getUnreadMentions` отдаёт сообщение; запрет в правах → ошибка участнику, админ отправляет.
- Тест, падающий без изменения: интеграционный тест обычной группы (без п. 3 `mentioned` не ставится).

## Проверки владельца (в `TESTING-BACKLOG.md`)
1. **Android:** в группе набрать «@» — первая строка «Упомянуть всех»; отправить; у второго участника (заглушил группу) пришло уведомление, в списке чатов значок «@», кнопка перехода к упоминанию ведёт к сообщению. Нажатие на `@all` ничего не делает.
2. **iOS:** то же; уведомление при закрытом приложении в заглушённой группе.
3. **Desktop:** то же; подсказка в поле ввода, подсветка в сообщении.
4. **Web K:** то же.
5. **Права:** админ в «Разрешениях» выключает «Упоминать всех» на одном клиенте — строка подсказки пропадает у участника на трёх других, отправка `@all` вручную даёт понятный текст ошибки; админ отправляет. После правки других прав на старой сборке запрет не сбросился.
6. **Супергруппа с темами:** @all в теме — счётчик упоминаний темы.
7. **Комментарии канала и канал:** строки «@all» нет, вручную набранное `@all` никого не упоминает.

## Решения к подтверждению
1. **Хранение запрета — бит 31 `chatBannedRights`, маркер — бит 30** (не хранится). Новых методов и полей `chatFull` нет; права по умолчанию, исключения участника, журнал действий и экраны «Разрешения» — существующие (ADR 0076).
2. **Запрещённому — ошибка `CHAT_SEND_MENTION_ALL_FORBIDDEN`**, а не тихая отправка без разворота. Клиент с патчем прячет строку и предупреждает до отправки.
3. **Нажатие на `@all` ничего не делает.** Вариант — открыть список участников группы.
4. **Строка «Упоминать всех» и в исключениях участника супергруппы**, не только в правах по умолчанию.
5. **Правка как у личного упоминания:** добавленный правкой @all не уведомляет, убранный не снимает упоминания; право проверяется и при правке.
6. **Предел супергруппы — 10 000 участников** (`mention_all_max_members`), сверх — ошибка запрета.
7. **Отложенное, у автора которого к отправке пропало право,** уходит без разворота.
8. **Не упоминаются боты и скрытые участники (призрак поддержки).**
9. **Регистр и границы:** `@All`, `@ALL` тоже работают; `@allison`, `@all_x` — нет.
10. **Группа обсуждения канала:** @all работает в самой группе, но не в тредах комментариев к постам.

## Альтернативы
- **А. Новый метод и флаг в `chatFull`/`channelFull`.** Свой TL-метод с новым id во всех четырёх клиентах, маршрут в `session.yaml`, нет запрета отдельному участнику, переключатель надо кормить отдельным запросом: экраны «Разрешения» читают права из `chat`/`channel`. Отклонено (ADR 0076).
- **Б. Настройка в app config или текстовой командой.** Не по группе или не похоже на Telegram. Отклонено.
- **В. Свой конструктор сущности `messageEntityMentionAll`.** Правка сетевого слоя четырёх клиентов ради того, что даёт стандартная Mention. Отклонено.
- **Г. Флаг на сообщении вместо строк упоминаний в супергруппе.** Нет состояния «прочитано» на человека — пришлось бы переписать счётчики, историю, прочтение, темы. Отклонено; предел п. 4 закрывает большие группы.

## Не проверено
- Telegram @all не имеет: сверять не с чем.
- iOS: уведомление в заглушённой группе за упоминание при открытом приложении (Android, tdesktop, Web K прочитаны).
- Разбор ошибки `CHAT_SEND_*_FORBIDDEN` в tdesktop, iOS, Web K.
- Ставит ли iOS сущность Mention на `@all` в любом регистре.
- Сохраняет ли iOS бит 31 на всём пути сохранения прав; как Swift и JS переносят `1 << 31` (знаковое `Int32`, побитовые операции JS) — проверить на клиентах.
- Проверяет ли кодогенератор tdesktop маску флагов (`lib_tl` в выгрузке пуст); для старых клиентов лишний флаг `true` байтов не занимает (грамматика TL, core.telegram.org).
- Время транзакции разворота на больших N — оценка, не замер.
- Пересчитывает ли Telegram личные упоминания при правке.

## Найдено попутно (не в задаче)
- Обычная группа не проверяет права по умолчанию при отправке: поиск `DefaultBannedRights` в `app/messenger/msg/msg` и `app/bff/messages` пуст; `sendChatMessages` проверяет только членство (`msg.sendMessageV2_handler.go:517-521`). Участник с запретом «отправка сообщений» отправит через клиент без проверки. Отдельная задача.
- В `chat_banned_rights.go` нет константы для `manage_linked_peers` (бит 28): при переводе в `BannedRights` он, по беглому чтению, теряется.

## Не в задаче
- Упоминание роли или списка (@admins и т. п.).
- @all в каналах, монофорумах, тредах комментариев (решение владельца 3).
- Пересчёт упоминаний при правке (п. 5).

## Результат
**Сервер (части 1–6): код написан, не собран и не проверен, не закоммичен.** CachyOS был недоступен всё отведённое время (2026-11-21 21:30 — 2026-11-22 00:25), а на Mac Go и Docker не запускаются; без `protoc` нет и сгенерированных полей `MentionAll`/`MentionAllKnown`, поэтому дерево сейчас не собирается. Работа лежит незакоммиченной в `~/pluma-work/wt-119`.

Что сделано в коде:
- **Протокол.** `tools/tllayergen`: ключ `-overlay` и файл `schema/pluma.tl` (`chatBannedRights#9f120418 … mention_all_known:flags.30?true mention_all:flags.31?true`); генератор и тест `TestOverlayFitsEveryLayer` падают, если слой займёт бит 30/31. `chat_banned_rights.go`: `BANNED_MANAGE_LINKED_PEERS` (1<<28, раньше терялся), `BANNED_MENTION_ALL_KNOWN` (1<<30, только на входе), `BANNED_MENTION_ALL` (1<<31) в `ToBannedRights`/`ToChatBannedRights`/`hasRights`; тест кодека на биты 30/31. Чтение колонок `int` через `uint32` (виды канала и участника, журнал действий).
- **Права.** `channelperm.MentionAll`, `MentionAllBanned`, `WithMentionAll` (маркер), ошибка `CHAT_SEND_MENTION_ALL_FORBIDDEN`. Маркер — в `channel.EditBanned`, `EditDefaultBannedRights`, `chat.editChatDefaultBannedRights`.
- **Распознавание.** `pkg/mentionall` (`Find`, `Mark`, `In`, `MaxMembers = 10000`). `Mark` вызывается после `RemakeMessage`, саму функцию не трогает (параллельная правка сущностей в `wt-ent`).
- **Обычная группа.** `checkChatSend` (права по умолчанию при отправке, постановке в очередь и выходе из очереди; админы и создатель свободны — tdesktop `data_peer.cpp:1795-1800`, Android `ChatObject.java:1918-1948`), `chatMentionAll`, поле `inbox.sendUserMessageToInboxV2.mention_all` (dialog_message_id), `ReceiveIncoming` ставит `mentioned`/`media_unread`. Правка с @all — проверка права.
- **Супергруппа.** `mentionsEveryone` (не канал, не монофорум, не комментарий поста, не пересылка; право; предел), `mentionAllRows` (`INSERT IGNORE … SELECT`, без автора, скрытых, ботов), поле `sync.pushChannelUpdates.mention_all` (id сообщений), `channel.MentionedByAll` в Sync и пушах. Проверка в правке и при постановке в очередь.
- **App config:** `pluma_mention_all_max_members` (`docs/ops/app-config.md`).
- **Строки:** 3 ключа × 4 клиента × 42 языка в `own.json` и `patchkeys.json`.
- **Тесты (написаны, не запускались):** модульные `pkg/mentionall`, `channelperm`, кодек, `tllayergen`, `channel.MentionedByAll`, sync `channelView`, push `Recipients`, appconfig; интеграционные msg (`mention_all_integration_test.go`), biz channel (`TestMentionAllRights`), biz chat (`TestDefaultRightsMentionAll`); e2e `test/e2e/mention_all_test.go`.

Отклонения от дизайна: ошибка 403, а не 400 (так у всего семейства `CHAT_SEND_*_FORBIDDEN`); `mention_all` в событии — список id сообщений, а не флаг (альбом); предел — константа, общая для msg и bff, а не настройка msg; в существующем тесте `TestEditBanned` «неизвестный флаг» теперь бит 29 (бит 30 — маркер).

Осталось: перегенерировать `schema.tl.sync.pb.go` (+codec через `tllayergen -overlay`), `sync.tl.pb.go`, `inbox.tl.pb.go`; gofmt; сборка, vet, тесты, `-race`, интеграционные, e2e, `make lint`, apicoverage; коммиты.

Найдено попутно (не исправлено): `scheduleChannel` не вызывает `RemakeMessage` — у отложенных сообщений супергрупп и каналов нет автоматических сущностей.
