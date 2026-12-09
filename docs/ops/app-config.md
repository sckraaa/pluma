# Конфиг приложения (`help.getAppConfig`)

По ключам этого конфига официальные клиенты включают и выключают функции и выставляют лимиты (задача 015). Сервер отдаёт его в обоих конструкторах `help.getAppConfig`.

## Где лежит и как менять

- **Файл.** `teamgramd/bin/app_config.json`, рядом с `config.json` (он для `help.getConfig`). В образе это `/app/bin/app_config.json`. Файл — JSON-объект, ключи в нём сгруппированы по темам, порядок сохраняется в ответе.
- **Когда читается.** Сервис bff читает файл при старте. Ошибка в файле (не объект, повтор ключа, лишние данные после объекта) не даёт bff запуститься, в логе — причина. После правки нужно перезапустить bff.
- **`hash`.** Считается от содержимого без пробелов и переносов (FNV-1a, 31 бит, не 0). Клиент присылает `hash` своего конфига. Если он совпал, сервер отвечает `help.appConfigNotModified`. Изменение любого значения меняет `hash`, и клиенты забирают новый конфиг при следующем запросе:
  - Android — раз в несколько минут;
  - Web K — когда его копии больше суток;
  - tdesktop — периодически.
- **Тесты.**
  - Каждый ключ файла должен быть в таблицах ниже (`app/bff/configuration/internal/appconfig`).
  - Лимиты папок должны совпадать с константами сервиса диалогов (`app/service/biz/dialog/internal/dao`).

## Как выбраны ключи

- **Источники.** Ключи взяты из кода клиентов, на которых собирается Pluma:
  - Android 12.9.1: `MessagesController.applyAppConfig` и `AppGlobalConfig`;
  - tdesktop v7.0.9: `appConfig().get<…>` и `Data::PremiumLimits`;
  - Web K `346844bf`: `MTAppConfig` и `getLimit`.

  Значения Telegram взяты из примера на [core.telegram.org/api/config](https://core.telegram.org/api/config). Всего клиенты читают около 270 ключей.
- **Если ключа нет в ответе.** Android и tdesktop берут своё значение по умолчанию. У Web K значений по умолчанию нет, такой ключ у него `undefined`.
- **Что в файле.**
  - Лимиты. Где сервер лимит проверяет — его значение. Где не проверяет — значение Telegram.
  - Выключатели того, чего на сервере нет. Они передаются явно, даже если у клиента сейчас такое же значение по умолчанию: значения по умолчанию меняются от версии к версии.
  - Ключи, которые Web K читает для реализованных возможностей и лимитов.
  - Значения Telegram, которые расходятся с клиентскими по умолчанию и важны Pluma (фоновое соединение Android).
- **Premium и бусты (ADR 0041).** Premium есть у всех: значения `_default` равны значениям `_premium`, все ключи `*_level_min` равны нулю, `premium.getBoostsStatus` отвечает уровнем 0: бустов в Pluma нет, а патчи клиентов снимают зависимость от уровня (свои реакции канала — до `reactions.InChatMax`, цвета) и прячут экраны и ссылки бустов (задача 071). Ключ `premium_purchase_blocked` остаётся `true`: это скрывает покупку.
- **Чего в файле нет.**
  - Значения Telegram для конкретного пользователя или сессии: `freeze_*`, `call_requests_disabled`, `phone_country_iso2`, `transcribe_audio_trial_cooldown_until`.
  - Боты и сервисы Telegram: `premium_bot_username`, `premium_invoice_slug`, `ton_*`, `stars_*` с суммами, `weather_search_username` и т. п.
  - `stories_venue_search_username` — бот поиска мест для стикера геопозиции в историях iOS. Бота мест у Pluma нет (задача 099, решение владельца 2026-11-16, `docs/ops/inline-bots.md`). Боты `@gif` и `@pic` клиенты берут из `help.getConfig`, а не отсюда.
  - Настройки внутренностей клиента (видео-кружки, очереди загрузки, анимации). Здесь подходят значения клиента по умолчанию.

Клиенты в таблицах: A — Android, D — Desktop (tdesktop), W — Web K, I — iOS (указан там, где ключ читает только он), M — нативное приложение для macOS (задача 122).

## Premium и платежи

| Ключ | Значение | Читают | Почему |
|---|---|---|---|
| `voip_enable_stun_marking` | `false` | I | Метка STUN Telegram в звонках: нашему coturn она не нужна (`docs/tasks/077-research/network.md`). |
| `groupcall_video_participants_max` | `30` | A I | Сколько камер одновременно в групповом звонке (задача 093, ADR 0059 §9): столько же отдаёт `groupCall.unmuted_video_limit`, и столько видео пересылает SFU (`Limits.MaxVideos`). Android читает в `MessagesController.java:3172`, по умолчанию 30 (`:1630`); iOS — `PresentationCallManager.swift:200`. |
| `conference_call_size_limit` | `100` | A I D | Сколько участников в конференции (задача 117, ADR 0075 §9): столько же пускает сервер (`groupcalls.MaxParticipants`, сверх — `GROUPCALL_PARTICIPANTS_TOO_MUCH`). tdesktop не даёт войти по ссылке в полную (`main_app_config.cpp:154-158`), Android читает в `MessagesController.java:4803-4808`, iOS — `UserLimitsConfiguration.swift:186`; по умолчанию у tdesktop тоже 100 (в тестовом режиме 5). |
| `premium_purchase_blocked` | `true` | A D W | Оплаты нет (ADR 0041): клиенты скрывают покупку Premium. По умолчанию у Android `false`, у tdesktop `true`. |
| `premium_promo_order` | `["more_upload", "double_limits", "folder_tags", "message_privacy", "profile_badge"]` | A W | Экран Premium показывает только перечисленное. Реализовано: файлы 4 ГБ, лимиты папок и других возможностей (задача 025), теги папок, «только контакты и Premium», значок у имени. |
| `premium_gift_attach_menu_icon` | `false` | A | Подарка Premium нет. |
| `premium_gift_text_field_icon` | `false` | A | Подарка Premium нет. |
| `stars_purchase_blocked` | `true` | A W | Покупки звёзд нет. |
| `stars_gifts_enabled` | `false` | A | Подарков за звёзды нет. У Android по умолчанию `true`. |
| `stargifts_blocked` | `true` | A | Подарков за звёзды нет. |
| `enable_gifts_in_profile` | `false` | A | Вкладка подарков в профиле. У Android по умолчанию `true`. |
| `stars_paid_messages_available` | `false` | A D | Платных сообщений нет. У Android по умолчанию `true`. |
| `giveaway_gifts_purchase_available` | `false` | A D | Розыгрышей нет. |
| `channel_revenue_withdrawal_enabled` | `false` | A | Вывода дохода каналов нет. |
| `starref_program_allowed` | `false` | A D | Партнёрских программ ботов нет. |
| `starref_connect_allowed` | `false` | A D | Партнёрских программ ботов нет. |

## Бусты

| Ключ | Значение | Читают | Почему |
|---|---|---|---|
| `channel_color_level_min` | `0` | A D | Уровень буста не нужен: всё открыто всем (ADR 0041). |
| `channel_bg_icon_level_min` | `0` | A D | Уровень буста не нужен: всё открыто всем (ADR 0041). |
| `channel_profile_bg_icon_level_min` | `0` | A D | Уровень буста не нужен: всё открыто всем (ADR 0041). |
| `channel_profile_color_level_min` | `0` | I | Уровень буста не нужен: всё открыто всем (ADR 0041). Читает только iOS (`Premium.swift:295`). |
| `channel_emoji_status_level_min` | `0` | A D | Уровень буста не нужен: всё открыто всем (ADR 0041). |
| `channel_wallpaper_level_min` | `0` | A D | Уровень буста не нужен: всё открыто всем (ADR 0041). |
| `channel_custom_wallpaper_level_min` | `0` | A D | Уровень буста не нужен: всё открыто всем (ADR 0041). |
| `channel_restrict_sponsored_level_min` | `0` | A D | Уровень буста не нужен: всё открыто всем (ADR 0041). |
| `channel_autotranslation_level_min` | `0` | A D | Уровень буста не нужен: всё открыто всем (ADR 0041). |
| `group_transcribe_level_min` | `0` | A D | Уровень буста не нужен: всё открыто всем (ADR 0041). |
| `group_emoji_stickers_level_min` | `0` | A D | Уровень буста не нужен: всё открыто всем (ADR 0041). |
| `group_profile_bg_icon_level_min` | `0` | A D | Уровень буста не нужен: всё открыто всем (ADR 0041). |
| `group_emoji_status_level_min` | `0` | A D | Уровень буста не нужен: всё открыто всем (ADR 0041). |
| `group_wallpaper_level_min` | `0` | A D | Уровень буста не нужен: всё открыто всем (ADR 0041). |
| `group_custom_wallpaper_level_min` | `0` | A D | Уровень буста не нужен: всё открыто всем (ADR 0041). |

## Приватность

| Ключ | Значение | Читают | Почему |
|---|---|---|---|
| `new_noncontact_peers_require_premium_without_ownpremium` | `false` | A D | Настройку «писать могут только контакты и Premium» сервер разрешает всем: Premium есть у всех (ADR 0041). |
| `autoarchive_setting_available` | `false` | A D W | «Архивировать новые чаты»: сервер хранит настройку, но не применяет. У Telegram `true`. |

## Папки

| Ключ | Значение | Читают | Почему |
|---|---|---|---|
| `dialog_filters_enabled` | `true` | A D | Папки есть (задача 013), у Telegram `true`. По умолчанию у клиентов `false`. |
| `dialog_filters_limit_default` | `30` | A D W | Проверяет сервер (`DIALOG_FILTERS_TOO_MUCH`). |
| `dialog_filters_limit_premium` | `30` | A D W | Проверяет сервер. Без ключа Android берёт 20. |
| `dialog_filters_chats_limit_default` | `200` | A D W | Премиальное для всех (ADR 0041). Проверяет сервер (`FILTER_INCLUDE_TOO_MUCH`). |
| `dialog_filters_chats_limit_premium` | `200` | A D W | Проверяет сервер. |

## Закреплённые чаты

Сервер эти лимиты не проверяет и принимает любое число. Значения — Telegram.

| Ключ | Значение | Читают | Почему |
|---|---|---|---|
| `dialogs_pinned_limit_default` | `10` | D W | Закреплённые чаты в списке. Премиальное для всех (ADR 0041). |
| `dialogs_pinned_limit_premium` | `10` | D W | То же с Premium. |
| `pinned_dialogs_count_max_default` | `10` | A | То же для Android, у него свой ключ. |
| `pinned_dialogs_count_max_premium` | `10` | A | То же с Premium. Без ключа Android берёт 5. |
| `dialogs_folder_pinned_limit_default` | `200` | D W | Закреплённые чаты в архиве. Премиальное для всех (ADR 0041). |
| `dialogs_folder_pinned_limit_premium` | `200` | D W | То же с Premium. |
| `saved_dialogs_pinned_limit_default` | `100` | A D W | Закреплённые чаты в «Избранном». Премиальное для всех (ADR 0041). |
| `saved_dialogs_pinned_limit_premium` | `100` | A D W | То же с Premium. |
| `topics_pinned_limit` | `5` | A D W | Закреплённые темы форума. |
| `forum_upgrade_participants_min` | `0` | A D W | С какого числа участников владелец может включить темы. Без ключа Android и tdesktop берут 200, Web K не включает никогда; в Pluma столько участников не наберётся. |

## Длины текстов и загрузка

| Ключ | Значение | Читают | Почему |
|---|---|---|---|
| `message_length_limit_default` | `4096` | A D | Как `message_length_max` в `help.getConfig`. Сервер длину не проверяет. |
| `message_length_limit_premium` | `4096` | A D | Длинных сообщений с Premium сервер не реализует. Клиенты по умолчанию берут 8192. |
| `caption_length_limit_default` | `4096` | A D W | Премиальное для всех (ADR 0041). Сервер проверяет. |
| `caption_length_limit_premium` | `4096` | A D W | Как у Telegram (задача 025). Сервер проверяет. |
| `about_length_limit_default` | `140` | A D W | Премиальное для всех (ADR 0041). Сервер проверяет. |
| `about_length_limit_premium` | `140` | A D W | Как у Telegram (задача 025). |
| `quote_length_max` | `1024` | A D W | Как у Telegram. |
| `upload_max_fileparts_default` | `8000` | A D W | 4 ГБ частями по 512 КБ у всех (ADR 0041, задача 071). |
| `upload_max_fileparts_premium` | `8000` | A D W | Как у Telegram: 4 ГБ с Premium (задача 025). |

## Лимиты того, чего на сервере нет

Ничего не включают, но Web K без них получает `undefined` в `getLimit`. Значение — бесплатное значение Telegram для всех.

| Ключ | Значение | Читают | Почему |
|---|---|---|---|
| `channels_limit_default` | `1000` | A D W | Премиальное для всех (ADR 0041). Проверяет сервер. |
| `channels_limit_premium` | `1000` | A D W | Как у Telegram (задача 025). |
| `channels_public_limit_default` | `20` | A D W | Премиальное для всех (ADR 0041). Проверяет сервер. |
| `channels_public_limit_premium` | `20` | A D W | Как у Telegram (задача 025). |
| `recommended_channels_limit_default` | `10` | A D W | Каналов пока нет. |
| `recommended_channels_limit_premium` | `10` | A D W | Каналов пока нет. |
| `chatlist_invites_limit_default` | `100` | A D W | Премиальное для всех (ADR 0041). Проверяет сервер. |
| `chatlist_invites_limit_premium` | `100` | A D W | Проверяет сервер. |
| `chatlists_joined_limit_default` | `20` | A D W | Премиальное для всех (ADR 0041). Проверяет сервер. |
| `chatlists_joined_limit_premium` | `20` | A D W | Проверяет сервер. |
| `saved_gifs_limit_default` | `400` | A D W | Премиальное для всех (ADR 0041). Проверяет сервер. |
| `saved_gifs_limit_premium` | `400` | A D W | Как у Telegram (задача 025). |
| `stickers_faved_limit_default` | `5` | A D W | Избранных стикеров нет. |
| `stickers_faved_limit_premium` | `5` | A D W | Избранных стикеров нет. |
| `reactions_user_max_default` | `3` | A D W | Реакций одного человека на сообщение: как в Telegram Premium, у всех (задача 053, решение владельца). Тот же лимит — теги в «Избранном». |
| `reactions_user_max_premium` | `3` | A D W | То же значение; клиенты по умолчанию ждут 3. |
| `reactions_uniq_max` | `11` | A D W | Разных реакций на одно сообщение, как в Telegram. Android число не применяет и берёт своё 11. |
| `reactions_in_chat_max` | `100` | A | Реакций, которые группа может разрешить (`messages.setChatAvailableReactions`), как в Telegram. |
| `ringtone_size_max` | `102400` | A I D | Наибольший файл своей мелодии уведомлений, байт (задача 084). То же значение клиенты берут без ключа; сервер проверяет (`pkg/ringtones`). |
| `ringtone_duration_max` | `5` | A I D | Наибольшая длительность мелодии, секунд. Сервер проверяет. |
| `ringtone_saved_count_max` | `100` | I D | Сколько мелодий хранит аккаунт. Сервер проверяет. |
| `contact_note_length_limit` | `128` | A I D | Длина личной заметки о контакте (задача 084). Сервер обрезает более длинную (`pkg/contactnotes`). |

## Telegram Business

Задача 105, ADR 0067. Telegram значений не публикует: взяты умолчания клиентов. Сервер проверяет те же числа (константы `pkg/business`, тест держит их равными этому файлу).

| Ключ | Значение | Читают | Почему |
|---|---|---|---|
| `quick_replies_limit` | `100` | A D | Сколько ярлыков быстрых ответов, вместе с автоответами `hello` и `away`. Умолчание tdesktop (`settings_recipients_helper.cpp:397`); у Android 10 (`MessagesController.java:1719`). |
| `quick_reply_messages_limit` | `20` | A D | Сколько сообщений в одном ярлыке. Умолчание A (`AppGlobalConfig.java:105`) и D (`settings_recipients_helper.cpp:409`). |
| `business_chat_links_limit` | `100` | A D W | Сколько ссылок на чат у аккаунта. Умолчание A (`MessagesController.java:1775`). |
| `intro_title_length_limit` | `32` | A D W | Длина заголовка вступления в UTF-16, как считают клиенты. Умолчание A и D (`settings_chat_intro.cpp:569`). Сервер отвечает `TITLE_INVALID`. |
| `intro_description_length_limit` | `70` | A D W | Длина описания вступления. Меньшее из умолчаний D (70, `settings_chat_intro.cpp:574`) и A (72, `MessagesController.java:1774`). Сервер отвечает `DESCRIPTION_INVALID`. |

## Истории

Истории работают (задача 084, ADR 0054). Лимиты — премиальные значения по умолчанию из клиентов (Android `MessagesController.java:1662-1709, 1781`), у всех одинаковые (ADR 0041); сервер проверяет их сам (`pkg/stories`), тест `pkg/stories` держит файл равным константам. Какие значения отдаёт сам Telegram, не сверено.

| Ключ | Значение | Читают | Почему |
|---|---|---|---|
| `stories_posting` | `"enabled"` | A I | Публикация историй открыта всем. Другие значения: `"premium"`, `"disabled"` (Android `MessagesController.java:23804-23814`). |
| `stories_entities` | `"enabled"` | A I | Ссылки и форматирование в подписи истории — всем (у Android по умолчанию `"premium"`). |
| `story_expiring_limit_default` | `100` | A I | Историй в ленте одновременно; сервер отвечает `STORIES_TOO_MUCH`. |
| `story_expiring_limit_premium` | `100` | A I | То же значение. |
| `stories_sent_weekly_limit_default` | `70` | A I | Историй за 7 дней; сервер отвечает `STORY_SEND_FLOOD_WEEKLY_<до>`. |
| `stories_sent_weekly_limit_premium` | `70` | A I | То же значение. |
| `stories_sent_monthly_limit_default` | `300` | A I | Историй за 30 дней; сервер отвечает `STORY_SEND_FLOOD_MONTHLY_<до>`. |
| `stories_sent_monthly_limit_premium` | `300` | A I | То же значение. |
| `story_caption_length_limit_default` | `2048` | A I | Длина подписи истории; сервер отвечает `MEDIA_CAPTION_TOO_LONG`. |
| `story_caption_length_limit_premium` | `2048` | A I | То же значение. |
| `stories_suggested_reactions_limit_default` | `5` | A I | Областей-реакций на одной истории. |
| `stories_suggested_reactions_limit_premium` | `5` | A I | То же значение. |
| `stories_pinned_to_top_count_max` | `3` | A D W | Историй, закреплённых вверху профиля (`stories.togglePinnedToTop`). |
| `stories_stealth_past_period` | `300` | A I W | Режим скрытого просмотра: за сколько секунд назад стираются просмотры. |
| `stories_stealth_future_period` | `1500` | A I W | На сколько секунд вперёд просмотры скрыты. |
| `stories_stealth_cooldown_period` | `3600` | A I | Через сколько секунд режим можно включить снова. |
| `stories_albums_limit` | `100` | A I | Альбомов историй у пользователя или канала (задача 104, ADR 0069); сервер отвечает `ALBUMS_TOO_MANY`. Значение Telegram не прочитано. |
| `stories_album_stories_limit` | `1000` | A I | Историй в одном альбоме (у iOS по умолчанию 1000, у Android 100); сервер отвечает `ALBUM_STORIES_TOO_MANY`. |

## Перевод сообщений

Перевод делает своя модель (задача 101, ADR 0064, `docs/ops/translation.md`). В файле оба ключа — `"enabled"`; не `"system"` и не `"alternative"`: с ними клиенты отправляют текст с устройства в Google или Apple. **Без движка** (`TRANSLATE_URL` пуст) bff при старте отдаёт оба ключа `"disabled"`, что бы ни было в файле, и `hash` у такого конфига свой: клиенты забирают его при следующем запросе и прячут кнопки. После включения или выключения движка нужен перезапуск bff.

| Ключ | Значение | Читают | Почему |
|---|---|---|---|
| `translations_manual_enabled` | `"enabled"` | A I W | Кнопка «Перевести» у сообщения; на iOS — экран перевода (`messages.composeMessageWithAI`). Без ключа Android считает `"enabled"`, iOS — `"disabled"`. tdesktop ключи не читает: без движка он получает ошибку. |
| `translations_auto_enabled` | `"enabled"` | A I W | Панель перевода всего чата (Premium, у Pluma он у всех — ADR 0041). |

## Выключатели того, чего на сервере нет

| Ключ | Значение | Читают | Почему |
|---|---|---|---|
| `rich_message_posting` | `"disabled"` | A D | Расширенного форматирования нет. У клиентов по умолчанию `"premium"`. |
| `transcribe_audio_trial_weekly_number` | `0` | A D | Пробных расшифровок нет: расшифровка голосовых открыта всем без счётчика (задача 090, ADR 0056, `docs/ops/transcription.md`). Ключа `transcribe_audio_trial_cooldown_until` тоже нет: он блокирует кнопку на iOS. |
| `settings_display_passkeys` | `false` | A D W | Входа по passkey нет. Отладочные сборки Android по умолчанию его показывают. |
| `emojies_send_dice` | `[]` | A W | Кубики: наборов стикеров нет (`messages.getStickerSet`), анимации у клиента не будет, а ⚽ и 🎰 сервер разыгрывает неверно. Одиночный эмодзи уходит текстом. |

## Прочитанность

| Ключ | Значение | Читают | Почему |
|---|---|---|---|
| `pm_read_date_expire_period` | `604800` | A W | Время прочтения в личных чатах (`messages.getOutboxReadDate` есть). Web K без ключа его не показывает. |
| `chat_read_mark_expire_period` | `604800` | A W | Кто прочитал в группе (`messages.getMessageReadParticipants`). |
| `chat_read_mark_size_threshold` | `100` | A W | То же, для групп до 100 участников. |

## Новые входы

| Ключ | Значение | Читают | Почему |
|---|---|---|---|
| `authorization_autoconfirm_period` | `604800` | A D | Через сколько секунд после входа неподтверждённая сессия подтверждается сама (задача 019): клиенты снимают баннер «Это вы?», сервер перестаёт отдавать `unconfirmed` в `account.getAuthorizations`. Должно совпадать с `authsession.AuthorizationAutoconfirmPeriod` (это проверяет тест). Читает и iOS; у Telegram в примере и по умолчанию у клиентов то же значение. |

## Антиспам групп

| Ключ | Значение | Читают | Почему |
|---|---|---|---|
| `telegram_antispam_user_id` | `"1000001"` | A D | Служебный аккаунт антиспама (задача 082, ADR 0050, `z_pluma-antispam-user.sql`): по нему клиенты узнают в «Недавних действиях» сообщения, удалённые антиспамом, и добавляют его в фильтр админов. Читает и iOS. Строкой: iOS и tdesktop читают ключ только как строку. Должно совпадать с `antispam.UserId` (это проверяет тест). |
| `telegram_antispam_group_size_min` | `10` | A D W | С какого числа участников админ может включить антиспам; меньше — клиенты блокируют переключатель. У Telegram 100, но на сервере около 100 аккаунтов такой группы может не быть совсем; 10 — решение для подтверждения владельцем. Читает и iOS, причём конфиг антиспама — только при обоих ключах. Должно совпадать с `antispam.MembersMin` (это проверяет тест). |
| `gif_search_emojies` | `[]` | A I D | Эмодзи-категории вкладки GIF: каждая уходит запросом к `@gif` (Android `MessagesController.java:3090`, iOS `ChatEntityKeyboardInputNode.swift:233`, tdesktop `stickers_list_footer.cpp:137`). В файле пусто: без поиска по тексту категории показывали бы пустые списки (ADR 0062, п. 2). С `KLIPY_API_KEY` bff сам отдаёт вместо пустого списка список Android по умолчанию (`MessagesController.java:1948-1957`, `inlinebots.GifSearchEmojies`) со своим хэшем; файл править не нужно (`docs/ops/inline-bots.md`, «KLIPY»). |

## Фоновое соединение (Android)

| Ключ | Значение | Читают | Почему |
|---|---|---|---|
| `background_connection` | `true` | A | Значение по умолчанию для «Фонового соединения», пока пользователь его не менял. Пушей нет (задача 009), сообщения приходят только по открытому соединению. У Telegram `true`. |
| `keep_alive_service` | `true` | A | То же для «Keep-Alive Service». |

## Обновления приложения (Android)

| Ключ | Значение | Читают | Почему |
|---|---|---|---|
| `inapp_update_check_delay` | `3600` | A | Как часто (в секундах) Android спрашивает `help.getAppUpdate`: при каждом возврате в приложение, если с прошлой проверки прошло не меньше этого времени (`MessagesController.java:3216-3233`, `LaunchActivity.java:6134`, `7be672ea`). Без ключа — сутки (`MessagesController.java:1595`). Решение владельца 2026-11-13: новый выпуск доходит до приложений примерно за час (задача 095, `docs/ops/releases.md`). Другие клиенты ключа не читают: у iOS свой период, Desktop и Web проверяют обновления по HTTP. |

## Домены и сервисы Telegram

| Ключ | Значение | Читают | Почему |
|---|---|---|---|
| `url_auth_domains` | `[]` | A W | Вход на сайты по ссылке: у Telegram — его домены, у Pluma таких нет. |
| `autologin_domains` | `[]` | A W | Домены, куда клиент подставляет токен входа. |
| `whitelisted_domains` | `["pluma.chat"]` | D W | Домены Telegram; у Pluma — домен её ссылок (задача 026). Web K делает ссылки на них в «о себе» кликабельными, tdesktop ищет среди них Fragment. |
| `me_url_prefix` | `"https://pluma.chat/"` | M | Адрес ссылок на пользователей и чаты. Нативное приложение для macOS берёт его отсюда (`AccountContext.swift:455-457` telegram-macos `098396da`), без ключа — `https://t.me/` (задача 122). Android и Desktop берут его из `help.getConfig`, iOS и Web K не читают. |
| `fragment_prefixes` | `[]` | D W | Анонимные номера Fragment (+888). У tdesktop по умолчанию `["888"]`. |
| `ignore_restriction_reasons` | `[]` | A D W | Как у Telegram. |

## Выбор места на карте (bff из окружения)

Этих ключей в файле нет: bff дописывает их при старте, если задан `MAPS_PUBLIC_URL` (задача 112, ADR 0070, `docs/ops/maps.md`, «Публичная раздача»), и считает хэш уже с ними. Без `MAPS_PUBLIC_URL` их нет совсем, файл править не нужно.

| Ключ | Значение | Читают | Почему |
|---|---|---|---|
| `tdesktop_config_map` | `{"maps": "<MAPS_PUBLIC_URL>", "bmaps": "<MAPS_PUBLIC_URL>"}` | D | Токены пикера места tdesktop: `maps` — вложение, опрос, Instant View (`inline_bots/bot_attach_web_view.cpp:286-296`, `boxes/create_poll_box.cpp:2593-2601`, `iv/editor/iv_editor_session.cpp:234-244`), `bmaps` — адрес бизнеса (`settings/business/settings_location.cpp:71-81`, v7.4.1). Без непустого `maps` пункта «Геопозиция» нет (`ui/controls/location_picker.cpp:343-351`); патченый пикер берёт значение как базу тайлов. `geo`/`bgeo` (геокодер Mapbox) не передаются: Windows и Linux пишут координаты, macOS — адрес `CLGeocoder`. Все значения — строки: одно нестроковое, и tdesktop отбрасывает объект целиком (`main/main_app_config.cpp:471-493`). |
| `pluma_maps_url` | `"<MAPS_PUBLIC_URL>"` | A | Свой ключ Pluma: база тайлов, стилей, шрифтов и значков для карты MapLibre в патченом Android (стиль — `<база>/styles/<id>[-dark]/style.json`). Нет ключа — выбор места работает без карты. |
| `pluma_maps_styles` | `MAPS_STYLES`, например `["ru", "en"]` | A | Свой ключ Pluma: светлые стили по языкам подписей (у каждого есть тёмный `<id>-dark`); язык выбирается по правилу `docs/ops/maps.md`, «Языки подписей». |

## Упоминание всех (bff, всегда)

Ключа нет в файле: bff дописывает его при старте и считает хэш уже с ним (задача 119, ADR 0076, п. 4). Значение — константа `pkg/mentionall.MaxMembers`, по ней же msg отклоняет `@all` в большей супергруппе.

| Ключ | Значение | Читают | Почему |
|---|---|---|---|
| `pluma_mention_all_max_members` | `10000` | патченые A I D W | Свой ключ Pluma: в супергруппе, где участников больше, клиент не предлагает строку «@all» в подсказках; сервер такое `@all` отклоняет ошибкой `CHAT_SEND_MENTION_ALL_FORBIDDEN`. В обычной группе (до 200 участников) не нужен. |

## Чего конфигом не исправить

- **Premium-функции, которых на сервере нет.** Пользователь с Premium (теперь это все, ADR 0041) видит вход в них: клиент включает их по флагу `premium`, ключа для них нет. Что скрыто патчами клиентов и что осталось видно, — в брифе задачи 071.
- **`help.getPremiumPromo`** — заглушка апстрима, отвечает ошибкой. Экран Premium остаётся без видео и описаний с сервера.

## Слои 234–236 (задача 121)

| Ключ | Значение | Читают | Почему |
|---|---|---|---|
| `news_feed` | `"disabled"` | A I D | Переключатель вкладки «Новости»: `disabled` прячет её у всех, `premium` показывает тем, у кого есть Premium (в Pluma это все), `enabled` — всем. Без ключа Android и Desktop её показывают. Пока лента выключена, методы `feed.*` отвечают `ACCESS_DENIED` (`app/bff/feed`). |
| `speech_to_text` | `"enabled"` | A I D | Распознавание речи на устройстве. Модели — `docs/ops/client-models.md`. |
| `android_group_call_engine` | `"custom"` | A | Движок групповых звонков, на котором стоят наши правки шифрования. С 13.4 по умолчанию другой. |
| `ios_calls_group_custom_impl` | `true` | I | То же для iOS. |
| `tdesktop_voip_legacy_calls` | `true` | D | То же для Desktop. |
| `wallet_available` | `false` | D | Кошелька Gram нет. У Desktop по умолчанию `true`. |
| `onchain_stargift_offers_enabled` | `false` | D | Торговли подарками нет. У Desktop по умолчанию `true`. |
