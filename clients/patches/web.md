# Реестр правок веб-клиента (Web K)

Полный перечень того, чем сборка Pluma отличается от официального Telegram Web K: правки исходников апстрима, заменённые ресурсы, добавленные файлы и всё в репозитории клиента, что влияет на сборку. Назначение — при обновлении апстрима быстро найти, какие места сдвинулись и почему они правились.

Составлено 2026-11-03 по репозиторию `~/pluma-web`: прочитаны `ci/patch.py`, `ci/patch_test.py`, `ci/check_bundle.py`, все скрипты `ci/`, `brand/`, `e2e/`, workflow, README и вся история git (все ветки), а также брифы 012, 017, 020, 030 сервера.

## Общие сведения

- **Репозиторий:** `github.com/sckraaa/pluma-web` (локально `~/pluma-web`). Копии кода приложения в нём нет: CI скачивает апстрим и применяет патч.
- **Апстрим** (`upstream.env`): `UPSTREAM_REPO=https://github.com/morethanwords/tweb.git`, `UPSTREAM_REF=aa74832ed1976008d1ad1859d0b0cd671e75a7bd` (коммит «Build» 2026-11-08), `UPSTREAM_VERSION=2.3`, `UPSTREAM_BUILD=686` (`public/version` = `2.3 (686)`), `UPSTREAM_LAYER=233`, `NODE_VERSION=24.22.1`, `PNPM_VERSION=11.16.0`. Почему этот коммит: новейшая сборка на момент задачи 074; сервер обслуживает слои 228 и 233 одновременно (ADR 0045). До задачи 074 — `346844bf`, 2.2 (676), layer 228.
- **Как применяется патч:** `ci/fetch-upstream.sh` (чистый checkout закреплённого коммита в `./upstream`) → `ci/configure.sh` (выбирает цель `server`/`dev` и вызывает `python3 -I ci/patch.py --source upstream --upstream upstream.env --app config/app.env --server-url … --rsa-public-key … --target …`) → `ci/build.sh <target>` (typecheck, `vite build`, сборка сайта, `ci/check_bundle.py`, архив). Точка входа патча — `main()` → `patch(tree, c)` → `verify(tree, c)` → запись `.pluma-patch.json`.
- **Виды правок** (методы класса `Tree` в `ci/patch.py`). Любая правка, у которой не совпало число вхождений, роняет весь прогон с `PatchError`, где названы файл и ожидаемый текст:
  - `replace(rel, old, new, count=1)` — точная замена текста, `old` должен встретиться ровно `count` раз;
  - `sub(...)` — регулярное выражение с точным числом совпадений;
  - `replace_body(rel, head, tail, body, must_contain)` — замена тела между `head` и первым `tail` после него; `must_contain` — строки, которые обязаны быть в заменяемом блоке;
  - `replace_block(...)` — то же, но вместе с `head` и `tail`;
  - `replace_within(rel, head, tail, edits)` — точные замены только внутри блока;
  - `expect(rel, text, count)` — правки нет, только проверка, что текст, на который опирается патч, на месте;
  - `replace_file(rel, sha256, data)` — замена бинарного файла, только если у апстримного файла ожидаемый SHA-256; `data=None` удаляет файл;
  - `tree.write` — новый файл.
- **Тесты:**
  - `ci/fetch-upstream.sh && python3 -I ci/patch_test.py -v`. Без checkout закреплённого коммита в `./upstream` класс `UpstreamTest` пропускается, кроме CI (`CI=1`): там он не пропускается никогда.
  - `UpstreamTest.test_patch` применяет патч к закреплённому коммиту и проверяет результат.
  - `UpstreamTest.test_damage` портит по одному месту из списка `DAMAGE` и ждёт `PatchError` с именем файла: 84 случая на `main`, 118 на `task/020-parity-fixes`.
  - Остальное: `test_icon_changed`, `test_identity_colors`, `test_dev_server`, `test_env_file_of_upstream`, `KeyTest`, `ServerUrlTest`, `NodeEnginesTest`, `ConfigTest`, `TraceTest`, `TreeTest`, `BundleTest`.
  - На 2026-11-03 на `task/020-parity-fixes` проходят 32 теста за 48 с.
  - На 2026-11-04 на `task/053-saved-tags` (W-065) проходят 33 теста, в `DAMAGE` 134 случая.
  - На 2026-11-09 на `task/074-upstream` (2.3 (686), layer 233) проходят 38 тестов.
- **Проверки результата** — в двух местах, независимо от того, как делались правки:
  - `verify()` в `ci/patch.py` — по исходникам (W-057);
  - `ci/check_bundle.py` — по собранному сайту (W-056).

### Ветки: что где лежит (важно)

| Ветка | Голова | Что содержит |
|---|---|---|
| `main` (с неё собирается образ для прода) | `fe68fd5` 2026-11-02 | всё до `d6475fe` + W-048 (стикеры). **Нет** W-039…W-046 (цвета-идентичности, баннер дня рождения, строка профиля); синий аватар — в варианте W-034. |
| `task/020-parity-fixes` | `e9a6865` 2026-10-31 | всё до `d6475fe` + `cb01766` (W-043…W-046) + `e9a6865` (W-039…W-042, заменяет W-034). **Нет** W-048. |
| `fix/sticker-set-link-add` | `fe68fd5` | то же, что `main`. |

Ветки разошлись от `d6475fe`. По STATUS сервера ветка 020 ждёт слияния. При слиянии будут пересекаться конец `patch()` (вызовы `birthday_banner`/`birthday_row` и `sticker_set_toggle`) и начало `DAMAGE` в `ci/patch_test.py`: это вывод по диффам, слияние не пробовалось. Образ `ghcr.io/sckraaa/pluma-web:fe68fd56…` стоит на проде с 2026-11-02 22:59 UTC (бриф 030), значит, на web.pluma.chat правок 020 сейчас нет.

**2026-11-03: ветки сведены.** `task/020-parity-fixes` слита в `main` коммитом `ffda01d` без конфликтов, 32 теста патча проходят. Теперь в `main` есть и W-039…W-046, и W-048. Образ `ffda01d` на прод выкатывается вместе с ближайшей выкаткой сервера.

### Что проверять при обновлении апстрима

1. Новый коммит обязан иметь layer, который понимает сервер: `"layer":N` в `src/lib/mtproto/schema.ts` = `UPSTREAM_LAYER`. Иначе меняется сервер, а не только патч (ADR 0045).
2. Обновить вместе все поля `upstream.env`: `UPSTREAM_REF`, `UPSTREAM_VERSION`, `UPSTREAM_BUILD` (как в `public/version`), `PNPM_VERSION` (= `packageManager` в `package.json`), `NODE_VERSION` (должен проходить `engines.node`). Патч сверяет всё это сам (W-008).
3. `ci/fetch-upstream.sh && python3 -I ci/patch_test.py -v`. Каждое упавшее место искать в этом реестре по имени файла.
4. Флаги `import.meta.env.VITE_MTPROTO_*`: новый флаг или исчезнувший роняет патч (W-008). Решить, каким он должен быть при транспорте «только WebSocket».
5. Не появился ли у апстрима свой `.env.production.local` (W-002).
6. Новые следы Telegram — адреса DC, `*.web.telegram.org`, ключи, учётные данные (W-057, W-056), новые `telegram.org` (`SITE_KEEP`, W-070). Отдельно смотреть новые места, куда клиент сам ходит к Telegram, вроде `telegramMeWebManager` (W-007); `verify` их ловит только по списку известных следов.
7. Строки. Счётчики «Telegram» в `src/lang.ts` (272 заменяемых / 45 оставляемых) и `src/langSign.ts` (7 / 0) сломаются на любой новой строке. Каждую новую строку прочитать и решить вручную (W-020).
8. Иконки: если апстрим заменил любой файл из `ICONS` (SHA-256), проверить, что `brand/render.sh` рендерит файл того же назначения и размера, и обновить хэш (W-015).
9. Новые ссылки `tg:` в коде (`verify` падает на любой `'tg:`, `"tg:`, `` `tg: ``, `^tg:` вне комментариев) — сделать их `plm:` (W-025, W-026).
10. Цвета:
    - новые места с `color: #fff` на `var(--primary-color)` — добавить в `ON_PRIMARY` (W-036), иначе в тёмной теме белое окажется на светлом шалфее;
    - новые цвета тем в `themeController.ts`;
    - синий или бирюзовый Telegram в новых местах (на ветке 020 `verify` их ловит).
11. Баннер дня рождения и строка профиля: поменялась ли логика гейта Premium и подарков (W-043…W-046).
12. Настройки: не появились ли у апстрима новые строки, ведущие к сервисам Telegram (W-070).
13. После сборки: `ci/check_bundle.py` (CI делает сам) и `PLUMA_SERVER_DIR=~/teamgram-server e2e/run.sh` на стенде (W-062). Затем глазами в браузере: вход, QR (`plm://login`), светлая и тёмная темы.

---

## Сервер и ключ

### W-001. Один URL WebSocket для всех DC
- **Что и зачем:** каждый DC, тип соединения (client, download, upload) и режим (test, premium) идут на один сервер Pluma по `wss://<host>/apiws` (dev: `ws://localhost:11443/apiws`). URL проверяется в `parse_server_url`: `ws://` допускается только для `localhost`, `127.0.0.1` и `[::1]`.
- **Где:** `src/lib/mtproto/dcConfigurator.ts`.
  - `replace_body`: тело функции от `export function constructTelegramWebSocketUrl(_dcId: DcId, connectionType: ConnectionType, premium?: boolean) {\n` до `\n}\n`, `must_contain` `.web.telegram.org/${path}`. Новое тело — проверка `VITE_MTPROTO_HAS_WS`, `assertValidDcId(_dcId)`, `return '<url>'`.
  - `replace` комментария над проверкой dcId: блок `// A dcId can arrive from the service worker's \`stream/\` route… interpolated unchecked…` заменён текстом без примера `wss://kws1.evil.com/…`. Иначе в исходнике остался бы след `.web.telegram.org`. Проверка dcId остаётся: от неё зависит ключ хранилища.
- **Проверка:** `verify` — в `dcConfigurator.ts` ровно один литерал `wss?://`, и это URL сервера. `check_bundle` — в JS бандла множество `wss?://…` равно `{server_url}`. Тесты: `test_patch`, `test_dev_server`, `ServerUrlTest`, `DAMAGE` (сигнатура с `dcId`, `${route}` вместо `${path}`, «interpolated as is», второй `wss://`). Если апстрим изменит сигнатуру или формат URL, патч упадёт на `replace_body`.
- **Апстрим до правки:** `wss://${s}ws${dcId}${suffix}.web.telegram.org/apiws…` — свой хост на DC и тип соединения (kws1, pluto и т. п.). Официальный web.telegram.org/k делает так же, то есть ходит к Telegram.
- **Коммиты:** `facdd16` (2026-10-24), задача 012.
- **Края сервера:** с непустым `PLUMA_EDGE_WS_URLS` тело дополняется выбором края по хосту страницы — W-086.

### W-002. HTTP-транспорт выключен
- **Что и зачем:** шлюз Pluma принимает MTProto только по WebSocket. По README и брифу 012, сборка апстрима по умолчанию стартует на HTTP.
- **Где:**
  - **Добавленный файл** `.env.production.local` (Vite читает его после `.env`): `VITE_MTPROTO_HAS_WS=1`, а `VITE_MTPROTO_HAS_HTTP`, `VITE_MTPROTO_HTTP`, `VITE_MTPROTO_HTTP_UPLOAD`, `VITE_MTPROTO_AUTO` пустые (`TRANSPORT_FLAGS`). `VITE_MTPROTO_WORKER` и `VITE_MTPROTO_SW` остаются как у апстрима (`UPSTREAM_FLAGS`). Если апстрим сам поставляет `.env.production.local`, патч падает.
  - `dcConfigurator.ts`, `replace_body` от `export class DcConfigurator {\n` до `  public chosenServers: Servers`, `must_contain` `sslSubdomains`, `private dcOptions`, `149.154.175.50`: удаляются списки адресов DC Telegram для HTTP.
  - `dcConfigurator.ts`, `replace_block` от `  private transportHTTP = (` до `\n  };\n`, `must_contain` `this.sslSubdomains`, `this.dcOptions`, `.web.telegram.org/`, `new HTTP(`: функция возвращает `undefined`.
  - `ci/build.sh` снимает все `VITE_*` из окружения, иначе Vite предпочтёт их файлам `.env`.
- **Проверка:** `verify` — `.env.production.local` равен `TRANSPORT_FLAGS`. `check_bundle` — в коде нет переключателей `noMultipleTransports=1` и `http=1` (`HTTP_TRANSPORT_SWITCHES`). Тесты: `test_env_file_of_upstream`, `DAMAGE` (адрес `149.154.175.51`, `transportHttp`, `new Http(`, `VITE_MTPROTO_HTTP_UPLOADS` в `apiManager.ts`).
- **Апстрим до правки:** HTTP по `https://<sub>.web.telegram.org/apiw1` или `http://149.154.x.x/apiw1` как основной или запасной транспорт. Значения флагов в `.env` апстрима здесь не приводятся: файлы `.env` не читались.
- **Коммиты:** `facdd16`, задача 012.

### W-003. Ключ сервера вместо ключей Telegram
- **Что и зачем:** клиент знает только RSA-ключ сервера Pluma. Режим `?test=1` ходит на тот же сервер с тем же ключом.
- **Где:** `src/lib/mtproto/rsaKeysManager.ts`.
  - `replace_body` от `export class RSAKeysManager {\n` до `  private publicKeysParsed: {`, `must_contain` `e8bb3305c0b52c6cf2afdf7637313489`, `private testPublicKeysHex`, `private publisKeysHex` (опечатка `publis` — апстримная). Новое тело: `publisKeysHex` с одним `{modulus, exponent}` и комментарием с отпечатком.
  - `replace`: удалён конструктор `if(Modes.test) { this.publisKeysHex = this.testPublicKeysHex; }`.
  - `replace`: удалён `import Modes from '@config/modes';`.
  - PEM (PKCS#1) переводится в hex в `parse_pkcs1_public_key`. Требуется 2048 бит. Отпечаток считается в `key_fingerprint` так же, как у tweb.
- **Проверка:** `verify` — ровно один `modulus: '` и это ключ сервера. `check_bundle` — modulus есть в коде. Тесты: `KeyTest` (отпечатки Telegram `0xD09D1D85DE64FD85`/`0xB25898DF208D2603`, hex совпадает с тем, что несёт tweb, dev-ключ `14037083214707814241`), `DAMAGE` (имя класса, модуль, `testKeysHex`, импорт `@/config/modes`).
- **Апстрим до правки:** прод- и тест-ключи Telegram, в тест-режиме тестовые. Официальный клиент — так же.
- **Коммиты:** `facdd16`, задача 012.

### W-004. Идентичность приложения и отказ от режима web.telegram.org
- **Что и зачем:** свои `api_id`/`api_hash` (из `config/app.env`, W-052). Ни один хост не считается доменом Telegram, поэтому не включаются учётные данные Webogram, push-ключ Telegram и переход на Web A.
- **Где:** `src/config/app.ts`.
  - `replace` `export const MAIN_DOMAINS = ['web.telegram.org', 'webk.telegram.org'];` → `export const MAIN_DOMAINS: string[] = [];`;
  - `replace` `  id: +import.meta.env.VITE_API_ID,` → `  id: 10004,`;
  - `replace` `  hash: import.meta.env.VITE_API_HASH,` → строковый литерал;
  - `sub` (регэксп) `if\(App\.isMainDomain\) \{ // use Webogram credentials then\n(?:  App\.\w+ = '?[\w-]+'?;\n){3}\}\n\n` → пусто: блок с `App.id = 2496` и т. д.
- **Проверка:** `verify` — в `app.ts` есть `id`, `hash`, `baseDcId: 1`. Во всех исходниках нет `import.meta.env.VITE_API_ID|VITE_API_HASH|VITE_PUSH_SERVER_KEY`. `check_bundle` — `api_hash` есть в коде. Тесты: `ConfigTest`, `DAMAGE` (добавленный `webz.telegram.org`, `Number(...)`, `String(...)`, `App.suffix = 'W'` в блоке).
- **Апстрим до правки:** `api_id`/`api_hash` из переменных сборки. На `web.telegram.org`/`webk.telegram.org` — учётные данные Webogram (2496), а посетителей из поисковиков он случайно отправляет на Web A (README).
- **Коммиты:** `facdd16`, задача 012.

### W-005. Базовый DC — 1
- **Где:** `src/lib/accounts/authKeyFingerprint.ts` (`BASE_DC`), `replace` `export const BASE_DC_ID = 2;` → `export const BASE_DC_ID = 1;`; `src/config/app.ts`, `expect` `  baseDcId: BASE_DC_ID as TrueDcId,`.
- **Зачем:** сервер Pluma — DC 1.
- **Проверка:** `verify` (`BASE_DC_ID = 1`), `DAMAGE` (`baseDcId: 4`, `BASE_DC_ID = 4`).
- **Апстрим до правки:** DC 2.
- **Коммиты:** `facdd16`, задача 012.

### W-006. Без «прогрева» DC 2–5 на экране входа
- **Где:** `src/pages/cards/SignInCard.tsx`, `replace` `      const dcs = new Set([1, 2, 3, 4, 5]);` → `      const dcs = new Set<number>();`.
- **Зачем:** у Pluma один DC. Апстрим заранее делает рукопожатия с DC 1–5.
- **Проверка:** `DAMAGE` (`new Set([1, 2, 3, 4, 5, 6])`).
- **Коммиты:** `facdd16`, задача 012.

### W-007. Без синхронизации сессии с t.me и telegram.me
- **Где:** `src/lib/telegramMeWebManager.ts`, `replace_body` от `  public setAuthorized(canRedirect: boolean) {\n` до `\n  }\n}\n`, `must_contain` `_websync_`, `'//t.me/' + path`, `loadScript(url)`. Тело заменено на `return;`.
- **Зачем:** после входа апстрим грузит скрипты `//t.me/_websync_…` и `//telegram.me/_websync_…` с сайтов Telegram.
- **Проверка:** `verify` — нет следа `_websync_`. `test_patch` — нет `loadScript(`. `DAMAGE` (сигнатура с `force?`, `_sync_`).
- **Коммиты:** `facdd16`, задача 012.

### W-008. Сверка апстрима с `upstream.env` и флагов транспорта (правки нет, только проверки)
- **Где:** начало `patch()`.
  - `"layer":(\d+)` в `src/lib/mtproto/schema.ts` = `UPSTREAM_LAYER`;
  - `public/version` = `"2.2 (676)"`;
  - `package.json`: `packageManager` = `pnpm@11.16.0`, `engines.node` принимает `NODE_VERSION` (`node_satisfies`);
  - множество `import.meta.env.VITE_MTPROTO_*` во всех исходниках (`Tree.sources()`) равно `TRANSPORT_FLAGS ∪ UPSTREAM_FLAGS`: новый флаг или исчезнувший — ошибка.
- **Проверка:** `NodeEnginesTest`, `DAMAGE` (layer 229, версия 2.3 (700), pnpm 11.17.0, engines `>=26.0.0`, `VITE_MTPROTO_HTTP_UPLOADS`).
- **Коммиты:** `facdd16`.

## Уведомления и пуши

### W-009. Web push без ключа Telegram
- **Что и зачем:** апстрим подписывается на web push с VAPID-ключом своей сборки или с GCM sender id манифеста. У сервера Pluma своего ключа web push пока нет. Уведомления при открытой странице работают.
- **Где:**
  - `src/config/app.ts`, `replace` `  pushServerKey: import.meta.env.VITE_PUSH_SERVER_KEY,` → `  pushServerKey: '',`;
  - `src/lib/webPushApiManager.ts`, `replace` в `public subscribe = (): Promise<PushSubscriptionNotify | void> => {\n    if(!this.isAvailable) {` → `if(!this.isAvailable || !App.pushServerKey) {`;
  - GCM sender id удаляется из манифестов (W-010).
- **Проверка:** `verify` (нет `VITE_PUSH_SERVER_KEY`, нет ключа и sender id Telegram из `TELEGRAM_TRACES["credential"]`), `DAMAGE` (`VITE_PUSH_KEY`, `async()`).
- **Открыто:** когда сервер начнёт слать web push (бриф 009: «Web push … не отправляются»), ключ придётся передавать в сборку. Сейчас пустой ключ зашит.
- **Коммиты:** `facdd16`, задача 012.

### W-010. Тексты push в service worker
- **Где:** `src/lib/serviceWorker/push.ts`, четыре `replace`:
  - `    push_message_error: 'Telegram is syncing in the background...',` → `Pluma is syncing…`;
  - `ctx.registration.showNotification('Telegram Web', {` → `'Pluma'`;
  - `  let title = obj.title || 'Telegram';` → `'Pluma'`;
  - `    title = 'Telegram';\n    body = lang.push_message_nopreview;` → `'Pluma'`.
- **Зачем:** имя приложения в уведомлениях.
- **Проверка:** `DAMAGE` есть для `showNotification('Telegram Web K'` и `title = 'Telegram Web'`. Для двух других замен отдельного случая нет, но точная замена с `count=1` всё равно упадёт при сдвиге. Пока web push выключен (W-009), эти тексты почти не видны.
- **Коммиты:** `bb3c634` (2026-10-29), задача 017.

## Брендинг и тексты

### W-011. Манифесты PWA
- **Где:** `public/site.webmanifest`, `public/site_apple.webmanifest`, функция `patch_manifest`. Файл разбирается как JSON и записывается заново с отступом 4.
  - Ожидается: `name` и `short_name` = `"Telegram Web"`, есть `description`; `scope_extensions` = `https://t.me`, `https://telegram.me`; есть `gcm_sender_id`; `screenshots` = `[assets/img/screenshot.jpg]`.
  - Результат: `name`, `short_name`, `description` = `Pluma`; `scope_extensions`, `gcm_sender_id`, `screenshots` удалены.
- **Зачем:** имя установленного приложения. Не перехватывать ссылки t.me. Без sender id push Telegram. Без скриншота интерфейса Telegram.
- **Проверка:** `verify` (имя, нет `t.me`), `check_bundle` (`name`/`short_name`), `DAMAGE` (`"name": "Telegram"`, `telegram.dog`, `gcm_sender`, `screenshot2.jpg`).
- **Коммиты:** `facdd16` (имя, scope, gcm), `8cd3f81` (2026-10-29, screenshots), задачи 012, 017.

### W-012. Заголовок страницы и описание (vite)
- **Где:** `vite.config.ts`, `replace_body` от `const handlebarsPlugin = handlebars({\n  context: {\n` до `\n  }\n});\n`, `must_contain` `title: 'Telegram Web'`, `url: 'https://web.telegram.org/k/'`, `origin: 'https://web.telegram.org/'`. Контекст стал `title: 'Pluma', description: 'Pluma'`: `url` и `origin` удалены.
- **Проверка:** `check_bundle` — `<title>Pluma</title>` в `index.html`. `DAMAGE` (`'Telegram Web K'`).
- **Коммиты:** `facdd16`, задача 012.

### W-013. Без канонического адреса в `index.html`
- **Где:** `index.html`, три `replace` на пустую строку: `    <meta property="og:url" content="{{url}}">`, `    <meta property="twitter:url" content="{{url}}">`, `    <link rel="canonical" href="{{origin}}">`.
- **Зачем:** адрес, с которого сервер раздаёт сайт, на этапе сборки неизвестен. У апстрима здесь адрес web.telegram.org.
- **Проверка:** `verify` — нет `{{url}}`/`{{origin}}`. `DAMAGE` (canonical с `{{url}}`).
- **Коммиты:** `facdd16`.

### W-014. Иконки и логотипы (ресурсы)
- **Что и зачем:** все иконки Web K заменены на иконки Pluma, имена файлов сохранены.
- **Где:** `ICONS` в `ci/patch.py` — 33 файла в `public/assets/img/`, `replace_file` по SHA-256 апстримного файла. Источник — `brand/web/assets/img/…` (W-061).
  - `android-chrome-{36,48,72,96,144,192,256,384,512}`, `apple-touch-icon(-precomposed).png`;
  - `favicon-16x16`, `favicon-32x32`, `favicon-194x194`, `favicon.ico`, `favicon_unread.ico`;
  - `icon_square_{192,384,512}.png`;
  - `logo.svg`, `logo_512.png`, `logo_filled.svg`, `logo_filled_rounded.png`, `logo_padded.svg`, `logo_plain.svg`;
  - `masked.svg`, `masked copy.svg`, `safari-pinned-tab.svg`;
  - `mstile-{70x70,144x144,150x150,310x150,310x310}.png`.
  - Хэши — в коде. У `masked.svg` и `safari-pinned-tab.svg` апстримный хэш одинаковый.
  - `SCREENSHOT`: `public/assets/img/screenshot.jpg` (SHA-256 `af2c7c54…`) удаляется.
- **Проверка:** `verify` — каждый файл побайтно равен `brand/web`, скриншота нет. `check_bundle` — то же в сайте. Тесты: `test_icon_changed` (изменённый `favicon.ico` роняет патч), `BundleTest`.
- **Если апстрим поменяет иконку:** SHA-256 не совпадёт, и патч упадёт. Нужно убедиться, что рендер Pluma подходит по назначению и размеру, и обновить хэш.
- **Коммиты:** `19c2741` (рендер), `8cd3f81` (замена), 2026-10-29, задача 017.

### W-015. Логотип на экране входа
- **Где:**
  - `index.html`, `replace_block` от `        <path id="logo" fill-rule="evenodd" d="M80,0 ` до `"/>\n`, `must_contain` `M114.262551,46.4516129`. Путь Telegram заменён на `<g id="logo" … style="stroke: var(--primary-text-color)" transform="translate(80 80) scale(.3878) translate(-260 -248)">` с кольцом и тремя перьями.
  - Знак строит `mark_logo()` из `brand/src/pluma-mark.svg`: требуется `viewBox="64 80 392 336"` и штрихи `#111111`, `#4A4A4A`, `#8A8A8A`, `#BDBDBD`. Серые переведены в `stroke-opacity`, чтобы знак читался и в тёмной теме.
  - `expect` в `src/pages/cards/SignInCard.tsx`: `<svg class={styles.logo} … viewBox="0 0 160 160">` и `<use href="#logo"/>`.
- **Проверка:** `verify` — `<g id="logo"` есть. `test_patch` — конкретный путь с `stroke-opacity="0.76"`. `DAMAGE` (без `fill-rule`, координаты, `#logo-round`).
- **Апстрим до правки:** самолётик Telegram, залитый одним цветом.
- **Коммиты:** `8cd3f81`, задача 017.

### W-016. Логотип в центре QR-кода (правки нет, только проверка)
- **Где:** `expect` в `src/helpers/qrCode/paintQrCode.ts`: ``text.replace(/(fill:).+?(;)/, `$1${logoColor}$2`)``.
- **Зачем:** код красит первый CSS `fill:` в `logo_padded.svg`. У файла Pluma (`brand/src/pluma-qr-logo.svg`, белый диск со знаком) CSS-заливки нет, поэтому он остаётся в своих цветах.
- **Проверка:** `DAMAGE` (флаг `/g`).
- **Связано:** нечитаемость QR из-за короткого токена исправлена на сервере, а не в клиенте (бриф 017, токен 34 байта).
- **Коммиты:** `8cd3f81`.

### W-017. Цвет плитки Windows
- **Где:**
  - `index.html`, `replace` `    <meta name="msapplication-TileColor" content="#2d89ef">` → `#5b7a5e`;
  - `public/browserconfig.xml`, `replace` `<TileColor>#2d89ef</TileColor>` → `#5b7a5e`.
- **Проверка:** `test_patch`, `DAMAGE` (`#2b5797` в обоих).
- **Коммиты:** `8cd3f81`.

### W-018. Счётчик непрочитанных на favicon
- **Где:** `src/lib/uiNotificationsManager.ts`, `replace` `    ctx.fillStyle = '#3390ec';` → `'#5b7a5e'` (акцент).
- **Проверка:** `DAMAGE` (`#3390EC`).
- **Коммиты:** `8cd3f81`.

### W-019. Имя «Pluma» во встроенных английских строках
- **Что и зачем:** каждое «Telegram» в **значениях** строк становится `PLUMA_APP_NAME` («Sign in to Pluma», «Pluma Premium», «Pluma Stars»). Ключи, комментарии и URL (`https://t.me/TelegramTips`) остаются.
- **Где:** `rename_strings()` для `STRINGS`. Строка вида `'key': value` (регэксп `_STRING_ENTRY`); слово — регэксп `_TELEGRAM_WORD`: не после `[\w./@-]`, но допускается после `\n`.
  - `src/lang.ts`: ожидается ровно 272 замены и 45 оставшихся «Telegram» (новые строки 2.3 прочитаны: кошелёк, бизнес, настройка Experimental, подсказки Premium);
  - `src/langSign.ts`: 7 замен, 0 оставшихся.
- **Проверка:** `verify` — ни одно значение не содержит слово. `check_bundle` — есть «Sign in to Pluma», нет «Sign in to Telegram» и «Scan with Telegram». `test_patch` проверяет `AppName`, `BoostingStars`, `Premium.Boarding.Peer.Title`. `DAMAGE` (новая строка `AppNameFull`, «Sign in» без Telegram, `t.me/Tips`).
- **При обновлении:** любая новая или удалённая строка с Telegram меняет счётчик, и патч падает, пока строку не прочтут.
- **Не здесь:** языковые пакеты с сервера (задача 021, ADR 0025) — замена в них делается на сервере.
- **Коммиты:** `bb3c634`, задача 017.

### W-020. Подвал меню: ссылка на исходники и версия
- **Где:** `src/components/sidebarLeft/index.ts`.
  - `replace` `  btnMenuFooter.href = 'https://github.com/morethanwords/tweb/blob/master/CHANGELOG.md';` → `'https://github.com/sckraaa/pluma-web'` (`SOURCE_URL`; исходники сборки по GPL);
  - `expect` `  t.textContent = getAppVersionText();`;
  - `src/config/app.ts`, `replace` ``  return `Telegram Web${App.suffix} ${App.version} (${App.build})`;`` → ``  return `Pluma Web ${App.version} (${App.build})`;`` (та же подпись и в «Настройках», и в `Experimental`).
- **Проверка:** `test_patch`, `DAMAGE` (`github.com/tweb`, пробел перед `${App.suffix}`).
- **Коммиты:** `bb3c634`.

### W-021. Уведомление об обновлении
- **Где:** `src/lib/appManagers/apiUpdatesManager.ts`, `replace` ``const pre = `**Telegram Web${App.suffix} ${langStr} ${newVersion}**\n\n`;`` → `**Pluma Web …**`.
- **Проверка:** `DAMAGE`.
- **Коммиты:** `bb3c634`.

### W-022. Служебный аккаунт 777000 до ответа сервера
- **Где:** `src/lib/appManagers/appMessagesManager.ts`, `replace` `        first_name: 'Telegram',\n        phone: '42777'` → `first_name: 'Pluma'`.
- **Зачем:** заглушка пользователя 777000, пока не пришёл настоящий от сервера. На сервере он тоже «Pluma» (бриф 017, `c5751d23`).
- **Проверка:** `DAMAGE` (`Telegram Notifications`).
- **Коммиты:** `bb3c634`.

### W-023. Пункты меню «Telegram Features» и «Report Bug» убраны
- **Где:** `src/components/sidebarLeft/index.ts`, одна точная замена всего фрагмента от `    }, {\n      icon: 'help',\n      text: 'TelegramFeatures',` до `a.href = 'https://bugs.telegram.org/?tag_ids=40&sort=time';` и конца второго пункта. Пункты заменены комментарием.
- **Зачем:** пункты ведут на сервисы Telegram (t.me/TelegramTips, bugs.telegram.org).
- **Проверка:** `test_patch` — нет `'ReportBug'`. `DAMAGE` (`bugs.telegram.org/`).
- **При обновлении:** фрагмент длинный (21 строка), поэтому любое изменение в соседних пунктах меню роняет замену.
- **Коммиты:** `bb3c634`.

### W-070. В «Настройках» нет раздела помощи; `telegram.org` под счётом (задача 074)
- **Что и зачем.** С 2.3 в конце настроек есть раздел: FAQ на telegram.org и «Ask a Question» с чатом волонтёров Telegram (`help.getSupport`). У остальных клиентов Pluma раздела нет (Android, iOS, Desktop D-030), поэтому и здесь.
- **Где** (`help_section()` в `ci/patch.py`): `src/components/sidebarLeft/tabs/settings.tsx` — импорт `askQuestion`, `openTelegramFaq` и блок от `{/* help, the way tdesktop ends its main settings */}` до `</Section>`; `src/lib/settingsSearch/generated.ts` — записи `AppSettingsTab:AskAQuestion` и `AppSettingsTab:TelegramFaq`. Строки в `lang.ts` и `askQuestion.ts` остаются недостижимыми.
- **Счёт `telegram.org`.** `SITE_KEEP` и проверка в `verify`: число хостов `telegram.org` по файлам в коде без комментариев; новый останавливает патч, пока кто-то не решит, ведёт ли он к сервисам Telegram. Что оставлено и почему — комментарии в `SITE_KEEP`.
- **Поиск по настройкам.** Записи `AppSettingsTab:Premium.Boarding.Title`, `TelegramBusiness` (снова показывается с задачи 105, W-084), `MenuTelegramStars`, `MenuTelegramStarsTon`, `Chat.Menu.SendGift` (`SETTINGS_SEARCH_SALE_ROWS`) не показываются: сами строки скрыты `premium_purchase_blocked`, у поиска такого условия нет. Правка в `src/lib/settingsSearch/openers.ts` (набор `SALE_ENTRIES`) и `registry.ts` (фильтр рядом с `WALLET_ENTRIES`), а не в `generated.ts`: индекс генерируется из вкладок при старте сборки (`scripts/settings-search-plugin.mjs`), и правка `generated.ts` стиралась бы. Записи FAQ и Ask a Question исчезают сами, вместе с разделом в `settings.tsx`.
- **Ссылки на экранах** (`TELEGRAM_SITE_EDITS`, применяются до `rebrand`):
  - `src/lang.ts`, `ChatList.Main.EmptyPlaceholder.SubtitleNoContacts`: у аккаунта без контактов на пустом списке чатов были ссылки на приложения Telegram; текст остался, ссылок нет;
  - `src/lang.ts`, `ChatAutomation.HeroDescription`, и `sidebarLeft/tabs/chatAutomation.tsx`: нет «Learn More» на telegram.org. Вкладку открывает поиск по настройкам (`settingsSearch/openers.ts`), даже когда сервер не отвечает на `account.getConnectedBots`.
- **Как проверяется.** `verify_help_section`, `test_patch`, `test_no_telegram_site_on_screens`, счёт `SITE_KEEP`, `DAMAGE` (импорт, заголовок блока, записи поиска; новый `telegram.org` в `helpers/copyContact.ts`; опоры ссылок на экранах).

### W-071. Нет сообщения о новой версии (задача 074)
- **Что и зачем.** В 2.3 есть `public/changelogs/{en,ru}_2.3.md`. `apiUpdatesManager.deliverChangelog` после обновления кладёт текст файла текущей версии в служебный чат каждого вошедшего аккаунта, а там написано Telegram и Telegram Premium и дана ссылка на t.me. Файла нет — сообщения нет (404 считается «у версии его нет»).
- **Где.** `CHANGELOGS` и `rebrand()` в `ci/patch.py`: оба файла удаляются по SHA-256 (`replace_file`); `tree.expect` на `` fetch(`changelogs/${lang}_… `` в `apiUpdatesManager.ts`.
- **Как проверяется.** `verify` и `check_bundle` падают на `changelogs/*_<текущая версия>.md`, `test_patch`, `DAMAGE` (оба файла и строка `fetch`), `BundleTest.test_rejects`.
- **При обновлении.** Новая версия со своим файлом роняет `verify`: добавить файл в `CHANGELOGS`. Файлы прежних версий не читаются и лежат как есть.

### W-024. Ссылки `plm://`, которые создаёт клиент
- **Что и зачем:** приложения Pluma работают с `plm://`, а `tg://` остаётся за Telegram, установленным рядом. QR входа Pluma не откроет Telegram, и наоборот (бриф 017). Веб-страница не может зарегистрировать `plm://` в системе (браузеры принимают только `web+`).
- **Где:** `PLM_LINKS`, точные замены `tg:` → `plm:`:
  - `src/pages/cards/SignQRCard.tsx` `'tg://login?token='` (1);
  - `src/components/instantView.tsx` `'tg://iv?url='` (2);
  - `src/lib/richTextProcessor/wrapTelegramRichText.ts` `'tg://iv?url='` (1);
  - `src/components/wrappers/joinVoiceChatAnchor.ts` `` `tg://voicechat? `` (1);
  - `src/lib/richTextProcessor/wrapRichText.ts` `'tg://bot_command?` (1);
  - `src/lib/richTextProcessor/index.ts` `'tg://search_hashtag?` (1);
  - `src/lib/settingsSearch/link.ts` `'tg://settings'` (1);
  - `src/lib/richTextProcessor/wrapRichText.ts` `'tg://sendgrams?to='` (1, адрес TON в сообщении, 2.3);
  - `src/components/chat/inputEditor/richMessage.ts` `url.startsWith('tg://user?')` (1, упоминание ссылкой в редакторе rich-сообщений, 2.3);
  - `src/helpers/string/normalizeLinkUrl.ts` `  'tg:',` и `url.protocol === 'tg:'` (допустимые схемы ссылки, 2.3);
  - `src/lib/appManagers/utils/richMessage/validateRichMessage.ts` список схем (2.3);
  - `src/lib/internalLinkProcessor.ts` `element.href.replace(/^tg:(?:` (путь неизвестной ссылки, 2.3);
  - `src/lib/richTextProcessor/inferRichMessageNoAutolink.ts` `|tg:\/\/|` (что композитор считает кандидатом на автоссылку, 2.3).
- **Проверка:** `verify` — нигде в коде (без комментариев) нет `'tg:`, `"tg:`, `` `tg: ``, `^tg:` и `tg://` (в том числе `tg:\/\/` в регулярном выражении); есть `'plm://login?token='`. `check_bundle` — есть `plm://login?token=`, нет `tg://login`. `DAMAGE` (`login/`, `iv/`, `settings/`, новая константа `'tg://resolve'`).
- **Коммиты:** `abb939c` (2026-10-29), задача 017.

### W-025. Клиент открывает `plm:`-ссылки вместо `tg:`
- **Где:** `src/lib/richTextProcessor/wrapUrl.ts`, `replace` `  } else if((tgMatch = url.match(/^tg:(?:\/\/)?(.+?)(?:\?|$)/))) {` → `/^plm:…/`. Дальше ссылки идут в те же обработчики `tg_*`.
- **Следствие:** ссылки `tg://` в сообщениях клиент больше не разбирает как внутренние.
- **Проверка:** `test_patch`, `DAMAGE` (регэксп без `?`).
- **Коммиты:** `abb939c`.

### W-066. Ссылки `pluma.chat` вместо `t.me`
- **Что и зачем:** задача 026. `pluma.chat` — хост ссылок Pluma, как `t.me` у Telegram: сервер отдаёт на нём приглашения, ссылки на бусты и `me_url_prefix`. Web K не читает `me_url_prefix` (он есть только в `layer.d.ts`) и собирает ссылки из литералов `https://t.me/`. Правка делает две вещи. Клиент открывает ссылку `pluma.chat` внутри приложения так же, как ссылку `t.me`. Ссылки, которые клиент сам делает для копирования, показа, отправки и QR, ведут на `https://pluma.chat/`.
- **Где:** функция `link_host()` в `ci/patch.py`, константы `LINK_HOST`, `LINK_BUILDERS`, `LINK_KEEP`. Номера строк — закреплённый апстрим `346844bf`.
  - **Распознавание.** `src/lib/richTextProcessor/matchTelegramUrlHost.ts` — единственное место, где решается, что хост ссылки «телеграмный». Через него идут `wrapUrl.ts:19` (ссылки в сообщениях, `appImManager.openUrl`, `#?tgaddr=`) и `helpers/addAnchorListener.ts:71`; патч сверяет оба вызова (`expect`).
    - После `export const TELESCOPE_LINK_HOST = 'telesco.pe';` добавляется `export const PLUMA_LINK_HOST = 'pluma.chat';`.
    - В начале `matchTelegramUrlHost` добавляется `if(matchUrlHost(url, [PLUMA_LINK_HOST])?.subdomain === '') return {prefix: undefined};`.
    - Это точное совпадение хоста, без поддоменов: `web.pluma.chat` — сайт, а не юзернейм, как `durov.t.me`. Поэтому `pluma.chat` не добавлен в `TELEGRAM_LINK_HOSTS`: тот пропускает любой поддомен, а `T_ME_PREFIXES` (`appManagers/constants.ts:28`) отбрасывает только `web`, `k`, `z`, `a`.
    - Страницы самого сайта `pluma.chat` не открываются как профили. Константа `LINK_SITE_PATHS` в `ci/patch.py` (тот же список, что у других клиентов): корень `/` и первые сегменты пути `iphone`, `ipad`, `android`, `mac`, `windows`, `linux`, `web`, `pero`, `app`, `en`, `dl`, `ios`, `collect`, `assets`, `_l`, `.well-known`, файлы `favicon.svg`, `og.png`, `apple-touch-icon.png`, `404.html`, `progress.json`. Из неё патч пишет `const PLUMA_SITE_PATHS = new Set([...])` после `PLUMA_LINK_HOST`, а в проверке точного хоста `pluma.chat` сначала берётся первый сегмент `url.pathname` в нижнем регистре: пустой или из набора — `matchTelegramUrlHost` отдаёт `undefined`. Тогда `wrapUrl` не даёт `onclick`, ссылка остаётся обычным `<a target="_blank">`, а `appImManager.openUrl` (`appImManager.ts:1873`) открывает её `safeWindowOpen`, как любую внешнюю. Только для `pluma.chat`: `t.me/iphone` по-прежнему юзернейм. Исправление по ревью задачи 026.
    - `TELEGRAM_LINK_HOSTS = ['t.me', 'telegram.me']` не меняется (`expect`). Ссылки `t.me` по-прежнему открываются внутри приложения и ищутся на сервере Pluma, как у апстрима. `telegram.dog` у Web K в списке нет и не было.
  - **Исходящие ссылки** (`LINK_BUILDERS`, в тексте якоря `t.me/` заменяется на `pluma.chat/`, число вхождений точное):
    - `helpers/copyContact.ts` (2.3, импортируется в `helpers/dom/anchorCopy.ts`): `export const T_ME = 'https://t.me/';`. Это юзернейм и ссылка профиля в информации о чате и в настройках.
    - Ссылки на сообщения из «Копировать ссылку»: `components/chat/contextMenu.ts:1916` и `components/popups/forward.tsx:174`, `    let url = 'https://t.me/';`.
    - Строка ссылки в информации группы или канала: `components/peerProfile.tsx:992` (тема) и `:1006` (юзернейм).
    - QR профиля:
      - `helpers/qrCode/paintQrCode.ts:110` `buildTelegramUserQrUrl`;
      - `components/popups/myQrCode/link.ts` (`+<телефон>`, 2.3) и `components/popups/myQrCode.tsx` (`c/<id>`).
      - `components/sidebarLeft/tabs/businessChatLinks.tsx` (ссылки бизнес-аккаунта: `copyLink('https://t.me/' + path)` и подпись, 2.3).
    - Истории, альбомы историй и коллекции подарков:
      - `lib/appManagers/utils/stories/storyLink.ts` (`/s/`, 2.3: один генератор для списка и просмотрщика) и `components/stories/profileList.tsx` (`/a/`);
      - `components/stargifts/profileList.tsx:341` (`/c/`).
    - Наборы стикеров и эмодзи: `components/popups/stickers.tsx:281`.
    - Публичная ссылка чата строкой приглашения: `components/sidebarRight/tabs/chatInviteLinkShared.ts:57`.
    - Префикс поля публичной ссылки: `components/sidebarRight/tabs/chatType.tsx:141` `const placeholder = 't.me/';`. `UsernameInputField` берёт длину префикса из `head`, поэтому длина не важна.
    - «Последние действия», смена публичной ссылки: `components/chat/bubbleParts/adminLogsResolver/index.tsx:304, 327, 341, 344` — якорь `t.me/${action.`, 4 вхождения.
    - Ссылка на трансляцию канала: `lib/rtmp/url.ts:18, 21`.
    - Пост розыгрыша в транзакции: `components/popups/starsPay.tsx:255` `https://t.me/c/…`. Это ссылка на пост канала Pluma, а не на функцию Telegram.
    - Подпись ссылки нового бота: `components/popups/createBot/CreateBotPopup.tsx:210` `t.me/{fullUsername()}`.
    - Встроенные английские строки `src/lang.ts`. Это не новые строки, ключи те же; правится только английский текст, как в W-019:
      - `:1350` `'PublicLinksLimitSubtitle'`: `'Reserve up to %d pluma.chat/username links'`;
      - `:1851` `'GroupDescription3'`: `'Public links such as pluma.chat/title'`.
  - **Исправление строки приглашения** `components/peerProfile.tsx:1014`.
    - Апстрим: `exportedInvite.link.slice(exportedInvite.link.indexOf('t.me/'))`. Для `https://pluma.chat/+hash` `indexOf` даёт `-1`, и строка показывает последний символ ссылки.
    - Патч: `exportedInvite.link.replace(/^https?:\/\//, '')`. Ссылка остаётся той, что дал сервер, без схемы; `onClick` (`:1019`) добавляет `https://`, как у апстрима.
  - **Оставлены `t.me`** (`LINK_KEEP`, число хостов `t.me`/`telegram.me`/`telegram.dog` в коде без комментариев, по файлам):
    - список хостов `matchTelegramUrlHost.ts` (2).
    - Внутренние ссылки. Их тут же разбирает `wrapUrl`, и они не показываются:
      - упоминание `wrapRichText.ts:676`;
      - якорь темы `wrapTopicThreadAnchor.ts:12`;
      - ссылка из мини-приложения `helpers/getWebViewTgLink.ts:5`.
    - Ссылки на функции самого Telegram:
      - `lang.ts`: BotFather, `TelegramFeaturesUrl` (2);
      - `giftLink.tsx` (2), `premium/promoSlide.tsx` — `giftcode`; `popups/premium.tsx` — счёт-фактура, сразу уходит во внутренний маршрут; `stories/viewer.tsx` — NFT-подарок, сразу уходит во внутренний маршрут; `validateRichMessage.ts` — основание для разбора относительной ссылки; `lib/wallet/tonConnectWire.ts`, `vendor/widget-sandbox/**` (API виджетов, кошелёк не выпущен; 2.3);
      - `starGiftInfo.tsx` (2), `stargiftsGrid.tsx` (2), `starsPay.tsx:491` — `nft`;
      - `aiEditorPopup/styleTab.tsx` — `addstyle`;
      - `editBot.tsx` — `botfather`;
      - `frozen.tsx` — `t.me/telegram`.
    - Данные песочницы окон `components/popupSandbox/…` — страница разработки.
- **Без правки (апстрим):** ссылки `https://pluma.chat/…` в сообщениях — внешние: у них нет внутреннего обработчика (`wrapUrl` отдаёт `onclick` undefined), их открывает браузер, а не приложение. Скопированные ссылки на профиль, сообщение, набор стикеров и QR ведут на `t.me`. Строка приглашения частной группы при ссылке сервера на `pluma.chat` показывает один символ.
- **Не делается:**
  - `scope_extensions` PWA для `pluma.chat` (решение 026: без него; W-012 убрал `t.me` из манифестов).
  - Ссылки, которые приходят с сервера: приглашения, бусты, `freeze_appeal_url`, `contacts.exportContactToken`, `chatlists`. Их хост задаёт сервер.
- **Проверка:**
  - `verify`. В `matchTelegramUrlHost.ts` есть `PLUMA_LINK_HOST = 'pluma.chat'` и проверка точного хоста, а в ней ровно один раз набор `PLUMA_SITE_PATHS` и проверка первого сегмента; `pluma` нет в `TELEGRAM_LINK_HOSTS`. В каждом файле исходников (без комментариев) число `t.me`/`telegram.me`/`telegram.dog` равно `LINK_KEEP`, в остальных файлах оно 0. Значит, новая ссылка `t.me` у апстрима роняет патч, пока её не отнесут к `LINK_BUILDERS` или `LINK_KEEP`. В `peerProfile.tsx` нет `exportedInvite.link.indexOf(`.
  - `test_patch`: проверка хоста, `anchorCopy`, `contextMenu`, QR, 4 места журнала действий, строка приглашения, строка `lang.ts`; оставленные упоминание, `giftcode` и BotFather.
  - `DAMAGE`: 8 случаев. Это сигнатура вызова `matchUrlHost`, список хостов, `addAnchorListener` без `matchTelegramUrlHost`, `anchorCopy`, одно из 4 мест журнала, `indexOf` строки приглашения, новая ссылка `t.me` в `forward.tsx`, лишний хост в `getWebViewTgLink.ts`.
  - 2026-11-05: `python3 -I ci/patch_test.py` — 33 теста, OK (UpstreamTest не пропущен, 142 случая `DAMAGE`). Без вызова `link_host()` `test_patch` падает на `verify`.
  - Патч на копии `reference-src/tweb` (`346844bf`, цель `dev`, одноразовый ключ) проходит с `verify`. После него `tsc --noEmit` проходит без ошибок.
  - vitest на той же копии: `src/tests/matchTelegramUrlHost.test.ts` и `src/tests/wrapUrl.test.ts` апстрима плюс разовый тест `pluma.chat`, 79 тестов, OK. Что проверено:
    - `pluma.chat`, `http://`, верхний регистр и порт — внутренняя ссылка без префикса;
    - `web.pluma.chat`, `durov.pluma.chat`, `pluma.chat.evil.com`, `pluma.chat@evil.com`, `user@pluma.chat`, `ftp://` — внешние;
    - `wrapUrl` отдаёт `im`, `joinchat`, `addstickers`, `addemoji`, `addlist`, `boost` для путей `pluma.chat`;
    - `addAnchorListener` передаёт путь.
    - С апстримным `matchTelegramUrlHost.ts` разовый тест падает.
  - Разовый тест в репозиторий клиента не входит: CI клиента тесты апстрима не запускает.
  - 2026-11-06, страницы сайта: `test_patch` сверяет набор `PLUMA_SITE_PATHS` строкой целиком и проверку пути; без `"pero"` в `LINK_SITE_PATHS` он падает. Патч на свежей копии `346844bf` проходит с `verify`, `tsc --noEmit` без ошибок. vitest: тесты апстрима `matchTelegramUrlHost`, `wrapUrl` и разовый тест — 90 тестов, OK. Разовый тест: все 21 путь сайта, корень с запросом и без, `IPhone`, `PLUMA.chat/Windows/`, вложенные (`en/iphone`, `dl/x.apk`, `.well-known/…`) — `undefined` и без `onclick`; `durov`, `durov/12`, `iphones`, `+abcdef`, `joinchat/…`, `addstickers/…`, `addemoji/…`, `addlist/…`, `boost/…`, `c/1/2` — внутри приложения с прежним `onclick`; `t.me/iphone`, `t.me/windows`, `t.me/web` — `im`. Без проверки пути 28 случаев сайта падают.
  - Сборка (`vite build`) и проверка в браузере не выполнялись.
- **При обновлении:** новая ссылка `t.me` или изменившееся их число роняет `verify` с именем файла. Нужно решить, делает ли эту ссылку клиент для пользователя (тогда `LINK_BUILDERS`) или она внутренняя либо Telegram (тогда `LINK_KEEP`). Если апстрим начнёт читать `me_url_prefix`, исходящие замены можно убрать.
- **Коммиты:** `fc49343`, влито в `main` (`4109bc2`, PR #2), выкачено на web.pluma.chat 2026-11-06, задача 026.

### Ссылки на конференции (задача 117): правок нет
- **Ссылка `https://pluma.chat/call/<slug>`** открывается внутри по W-066: точный хост `pluma.chat` даёт `{prefix: undefined}`, `call` нет в `PLUMA_SITE_PATHS`, а `wrapUrl` отдаёт `onclick = 'call'` для пути из двух сегментов (`src/lib/richTextProcessor/wrapUrl.ts:94`). Обработчик `call` (`src/lib/internalLinkProcessor.ts:334-348`) ведёт в `processConferenceCallLink` (`:1565-1577`): slug по `CONFERENCE_CALL_SLUG_REGEXP` `/^[A-Za-z0-9_-]{1,64}$/` (`src/lib/calls/constants.ts:54`) — 22 знака base64url сервера подходят, — затем `appImManager.joinConference` с `inputGroupCallSlug`. Slug ссылки из `exportGroupCallInvite` берётся по `/call/` независимо от хоста (`src/components/call/callLinkPopup.tsx:29-32`). Литералы `t.me/call/` в апстриме только в песочнице попапов (`LINK_KEEP`).
- **Зеркало `pluma.sckra.dev`** веб-клиент своим хостом не считает: страница службы `links` ведёт в веб-клиент сама (решение 2 брифа 117: сервер строит ссылки только на `pluma.chat`).
- **Конференции.** Путь конференции у апстрима целиком (`lib/calls/e2e`, `conferenceInvitesController`), включён (`src/environment/conferenceCallSupport.ts:18`) там, где есть `RTCRtpScriptTransform`. Правка задачи 094 делит `isConference` на `isE2e` и `isConference = isE2e && (!chatId || chatId === NULL_PEER_ID)`; конференция входит с `chatId: opts.chatId ?? NULL_PEER_ID` (`src/lib/calls/groupCallsController.ts:1036`), поэтому её интерфейс (приглашения, ссылка, «только создатель управляет») остаётся как у апстрима.
- **Сверено** по `ci/patch.py` `origin/main` `9899991` и апстриму `aa74832e`, 2026-11-21. Не проверено в браузере.

### Цвета: тема «графит и шалфей»

Палитра выбрана владельцем 2026-10-29 (бриф 017). Пресеты *Day*, *Dark Blue* и акценты, которые пользователь выбирает сам, остаются как у апстрима, кроме цветов-идентичностей (W-039). Исходящие пузыри сплошные: Web K не рисует градиентные пузыри, владелец согласился (бриф 017).

### W-026. Цвета светлой и тёмной тем по умолчанию
- **Где:** `src/helpers/themeController.ts`, `replace_within` в блоках `  day: {\n` … `\n  },\n` и `  night: {\n` … `\n  },\n`, по одной точной замене `'<ключ>': '<цвет>'` (`THEME_COLORS`).
  - day: `primary-color` `#3390ec`→`#5b7a5e`, `message-out-primary-color` `#5CA853`→`#5b7a5e`, `message-background-color` `#ffffff`→`#f1f2f0`, `primary-text-color` `#000000`→`#111111`, `secondary-text-color` `#707579`→`#6b6f6b`, `saved-color` `#359AD4`→`#5b7a5e`, `background-color` `#f4f4f5`→`#f4f5f4`, `border-color` `#dfe1e5`→`#dfe2df`, `secondary-color` `#c4c9cc`→`#c4c9c4`.
  - night: `primary-color` `#8774E1`→`#9dbb9f`, `message-out-primary-color` `#8774E1`→`#b2ceb4`, `message-background-color` `#212121`→`#232623`, `surface-color` `#212121`→`#131513`, `primary-text-color` `#ffffff`→`#e8ece8`, `secondary-text-color` `#aaaaaa`→`#9aa29a`, `saved-color` `#8774E1`→`#9dbb9f`, `background-color` и `body-background-color` `#181818`→`#0c0e0c`, `border-color` `#0f0f0f`→`#070807`, `secondary-color` `#707579`→`#6e756e`, `input-search-background-color` `#181818`→`#0c0e0c`.
  - `link-color` с версии 2.3 в таблице нет: апстрим красит ссылки акцентом (`applyAppColor({name: 'link-color', hex: newAccentHex})`), поэтому ссылки — шалфей акцента (`#5b7a5e`, `#9dbb9f`), а не прежние `#4f6e52`, `#b2ceb4`.
- **Проверка:** `test_patch`, `DAMAGE` (`#3390EC`).
- **Коммиты:** `3460637` (2026-10-29), задача 017.

### W-027. `--on-primary-color`: текст и значки на заливке акцентом
- **Что и зачем:** акцент тёмной темы — светлый шалфей, белое на нём не читается. Тема ставит `--on-primary-color`: тёмный `#131513`, если яркость акцента больше 0,65, иначе белый.
- **Где:**
  - `themeController.ts`, `replace` начала строки импорта из `@helpers/color` (до `getAccentColor`) — добавлен `computePerceivedBrightness`.
  - `themeController.ts`, `replace` после `applyAppColor({ name: 'primary-color', hex: newAccentHex, darkenAlpha: 0.04 });` добавлен `element.style.setProperty('--on-primary-color', …)`.
  - `src/scss/base.scss`: после `  --badge-text-color: #fff;\n  --original-ripple-color: …` добавлено `  --on-primary-color: #fff;`.
  - Потребители — W-035, W-036.
- **Проверка:** `test_patch`, `DAMAGE` (порядок импорта, `darkenAlpha: 0.05`, `--badge-text-color: white`).
- **Коммиты:** `3460637`.

### W-028. Исходящий пузырь светлой темы без пересыщения
- **Где:** `themeController.ts`, `replace` фрагмента `    let newMessageOutBackgroundColor = mixColors(myMessagesAccent, surfaceForMessage, messageLightenAlpha);\n\n    if(!isNight/*  || true */) {`.
  - Добавлен `isBubbleColor` (не ночь, L ≥ 85, S ≤ 30): такой цвет берётся как есть, без смешивания и насыщения.
  - Условие стало `if(!isNight && !isBubbleColor)`.
- **Зачем:** апстрим смешивает цвет сообщения с фоном и поднимает насыщенность на 63 пункта, и `#E3EAE2` становится ярко-зелёным.
- **Проверка:** `DAMAGE` (`if(!isNight) {`).
- **Коммиты:** `3460637`.

### W-029. Время и галочки исходящих в тёмной теме — цвет outbox accent
- **Где:** `themeController.ts`, `replace` `      hex: isNight ? '#ffffff' : outgoingGradient ? keepReadableOnOutgoingMessageGradient(outgoingAccent, outgoingGradient) : outgoingAccent,` → `hex: isNight && !accentColor2 ? '#ffffff' : outgoingGradient ? … : outgoingAccent` (`outgoingAccent` апстрима и есть outbox accent, если он задан).
- **Апстрим до правки:** ночью всегда белый.
- **Проверка:** `DAMAGE` (`'#fff'`).
- **Коммиты:** `3460637`.

### W-030. Настройки тем по умолчанию: акцент, пузырь, обои, highlightingColor
- **Где:** `src/config/state.ts`, точные замены `THEME_SETTINGS`.
  - day: `accent_color: 0x3390ec, message_colors: [0x5CA853]` → `0x5B7A5E`, `[0xE3EAE2]`, добавлено `outbox_accent_color: 0x5B7A5E`; обои `0xdbddbb/0x6ba587/0xd5d88d/0x88b884` → `0xd5ddd3/0x8fa992/0xc9d4c5/0xa3b8a4`.
  - night: `0x8774E1, [0x8774E1]` → `0x9DBB9F`, `[0x2C3A2D]`, `outbox_accent_color: 0xB2CEB4`; обои `0xfec496/0xdd6cb9/0x962fbf/0x4f5bd5` → `0x9dbb9f/0x4f6e52/0x7fa082/0x5b7a5e`.
  - `baseThemeClassic`/`baseThemeNight` (hsla для служебных сообщений и строки заголовка установленного приложения) → значения среднего по новым обоям.
- **Проверка:** `test_patch`, `DAMAGE` (`0x3390EC`, `0x4f5bd6`, `299.14`).
- **Коммиты:** `3460637`.

### W-031. Перевод тем, сохранённых ранней сборкой
- **Где:** `src/lib/appManagers/utils/state/loadState.ts`.
  - `replace` импорта из `@config/state` — добавлен `SETTINGS_INIT`;
  - `replace` после блока `theme.settings = [theme.settings as any]; migrated = true; } });` — цикл: если у сохранённой темы акцент, единственный цвет сообщения или обои равны умолчаниям Telegram, они меняются на умолчания Pluma, `migrated = true`.
- **Зачем:** тема в браузере, сохранённая до перекраски, сама не сбрасывается.
- **Проверка:** `DAMAGE` (`type AppTheme`, `theme.settings = [theme.settings];`).
- **Коммиты:** `3460637`.

### W-032. Синий значков строк настроек — акцент
- **Где:** `src/helpers/rowIconBackground.ts`, `replace` `  blue: '#2196F3',` → `'#5b7a5e'`.
- **Следствие:** значки сессий в «Устройствах» тоже получают акцент (README).
- **Проверка:** `DAMAGE`.
- **Коммиты:** `3460637`.

### W-033. Переменные `base.scss`: кольцо историй, галочка выбора, ссылки и время исходящих
- **Где:** `src/scss/base.scss`, точные замены.
  - `--avatar-color-story-unread-from: #34c76f; …-to: #3da1fd;` → `#9DBB9F`, `#5B7A5E`;
  - `--message-checkbox-color: #61c642;` → `var(--primary-color)`;
  - `--message-out-link-color: #fff; --message-out-status-color: #fff; --message-out-time-color: rgba(255, 255, 255, .6);` → `var(--message-out-primary-color)`, `var(--message-out-primary-color)`, `var(--message-out-status-color)`.
- **Проверка:** `DAMAGE` (`#3DA1FD`, `#61C642`, `.5`).
- **Коммиты:** `3460637`.

### W-034. Синий аватар — вариант ветки `main` (заменён W-039 на ветке 020)
- **Где:** `src/scss/base.scss`, `replace` `  @include avatar-color("blue", #5CAFFA, #408ACF);` → `#7FA082, #6F8F72` (`// pluma: sage, not blue`).
- **Статус:** есть на `main` (`3460637`). На `task/020-parity-fixes` правку удалил `e9a6865`, вместо неё W-039 (`#7FA082`→`#5B7A5E`).
- **Проверка:** `DAMAGE` (`#408ACE`).

### W-035. Значки-счётчики на акценте
- **Где:** точные замены с добавлением `color: …` (комментарий `// pluma`):
  - `src/scss/partials/_badge.scss`, в `&-primary { background-color: var(--primary-color); }` — `var(--on-primary-color)`;
  - `src/scss/partials/_slider.scss`, в `.badge { background-color: var(--primary-color); }` — `var(--on-primary-color)`;
  - `src/scss/partials/_chatlist.scss`, `.is-muted.backwards .dialog-subtitle-badge-pollvote` — `var(--on-primary-color)`;
  - `src/scss/partials/_chatlist.scss`, `.no-unmuted-topic .dialog-subtitle-badge-pollvote` — `var(--badge-text-color)`.
- **Проверка:** `DAMAGE` (`background:` вместо `background-color:`).
- **Коммиты:** `3460637`.

### W-036. Белый на акцентной заливке → `--on-primary-color` (24 правила)
- **Где:** `ON_PRIMARY` — пары (файл, точный многострочный фрагмент правила). Внутри фрагмента регэксп `_WHITE_ON_PRIMARY` должен найти ровно одно `color:`/`stroke:` со значением `#fff`, `white`, `var(--white)` или `var(--badge-text-color)`; оно меняется на `var(--on-primary-color)`. Затем точная замена фрагмента в файле.
  - `_button.scss` ×2, `_chat.scss` ×3 (`.btn-send`, команды, ещё одна кнопка; значки `&-badge` в `_button.scss` и `_row.scss` апстрим удалил в 2.3, клавиатура ботов в 2.3 без заливки акцентом);
  - `_chatInlineHelper.scss`, `_chatMarkupTooltip.scss`, `_chatPinned.scss`, `_checkbox.scss` (`stroke`), `_poll.scss`, `_searchSuper.scss`, `_topbarSearch.scss`, `_voiceRecordingPanel.scss`, `_leftSidebar.scss`;
  - `popups/_datePicker.scss` ×2, `popups/_giftPremium.scss`;
  - `components/call/callLogo.module.scss`, `featureDetailsIconSticker.module.scss`, `popups/sendGift.module.scss`, `popups/starGiftValue.module.scss` (заливка теперь `--primary-button-color`), `popups/webAppLocationAccess.module.scss`, `wallet/tonConnect/tonConnect.module.scss` (буква вместо значка, 2.3), `chat/inputEditor/style.scss` (ручка ячейки таблицы, 2.3).
  - Точные тексты — в `ci/patch.py`.
- **Проверка:** `test_patch` (`.btn-color-primary`), `DAMAGE` (порядок свойств в `_chat.scss`, `white` в `_button.scss`, `_checkbox.scss`, `#fff` в `webAppLocationAccess`).
- **При обновлении:** новые места «белое на `--primary-color`» патч сам не найдёт: их надо искать вручную (`grep -n "primary-color" -A3 | grep "#fff"`).
- **Коммиты:** `3460637`.

### W-037. Выбранный чат в списке
- **Где:** `src/scss/partials/_chatlist.scss`, `replace_within` от `      &.active {\n        --background: var(--primary-color) !important;\n` до `\n      }\n`:
  - `#fff` → `var(--on-primary-color)` (ровно 11; в 2.3 добавились `.folder-tag` и обводка `.dialog-subtitle-badge-bot-app`);
  - `color: white;` (1);
  - `rgba(255, 255, 255, .7)` и `.2` → `color-mix(in srgb, var(--on-primary-color) 70%|20%, transparent)`.
- **Проверка:** `test_patch` (в блоке не осталось `#fff`), `DAMAGE` (`.6`, `--color: white`).
- **Коммиты:** `3460637`.

### W-038. Пресеты тем и прочие цвета — без правки
Записано, чтобы не искать: кроме перечисленного, цвета апстрима не меняются. Пресеты тем (`src/config/themePresets.ts`) патч не трогает. На ветке 020 `verify` проверяет только, что там не осталось синего и бирюзового Telegram, заменённых в W-039.

### W-039. Цвета-идентичности: аватары синего и бирюзового (только ветка 020)
- **Что и зачем:** из семи цветов, которые Telegram даёт пользователю или чату по id (`getPeerColorIndexByPeer`: `peer.color`, иначе `id % 7`), синий становится шалфеем, а бирюзовый — teal без синевы, во всех темах. Остальные пять и id ≥ 7 остаются как есть. Решение владельца — выровнять с Android (бриф 020, «Равномерность платформ»).
- **Где:** `identity_colors()`.
  - `expect` в `src/lib/appManagers/utils/peers/dialogColors.ts` (2.3: вынесен из `getPeerColorById.ts`) списка `export const DialogColors = ['red', 'orange', 'violet', 'green', 'cyan', 'blue', 'pink'] as const;`;
  - `src/components/wallet/wallet.module.scss`, `replace` `background: linear-gradient(#70a7db, #408acf);` → градиент синей идентичности (`--peer-avatar-blue-top`, `-bottom`), синий Telegram в кошельке 2.3;
  - `src/scss/base.scss`, `replace`:
    - `  @include avatar-color("cyan", #53edd6, #28c9b7);` → `#5BCBC4, #2C9C98`;
    - `  @include avatar-color("blue", #5CAFFA, #408ACF);` → `#7FA082, #5B7A5E`.
  - Таблица `IDENTITY_COLORS`: одна строка на цвет, сверяется с апстримным значением.
- **Проверка:** `verify` — заменённые цвета Telegram (`53edd6`, `28c9b7`, `309EBA`, `5CAFFA`, `408ACF`, `368AD1`) не встречаются нигде в исходниках, ни как CSS, ни как число. `IdentityColorsTest`, `test_identity_colors`, `DAMAGE` (порядок `DialogColors`, регистр cyan, `_avatar.scss` с `#5cafFA`, `themePresets.ts` с `0x368ad1`/`0x28C9B7`).
- **Апстрим до правки:** синий `#5CAFFA→#408ACF`, бирюзовый `#53edd6→#28c9b7`. Официальный Telegram — те же цвета.
- **Коммиты:** `e9a6865` (2026-10-31), задача 020.

### W-040. Цвета имён идентичностей, своя палитра для тёмных тем (только ветка 020)
- **Где:** `getPeerColorById.ts`.
  - Регэксп `_NAME_COLORS` ищет ровно одну строку `const DialogColorsFg: Array<string[]> = [[...] ×7];` (2.3: своя константа, раньше `,` в общем объявлении). Цвета cyan (`#309EBA`→`#1F8A80`) и blue (`#368AD1`→`#4F6E52`) сверяются и заменяются точной заменой всей строки.
  - `replace` `const _DialogColorsFg = DialogColorsFg;` → `const DialogColorsFgNight = {4: ['#53CCC6'], 5: ['#9DBB9F']}` и `const _DialogColorsFg = DialogColorsFg.slice();`. Копия нужна потому, что `setPeerColors` пишет цвета темы прямо в `DialogColorsFg`.
  - `replace` `  let newColors = replaceColors(_DialogColorsFg.slice(), peerColorOptions);\n  if(themeController.isNight()) {` → ночью берутся `DialogColorsFgNight`, поверх — цвета сервера (`help.getPeerColors`).
- **Зачем:** у Web K один цвет имени на все темы. Тёмные имена бирюзового `#53CCC6` (значение ночной темы Android) — решение на подтверждение (бриф 020).
- **Известное:** Web K применяет цвета имён только после ответа `help.getPeerColors`. Сервер его пока не отдаёт, поэтому имена в группах не окрашены вовсе (бриф 020, задача 024).
- **Проверка:** `test_patch`, `test_identity_colors`, `DAMAGE` (`#3E88F7`, восьмой цвет, `[...DialogColorsFg]`, `peerColorOptions || []`).
- **Коммиты:** `e9a6865`, задача 020.

### W-041. Синий градиент как просто синий — архив и иконка его окна (только ветка 020)
- **Где:** `IDENTITY_AS_PLAIN`, `replace` `background: linear-gradient(#5CAFFA, #408ACF);` → `linear-gradient(var(--peer-avatar-blue-top), var(--peer-avatar-blue-bottom))` в `src/components/archiveDialog.module.scss` и `src/components/featureDetailsIconSticker.module.scss`.
- **Проверка:** `test_patch`, `DAMAGE` (`10%`, `90%`).
- **Коммиты:** `e9a6865`.

### W-042. Белый значок на градиентах иконки возможностей (только ветка 020)
- **Где:** `featureDetailsIconSticker.module.scss`.
  - `expect` — ровно 3 вхождения `  &:global(.background-gradient-`;
  - `replace` для `avatar`, `archive`, `stories` — добавлено `color: white;`.
- **Зачем:** W-036 перевёл значок этой иконки на `--on-primary-color`, а на градиентах он должен остаться белым, как у апстрима.
- **Проверка:** `test_patch`, `DAMAGE` (четвёртый градиент `premium`, `background-gradient-peer`).
- **Коммиты:** `e9a6865`.

### W-074. Значок верификации в цветах Pluma (задача 080)
- **Что и зачем:** аккаунт Pluma (@support) получает `user.verified`, и значок рядом с его именем должен быть «как у Telegram, только в цветах Плюмы» (владелец, задача 080). Форма розетки — Telegram, меняются только цвета: розетка — акцент темы (шалфей `#5B7A5E` в светлой, `#9DBB9F` в тёмной), галочка — цвет «на акценте» (`--on-primary-color`, W-027): белая на светлой теме, `#131513` на светлом шалфее тёмной, как у кнопок (W-036).
- **Апстрим:** значок рисует один `generateVerifiedIcon.ts` (через `generateTitleIcons` и строку верификации профиля): два `<use>` на символы `index.html` — квадрат `#verified-icon-check` (`M8 8H18V18H8V8Z`) под розеткой `#verified-icon-background`, из которой галочка вырезана (`evenodd`), так что галочка — это квадрат, видный сквозь вырез. Цвета — `src/scss/base.scss`: `&-check { fill: #fff; }`, `&-background { fill: var(--primary-color); }`. Отсюда шалфей розетки в темах Pluma был и без правки (W-026); белая галочка на светлом шалфее тёмной темы не читалась. Выбранный чат (W-037 уже переводит его `fill: #fff !important` на `--on-primary-color`) и шапка профиля поверх фото выворачивают розетку и прячут галочку — это остаётся как у апстрима. Строка верификации в профиле (`.profile-bot-verification`) рисует розетку серым цветом текста (`fill: currentColor`) с белой галочкой.
- **Где:** `VERIFIED_BADGE` и `VERIFIED_BADGE_SHAPE` в `ci/patch.py`, вызов в `rebrand()` после W-037.
  - `src/scss/base.scss`, `replace` всего правила `.verified-icon { &-svg …; &-check { fill: #fff; } &-background { fill: var(--primary-color); } }` → `&-check { fill: var(--on-primary-color); }`.
  - `src/scss/partials/_profile.scss`, `replace` `    .verified-icon {\n      &-background {\n        fill: currentColor;\n      }\n    }\n` (строка верификации) — добавлено `&-check { fill: #fff; }`: серая розетка — не акцентная заливка, галочка остаётся белой, как у апстрима (тот же приём, что W-042).
  - `expect` того, на чём держатся цвета: в `generateVerifiedIcon.ts` классы `verified-icon-background`/`verified-icon-check` у двух `<use>` и порядок `svg.append(use2, use);`, в `index.html` — квадрат `#verified-icon-check`. Если апстрим перерисует значок (галочка поверх розетки, другие классы), сборка упадёт.
- **Места показа:** все через этот компонент и эти правила — список чатов, шапка чата, профиль, списки участников, поиск, упоминания, приглашение в чат (`joinChatInvite`), похожие каналы. Отдельной картинки значок не рисует: `public/assets/img/icon-verified.svg` (синий `#33a8e5`) в коде апстрима не используется (`grep` по `src/` и `index.html` пуст), поэтому не перекрашивается.
- **Темы:** *Day*, *Dark Blue* и выбранные пользователем акценты остаются как у апстрима (W-038): розетка в них — их акцент, галочка — `--on-primary-color`, который тема считает от яркости акцента.
- **Проверка:** `verify_verified_badge` — оба правила на месте, и ни в одном `.scss` нет белой галочки (`&-check { fill: #fff|white }`), кроме строки профиля. `test_verified_badge` (правила, выбранный чат, откат каждой правки и лишняя белая галочка в `_chatBubble.scss` роняют `verify`; без правки тест падает), `DAMAGE` (оба правила, классы `<use>`, порядок слоёв, путь символа галочки). Полный прогон `ci/*_test.py` на закреплённом `aa74832e`: 44 теста, OK.
- **Не проверено:** вид в браузере (сборка на этой машине не запускается); проверить в списке чатов, шапке и профиле @support в светлой и тёмной темах.
- **Коммиты:** — (ветка `task/080-verified-badge` в `pluma-web`, не закоммичено).

### W-075. Статус аккаунта поддержки: «service account» вместо «support» (задача 080)
- **Статус.** Ветка `task/080-service-account` репозитория `pluma-web` (от `origin/main` `ac0bf8f`), не закоммичено, не влито, не выпущено (2026-11-11).
- **Что и зачем.** Решение владельца 2026-11-11: аккаунт поддержки (`@support`, `user.support = true`, без статуса «в сети») там, где у человека «был(а) недавно», показывает «service account» — не «support» Telegram и не «service notifications». Текст — ключ локализации на всех языках, не литерал.
- **Где** (`SERVICE_ACCOUNT_STRING`, `service_account()` в `ci/patch.py`, вызов в `patch()` после `no_ai_editor`; апстрим `aa74832e`):
  - `src/lang.ts`, `replace` `  'SupportStatus': 'support',\n` → `  'SupportStatus': 'service account',\n`. Меняется значение существующего ключа; нового ключа и правок кода нет.
  - `expect` в `src/components/wrappers/getUserStatusString.ts`: `      if(user.pFlags.support) {\n        key = 'SupportStatus';\n        break;\n      }\n` (`SERVICE_ACCOUNT_STATUS`) — то, на чём держится текст.
- **Остальные языки.** Web K встраивает только английский (`lang.ts`, `langSign.ts`), всё остальное берёт с сервера: `langPack.ts`, `loadLangPack` запрашивает пакет `web` (сервер отдаёт `webk`) на любом языке, включая `en`, и `getLangPackAndApply` кладёт строки сервера после встроенных, так что строка сервера перекрывает встроенную. Поэтому нужна запись на сервере: `pkg/langpack/override.json`, пакет `webk`, ключ `SupportStatus`, 37 языков (таблица — `docs/tasks/080-service-account-strings.md`), и `pluma-admin langpack import` после выката. Без неё пакет сервера вернёт слово Telegram («support» / «поддержка») и на английском.
- **Кто получает текст.** Ключ читает только `getUserStatusString` (строка 35), после ботов (`user.pFlags.bot` → `Bot`) и до статусов «был(а)…». Аккаунт служебных уведомлений (`SERVICE_PEER_ID`, 777000) идёт раньше, своим ключом `Peer.ServiceNotifications`, и не тронут.
- **Где рисуется.** Всё через `getUserStatusString`: шапка чата и профиль (`appImManager.ts:4242`, `getUserStatus`; для `support` строка «печатает…» и зелёный «в сети» не показываются — `appImManager.ts:4244`), контакты (`sidebarLeft/contactsList.tsx:352`), выбор людей (`appSelectPeers.tsx:1339`), поиск и участники (`appSearchSuper.ts:2150, 2571`, `sortedUserList.ts:67`), новая группа (`sidebarLeft/tabs/newGroup.tsx:241`), чёрный список (`blockedUsers.tsx:56`, если нет имени пользователя), права участника (`permissionsPeerDialog.ts:33`), списки реакций и окна (`popups/reactedList.tsx:91`, `popups/richButton.tsx:88`).
- **Апстрим без правки.** «support» во всех этих местах; на других языках — перевод Telegram из пакета сервера.
- **Проверка.** `verify_service_account(sources)`: в `lang.ts` текст ключа — «service account», старого нет; ветка `support` в `getUserStatusString.ts` на месте; по всем исходникам без комментариев `'SupportStatus'` встречается только в `lang.ts` и `getUserStatusString.ts`, по разу (`SUPPORT_STATUS_USES`). `UpstreamTest.test_service_account` (текст, ветка, строка служебных уведомлений не тронута; возврат «support», другой ключ у статуса и ключ в чужом месте роняют `verify`; упоминание в комментарии — нет; без правки тест падает), четыре порчи в `DAMAGE` (строка `lang.ts`, ключ ветки `support`, ключ у ботов, ключ в `appImManager.ts`).
- **Если апстрим сдвинет.** Другой текст ключа, статус поддержки другим ключом или `SupportStatus` в новом месте → `PatchError` с именем файла: прочитать новое место и решить, годится ли там «service account».
- **Не проверено.** `pnpm run typecheck`, сборка и браузер (на этой машине клиент не собирается); сверка с сервером (импорт пакета `webk` с `override.json`).
- **Коммиты:** — (не закоммичено).

## Premium и платные функции

Контекст: Pluma не продаёт Premium и подарки. Сервер ставит `premium_purchase_blocked` в `help.getAppConfig` (задачи 014, 015). Решение владельца по баннеру — вариант А (бриф 020, пункт про баннер дня рождения). Всё в этом разделе есть **только на ветке `task/020-parity-fixes`** (`cb01766`, 2026-10-31).

### W-076. Расшифровка голосовых и круглых видео; у «на один раз» кнопки нет (задача 080)
- **Статус.** Ветка `task/080-service-account` pluma-web, не закоммичено, не влито (2026-11-12).
- **Что и зачем.** Решение владельца 2026-11-12: расшифровка голосовых и круглых видео доступна всем без ограничений, сервер обслуживает `messages.transcribeAudio`; сообщения «на один раз» не расшифровываются никогда — сервер отказывает, клиенты кнопку не показывают. Правки, прятавшие кнопку (W-068), сняты.
- **Апстрим без правки** (`aa74832e`). Кнопка голосового — `bubbles.ts:11636` (`canTranscribeVoice: true`) → `wrappers/groupedDocuments.ts:82` → `wrappers/document.ts:153` → `audio.tsx:283`/`audioTranscription.tsx:207`; кнопка круга — `wrapRoundVideoBubble` (`bubbles.ts:12862`, `roundVideoBubble.ts:37`, `:229`). Сообщение «на один раз» (медиа с `ttl_seconds`, `isSelfDestructingMediaMessage`, `bubbles.ts:372`) Web K не показывает: `canSeeMessageMedia.ts:9-15` возвращает `false`, `isDrawnAsService` (`bubbles.ts:386`) рисует его служебной строкой с `wrapMessageForReply` (`bubbles.ts:10163`), ветка `if(isDrawnAsService(message))` (`bubbles.ts:9483`) ставит `returnService = true` (`bubbles.ts:10177`), и `if(returnService)` (`bubbles.ts:10195-10203`) выходит до обёрток голосового и круга; `mediaPeek` такие медиа не открывает (`mediaPeek/index.tsx:153`). Патча, прячущего кнопку, поэтому нет.
- **Где** (`transcription()`, `verify_transcription()` в `ci/patch.py`): правок нет, только якоря — `TRANSCRIBE_VOICE`, `TRANSCRIBE_ROUND`, `VIEW_ONCE_MEDIA`, `VIEW_ONCE_AS_SERVICE`, `VIEW_ONCE_ORDER` (`VIEW_ONCE_SERVICE_LINE`, `VIEW_ONCE_SERVICE_SET`, `VIEW_ONCE_RETURN`) в `bubbles.ts`, `VIEW_ONCE_HIDDEN` в `canSeeMessageMedia.ts` (вместе с закомментированным исключением для голосовых: раскомментирует апстрим — проверка падает).
- **Как проверяется.** `verify_transcription`: обе кнопки на месте по одному разу; медиа с `ttl_seconds` скрыто и рисуется служебной строкой; ветка служебной строки, `returnService = true` и `if(returnService)` — по одному разу, по порядку и раньше обеих обёрток. `UpstreamTest.test_transcription` (шесть порч `verify`), семь порч в `DAMAGE`. `ci/patch_test.py` со `./upstream`, CI=1: 51 тест, OK. Сборка, `pnpm run typecheck` и браузер не проверены.

### W-043. Баннер дней рождения: нажатие открывает чат, а не подарок
- **Где:** `src/components/sidebarLeft/birthdaySuggestions.tsx`, функция `birthday_banner()`.
  - Сначала `expect` опор: в `src/lang.ts` строки `'SendMessageTitle': 'Send message'` и `'Suggestion.BirthdayContacts.Today': 'Birthday today'`; в `src/components/popups/pickUser.tsx` `export default function showPickUserPopup(options: PopupPickUserOptions) {`; в `src/lib/appImManager.ts` `public async setPeer(options: Partial<ChatSetInnerPeerOptions> = {}, animate?: boolean): Promise<boolean> {`.
  - Импорты: `showSendGiftPicker` и `showSendGiftPopup` → `showPickUserPopup`; удалены `toastNew` и `useAppState`; добавлен `appImManager`.
  - Большая точная замена от `  const nearbyContacts = createMemo(() => [` до конца `onClick` (`showSendGiftPicker({…});\n  };\n`):
    - один именинник — `appImManager.setPeer({peerId})`, как нажатие в списке чатов (`appDialogsManager`, без `openInner`);
    - несколько — `showPickUserPopup` с `titleLangKey: 'SendMessageTitle'`, `peerType: ['custom']`, списком сегодняшних, взятым в момент нажатия, подписью «Birthday today», без поиска; выбор открывает чат.
- **Апстрим до правки:** нажатие открывает окно подарка или выбор получателя подарка; в список попадают и вчерашние/завтрашние.
- **Проверка:** `verify` — в файле нет `premium_purchase_blocked`, `showSendGift`, `popups/sendGift`, `appGiftsManager`, `Suggestion.BirthdayContacts.Subtitle`, `…Dismissed`. `test_patch` — набор строк есть, а `Gift`, `appConfig`, `toastNew`, `nearbyContacts`, `createEffect`, `setInnerPeer` отсутствуют. `DAMAGE` — 17 случаев по этому файлу и опорам.
- **Коммиты:** `cb01766`, задача 020.

### W-044. Баннер: подпись «Send message» и закрытие без тоста о подарках
- **Где:** тот же файл.
  - `replace` `<PendingSuggestion.Subtitle>{i18n('Suggestion.BirthdayContacts.Subtitle')}</PendingSuggestion.Subtitle>` → `{i18n('SendMessageTitle')}`;
  - `replace` `    toastNew({langPackKey: 'Suggestion.BirthdayContacts.Dismissed'});` → комментарий.
- **Остаётся как у апстрима:** закрытие прячет баннер на день, `help.dismissSuggestion` с `BIRTHDAY_CONTACTS_TODAY` (`test_patch` проверяет `closable={props.onDismiss}` и `appPromoManager.dismissSuggestion`).
- **Апстрим до правки:** подпись «Send them a Gift.»; после закрытия тост, что подарок можно отправить позже в Настройках.
- **Коммиты:** `cb01766`.

### W-045. Баннер показывается без продажи Premium
- **Где:** тот же файл.
  - Импорт `solid-js` без `createEffect`;
  - удалено `const [{appConfig}] = useAppState();`;
  - `canLoadBirthdayContacts` (`!appConfig.premium_purchase_blocked`) удалена: убрана из `canShowBirthdayContacts`, из `refreshForNewDay` и из `onAccountSwitched` (две последние проверки появились в 2.3, загрузка там теперь без условия);
  - `createEffect`, который следил за гейтом, заменён на `onMount(() => { void loadContactBirthdays(); })`;
  - удалён эффект, который заранее загружал `appGiftsManager.getStarGiftOptions()`.
- **Апстрим до правки:** при `premium_purchase_blocked` баннер скрыт. Официальный Telegram ведёт себя так же: Android и Web K прячут его по этому флагу (бриф 020). Здесь Pluma сознательно отличается от Telegram.
- **Остаётся:** показ после ответа `help.getPromoData` и если `dismissed_suggestions` не содержит ключа. Список именинников — из `contacts.getBirthdays`.
- **Коммиты:** `cb01766`.

### W-046. Строка «День рождения» в профиле: подарок только при продаже Premium
- **Где:** `src/components/peerProfile.tsx`, `birthday_row()`.
  - `replace` `PeerProfile.Birthday = () => {\n  const context = useContext(PeerProfileContext);` — добавлено `const appConfig = useAppConfig();`;
  - `replace` `    if(isToday()) {\n      return () => showSendGiftPopup({` → `if(isToday() && !appConfig.premium_purchase_blocked)`.
- **Зачем:** без этого в день рождения строка открывала окно подарка. Так ведут себя вход подарка в чате Web K (`Chat.canGiftPremium`) и профиль Android (`ProfileActivity` `containsGift`), по брифу 020. Без подарка строка копирует дату, как в любой другой день.
- **Апстрим до правки:** подарок без проверки флага. Здесь Pluma повторяет поведение Telegram Android.
- **Проверка:** `test_patch`, `DAMAGE` (`usePeerProfile()`, `canGift()`).
- **Замечание:** `useAppConfig` используется без добавления импорта, значит, апстримный файл уже импортирует его. `expect` на этот импорт нет: если апстрим уберёт импорт, сломается `pnpm run typecheck`, а не патч.
- **Коммиты:** `cb01766`.

### W-047. Что из Premium не трогается
Записано, чтобы не искать. Кроме тегов «Избранного» (W-065), остальные экраны Premium, Stars и подарков патч не меняет. Их видимость задаёт сервер (`premium_purchase_blocked` и т. п.). Тексты «Telegram Premium» превращаются в «Pluma Premium» только через W-019.

### W-065. Теги «Избранного» без Premium
- **Что и зачем:** решение владельца 2026-11-03 (задача 053). Теги Saved Messages доступны каждому пользователю, как Premium-пользователю Telegram: поставить и снять тег, фильтр по тегу, переименование. Pluma не продаёт Premium, а сервер обслуживает теги для всех (`messages.getSavedReactionTags`, `updateSavedReactionTag`, `messages.search` с `saved_reaction`, `updateSavedReactionTags`). Серверного сигнала у Web K нет: все гейты смотрят на Premium своего пользователя (`rootScope.premium`, `usePremium()`).
- **Где:** функция `saved_tags()` в `ci/patch.py`.
  - Новый файл `src/lib/appManagers/utils/reactions/savedTagsAvailable.ts`: `export default function savedTagsAvailable() { return true; }`. Если апстрим принесёт файл с таким путём, патч падает.
  - Импорт `savedTagsAvailable` добавляется после импорта `hotReloadGuard` из `@lib/solidjs/hotReloadGuardProvider` в четырёх файлах гейтов (`SAVED_TAG_GATES`; с 2.3 окно открывается через `hotReloadGuard.showPremiumPopup`, своего импорта `showPremiumPopup` в файлах нет).
  - Гейты (номера строк — закреплённый апстрим `346844bf`):
    - `src/components/chat/contextMenu.ts:465-468` — правый клик по тегу: `this.isTag && !rootScope.premium` → `this.isTag && !savedTagsAvailable()`. Без правки вместо меню «Фильтр / Переименовать» (`:764-799`) открывается окно Premium.
    - `src/components/chat/contextMenu.ts:1809-1812` — тег из полосы реакций контекстного меню: `!rootScope.premium && tags` → `!savedTagsAvailable() && tags`.
    - `src/components/chat/bubbles.ts:3650-3654` — клик по тегу на сообщении (фильтр или меню): `!rootScope.premium` → `!savedTagsAvailable()`.
    - `src/components/chat/topbarSearch.tsx:951-952` — теги над поиском: без `is-locked` и без псевдо-тега «Unlock» (`premium_lock`); `isPremium()` → `savedTagsAvailable()`.
    - `src/components/chat/topbarSearch.tsx:1008-1011` — клик по тегу в поиске: `!isPremium()` → `!savedTagsAvailable()`. Других проверок Premium в файле нет, поэтому удалены ставшие ненужными `const isPremium = usePremium();` (`:387`) и импорт `usePremium` (`:45`).
    - `src/components/chat/reactionsMenu.ts:117` — подсказка над тегами: `Reactions.Tag.Description` вместо промо `Reactions.Tag.PremiumHint`.
  - Быстрая реакция при наведении (`bubbles.ts:3189-3197`) в «Избранном» не показывается (`bubbles.ts:3093`, `this.peerId !== rootScope.myId`), поэтому обходного пути без гейта нет.
- **Лимит тегов на сообщение не правится.** Web K берёт его из appConfig сервера: `appReactionsManager.sendReaction` (`src/lib/appManagers/appReactionsManager.ts:694`) → `apiManager.getLimit('reactions')` (`src/lib/appManagers/apiManagerMethods.ts:368-395`): для не-Premium `reactions_user_max_default` (`:375`, `:390`). Лишние снимаются по `chosen_order` (`appReactionsManager.ts:767`). Теги и обычные реакции идут через этот же код. Сервер отдаёт `reactions_user_max_default=3`, значит, до трёх реакций и до трёх тегов на сообщение. Патч только сверяет (`expect`) обе строки.
- **Что не меняется:** custom emoji в тегах и реакциях, остальные Premium-функции тех же файлов (например, `onAddTaskClick` в `contextMenu.ts` по-прежнему проверяет `rootScope.premium`). Новых строк интерфейса нет: промо-тексты становятся недостижимыми.
- **Проверка:**
  - `verify`: файл функции возвращает `true`; `savedTagsAvailable` встречается только в нём и в четырёх файлах гейтов; каждый `showPremiumPopup({feature: 'saved_tags'})` в этих файлах стоит под `if(…)`, где спрашивается `savedTagsAvailable()` и нет `premium` (в `reactionsMenu.ts` ещё один — ссылка «Learn more» в промо-подсказке); новый путь к этому окну, которого патч не знает, роняет прогон; подсказка тегов не зависит от Premium; в `topbarSearch.tsx` нет `isPremium`/`usePremium`.
  - `test_patch`: результат каждого гейта, импорт ровно один раз, `onAddTaskClick` остался за Premium, `getLimit('reactions')` на месте, список файлов, где вызывается функция.
  - `test_saved_tags_file_of_upstream`: апстрим с собственным `savedTagsAvailable.ts` роняет патч.
  - `DAMAGE`: 15 случаев — каждый гейт, импорты, `getLimit`/ключи лимита, неизвестный гейт (в `bubbles.ts` и `contextMenu.ts`), вызов функции вне гейтов (`chat.ts`).
  - 2026-11-04: `python3 -I ci/patch_test.py` — 33 теста, OK (UpstreamTest не пропущен, 134 случая `DAMAGE`). Без вызова `saved_tags()` `test_patch` падает. Сборка (`pnpm run typecheck`, `vite build`) и проверка в браузере не выполнялись.
- **При обновлении:** если апстрим сам откроет теги или поменяет гейты, упадёт `replace` или проверка в `verify`; новый вызов окна Premium с `saved_tags` нужно прочитать и решить, гейт ли это тегов. Если `getLimit('reactions')` перестанет определять число тегов, упадёт `expect`: тогда проверить, не стал ли лимит жёстким для не-Premium.
- **Коммиты:** не закоммичено, ветка `task/053-saved-tags`, задача 053.

### W-067. Премиум-стикеры без Premium (задача 058)
- **Статус.** Ветка `task/058-premium-stickers` (`0de2ee1`), не влита, не выпущена (2026-11-08).
- **Что и зачем.** Премиум-стикеры (`getStickerEffectThumb`, `video_thumbs`) отправляются, показываются и предлагаются всем, как с Premium в Telegram; Pluma Premium не продаёт (отчёт владельца 2026-11-07, подтвердить решение). `premium_purchase_blocked` ещё и прячет такие стикеры из наборов (`tabs/stickers.ts`).
- **Где** (`premium_stickers()` в `ci/patch.py`, `PREMIUM_STICKER_GATES`; новый файл `src/lib/appManagers/utils/stickers/premiumStickersAvailable.ts`, импорт — за импортом `getStickerEffectThumb` в каждом файле):
  - `src/components/chat/input.ts:4583` — окно Premium вместо отправки;
  - `src/lib/appManagers/appMessagesManager.ts:5100` — локальная копия пересылки с `nopremium`;
  - `src/components/emoticonsDropdown/tabs/stickers.ts:570` — стикеры, скрытые при `premium_purchase_blocked`;
  - `src/lib/appManagers/appStickersManager.ts` (`filterShowableStickers`, 2.3) — подсказки по эмодзи;
  - `src/components/wrappers/sticker.ts:194` — значок замка.
- **Не правится.** Эффекты отправки (`sendContextMenu.ts:118`) и кастомные эмодзи (вопрос владельцу в брифе). Эффект у получателя играет `wrappers/sticker.ts:742` без проверки Premium.
- **Как проверяется.** `verify_premium_stickers` (функция `true`, вызовы только в пяти гейтах, каждый гейт), `test_premium_stickers`, `test_premium_stickers_verify`, порча каждого гейта в `DAMAGE`. `ci/patch_test.py` со `./upstream`: 35 тестов, OK. Сборка и проверка в браузере не делались.

### W-073. Нет ИИ-редактора сообщений (задача 079)
- **Статус.** Ветка `task/079-remove-ai-editor` pluma-web, не закоммичено, не влито (2026-11-11).
- **Что и зачем.** Решение владельца 2026-11-11 (задача 079): у Pluma нет языковой модели, поэтому ИИ-редактор сообщений (переписать, исправить, сменить стиль, перевести набранный текст; `messages.composeMessageWithAI`, `messages.composeRichMessageWithAI`, `aicompose.*`) не предлагается ни в одном клиенте. Сервер их не обслуживает: `messages.composeRichMessageWithAI` отвечает `ErrEnterpriseIsBlocked` (`app/bff/messages/internal/core/messages.composeRichMessageWithAI_handler.go`), а служба `RPCAiComposeTone` (`messages.composeMessageWithAI`, `aicompose.*`) не маршрутизирована в `session.yaml`, и прокси отвечает `ERR_ENTERPRISE_IS_BLOCKED`. В tweb это `aiEditorPopup` и `createWithAiPopup`.
- **Где** (`NO_AI_EDITOR_EDITS`, `no_ai_editor()` в `ci/patch.py`; апстрим `aa74832e`):
  - `components/chat/input.ts`: поле сообщения (`RichMessageInput`) не получает `ai: this.getAiEditorContext()`, поэтому не создаёт кнопку ИИ, а кнопка ИИ его панели инструментов скрыта (`aiButton.hidden = !this.options.onAi`);
  - `components/popups/newMedia.tsx`: подпись в окне отправки медиа (`InputFieldMessage`) не получает `ai`, кнопки нет;
  - `components/chat/markupTooltip.ts`: `aiAvailable = false`, кнопка ИИ всплывающей панели форматирования и разделитель скрыты (она нажимала ту же кнопку поля).
- **Апстрим без правки.** Кнопка ИИ появляется в поле от 72 px высоты и в подписи медиа, во всплывающей панели форматирования — всегда.
- **Как проверяется.** `verify_no_ai_editor(sources)`: правки на месте; по всем исходникам без комментариев вызовов `.getAiEditorContext(` и `createAiEditorContext(` — только определение в `input.ts` и сама функция, `useAiEditorButton(` / `<AiEditorButton` — только в `richMessageInput/ai.tsx`, `index.tsx`, `aiButton.tsx`, `inputFieldMessage.tsx`. `NoAiEditorTest`; порча каждого якоря в `DAMAGE` на настоящем апстриме (`UpstreamTest`).
- **Осталось (сознательно).** Меню отправки «отправить как есть / выключить стиль» появляется только при сохранённом стиле, а сохранить его можно только в редакторе. Ссылки на стиль (`internalLinkProcessor.ts`, `viewTonePopup`) — ошибка сервера. Окно перевода — задача 027.
- **Не проверено.** `pnpm run typecheck`, сборка vite и браузер (CI после пуша).


## Медиа

### W-048. «Добавить» в наборе стикеров, открытом по ссылке (снято в задаче 074)
- **Статус:** правка убрана при переходе на 2.3 (686). Апстрим исправил это сам: `toggleStickerSet(set)` принимает набор и читает кэш по нему (`set = this.getCachedStickerSets(set)[0]?.stickerSet.set ?? set`, `appStickersManager.ts`); набор, открытый по ссылке, передаётся ей напрямую. По чтению кода; запуском на 2.3 не проверено.

## Сборка, CI и подпись

Подписи у веб-клиента нет: сайт — статика. Секретов сборка не использует. `PLUMA_SERVER_URL` и `PLUMA_RSA_PUBLIC_KEY` — переменные (`vars`), не секреты. `GITHUB_TOKEN` нужен только для публикации образа в ghcr.

### W-049. Закрепление апстрима — `upstream.env`
- Поля перечислены в «Общих сведениях». Обновляются вручную и все вместе. Dependabot их не трогает.
- Коммиты: `facdd16`.

### W-050. `ci/fetch-upstream.sh`
- `git init` + `fetch --depth 1 origin $UPSTREAM_REF`, три попытки с таймаутом 10 мин, проверка `rev-parse HEAD`.
- Сабмодули (`src/solid`, `src/opus-recorder`) остаются пустыми: Solid берётся из `src/vendor`, воркеры Opus — из `public/`.
- Коммиты: `facdd16`.

### W-051. `ci/configure.sh`
- Задан хотя бы один из `SERVER_URL`/`RSA_PUBLIC_KEY` — цель `server`, и тогда обязательны оба; иначе цель `dev` из `config/dev`.
- Патчит только чистый checkout (`git status --porcelain` пуст).
- Пишет `target=` в `$GITHUB_OUTPUT`.
- `EDGE_WS_URLS` (необязательная, W-086) считается переменной сервера: заданная без `SERVER_URL` и `RSA_PUBLIC_KEY` роняет сборку; для `dev` берётся `PLUMA_EDGE_WS_URLS` из `config/dev/server.env` (пусто).
- Коммиты: `facdd16`.

### W-052. `config/app.env`
- `PLUMA_APP_NAME=Pluma`, `PLUMA_API_ID=10004` (10001 Android, 10002 iOS, 10003 Desktop, 10004 Web), `PLUMA_API_HASH` — 32 hex. Это не секрет: значение несёт любой клиент. В реестр значение не переносится.
- `Config` проверяет формат (имя — буквы, цифры, пробел, точка, дефис; hash — строчные hex).
- Коммиты: `facdd16`.

### W-053. `config/dev/`
- `server.env`: `PLUMA_SERVER_URL=ws://localhost:11443/apiws`.
- `server_public.pem`: публичный dev-ключ сервера, отпечаток `14037083214707814241` (`KeyTest.test_dev_key_fingerprint`).
- Коммиты: `facdd16`.

### W-054. `ci/setup.sh`
- Проверяет, что `node --version` = `v$NODE_VERSION`, ставит `pnpm@$PNPM_VERSION` через npm (три попытки) и сверяет версию.
- Коммиты: `facdd16`.

### W-055. `ci/build.sh`
- Требует `.pluma-patch.json` с той же целью.
- Снимает все `VITE_*` из окружения.
- `pnpm install --frozen-lockfile`, `pnpm run typecheck` (как в сборке апстрима), `pnpm exec vite build`.
- Сайт собирается так же, как `build.js` апстрима: каталоги и файлы `public/`, которые оставляет `keepAsset.js` апстрима, затем поверх `dist/`.
- Затем `check_bundle.py`, архив `pluma-web-2.2-676-<target>.tar.gz` и `.sha256`.
- **При обновлении:** если апстрим поменяет устройство `build.js` или `keepAsset.js`, сборку сайта надо сверить заново.
- Коммиты: `facdd16`.

### W-056. `ci/check_bundle.py` — проверка готового сайта
- Читает каждый файл сайта, включая source maps и бинарные (как latin-1).
- Ищет: адреса из сетей Telegram (`TELEGRAM_NETWORKS`), IPv6-префиксы, ключи и отпечатки, `.web.telegram.org`, `_websync_`, учётные данные (api_hash Telegram, VAPID-ключ, GCM sender id `122867383838`).
- Требует:
  - WebSocket только на URL сервера, нет чтения флагов HTTP (на 2.3: `Modes.http = isFlagOn('http')` и `!isFlagOn('noMultipleTransports')` в минифицированном виде; сами имена флагов остаются в любой сборке, поэтому ищется форма чтения). `tree.expect` в `ci/patch.py` останавливает патч, если апстрим изменит эти строки в `src/config/modes.ts`. На настоящей сборке новые выражения ещё не проверены;
  - есть modulus, api_hash и `layer:228`;
  - `<title>Pluma</title>` и имя в манифестах;
  - иконки из `brand/web`, нет скриншота;
  - «Sign in to Pluma», `plm://login?token=` и нет `tg://login`.
- Тесты: `BundleTest`.
- Коммиты: `facdd16`, `8cd3f81`, `bb3c634`, `abb939c`.

### W-057. `verify()` в `ci/patch.py` — проверка исходников после правок
- Во всех исходниках (`src/**/*.{ts,tsx,js,mjs,scss}` без тестов, моков, фикстур и `src/scripts`), а также в `index.html`, `vite.config.ts` и манифестах нет следов Telegram (`telegram_traces`) и чтения `VITE_API_ID`/`VITE_API_HASH`/`VITE_PUSH_SERVER_KEY`.
- Дальше проверки из W-001, W-002, W-003, W-004, W-011, W-013, W-014, W-015, W-019, W-024. На ветке 020 ещё W-039 и W-043.
- Тесты: `TraceTest`, `DAMAGE` (адрес, URL и модуль в комментарии `networker.ts`).
- Коммиты: `facdd16` и далее по каждой области.

### W-058. Workflow `.github/workflows/web.yml`
- Триггеры: push в `main`, pull request, еженедельно (`41 4 * * 1`, «канарейка»), вручную.
- Задачи:
  - `check`: `fetch-upstream`, `python3 -I ci/patch_test.py -v`, `shellcheck -x ci/*.sh e2e/*.sh brand/*.sh`;
  - `build`: Node из `upstream.env` через `actions/setup-node`, `ci/setup.sh`, fetch, `configure` с `vars.PLUMA_SERVER_URL`/`vars.PLUMA_RSA_PUBLIC_KEY` (и `vars.PLUMA_EDGE_WS_URLS`, W-086), кэш pnpm store по `upstream/pnpm-lock.yaml`, `ci/build.sh`, артефакт на 30 дней (push и ручной запуск);
  - `image`: только цель `server` на `main` — `docker/build-push-action` с `ci/site.Dockerfile`, `ghcr.io/<owner>/pluma-web:<sha>`, `linux/amd64`, `provenance: false`.
- Все actions закреплены по SHA.
- Коммиты: `06895df` (2026-10-24), `214779d` (образ, 2026-10-29), `19c2741` (shellcheck для `brand/`).

### W-059. `.github/dependabot.yml`
- Еженедельные PR только для github-actions.
- Апстрим, Node, pnpm и Playwright обновляются вручную.
- Коммиты: `06895df`.

### W-060. `ci/site.Dockerfile`
- `FROM caddy:2.11.6-alpine@sha256:d44355d3…`, `COPY . /srv/`.
- Caddyfile (TLS, `/apiws` на шлюз) приносит репозиторий сервера (`docker-compose.web.yaml`, `docs/ops/deployment.md`).
- Коммиты: `214779d`.

### W-061. Бренд-кит и рендер — `brand/`
- `brand/src`:
  - `pluma-icon.svg`, `pluma-icon-square.svg`, `pluma-mark.svg`, `pluma-mark-mono.svg` — из кита владельца как есть;
  - `pluma-favicon.svg` (знак на плотной подложке для 16 px) и `pluma-qr-logo.svg` (знак на белом диске для QR) — производные.
- `brand/render.sh` (rsvg-convert, ImageMagick 7) рендерит `brand/web/assets/img/*` по путям `public/` апстрима, без меток времени, так что рендер воспроизводим.
  - Размеры и раскладка плиток Windows повторяют апстрим.
  - `favicon_unread.ico` — PNG 32 px под этим именем, как у апстрима. По комментарию скрипта, на файл никто не ссылается.
  - Скрипт печатает SHA-256 каждого файла.
- После изменения SVG — перерендерить и закоммитить.
- Коммиты: `19c2741` (2026-10-29), задача 017.

## Прочее

### W-062. Проверка на стенде — `e2e/`
- `e2e/run.sh` поднимает e2e-стенд из `PLUMA_SERVER_DIR` (его `test/e2e/run.sh`, `E2E_PROJECT` по умолчанию `pluma-web-e2e`), собирает клиент под одноразовый ключ стенда (`go run ./tools/genserverkey -show`) и раздаёт его на `127.0.0.1`.
- Номер — фиктивный `+120155501xx`, добавляется в allowlist.
- Playwright 1.64.1, Chromium, `--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE localhost`. Любой запрос не на localhost роняет прогон.
- Сценарий: вход с кодом из `pluma-admin`, регистрация, сообщение в «Избранное», создание папки чатов (Web K берёт лимиты из `help.getAppConfig`); второй браузер должен увидеть сообщение и папку.
- Стенд и файлы браузера удаляются в конце.
- Коммиты: `5f1ffda` (2026-10-24), `93ebb14` (папка, `actionTimeout` 30 с), `4b42d8e` (пузырь отбирается по `data-mid`: в 2.3 при отправке есть летящая копия), `5409719` (меню открывается повторно).
- 2026-11-09, 2.3 (686), сервер на слое 233 (ветка `task/batch-20261109d`): сценарий пройден, 0 запросов вне машины.

### W-063. Остальные файлы репозитория
- `LICENSE` — GPL-3.0, как у апстрима.
- `README.md` — описание всего перечисленного. Коммиты: `c77afd2`, `d6475fe`, дополнения в `214779d`, `cb01766`, `e9a6865`, `fe68fd5`.
- `.gitignore` — `/upstream/`, `/out/`, `/.e2e/`, `/.pnpm-store/`, `/e2e/node_modules/`, `__pycache__/`.
- `.shellcheckrc` — `source-path=SCRIPTDIR/..`.
- Коммиты: `b7fef84`, `facdd16`.

### W-064. `.pluma-patch.json` в checkout (добавленный файл)
- Пишется после успешных `patch` и `verify`.
- Содержит цель, имя, `api_id`, `api_hash`, layer, URL сервера, modulus, exponent и отпечаток.
- Читают `ci/build.sh` (сверка цели) и `check_bundle.py`. В сайт файл не попадает: он лежит в корне checkout, а не в `public/` или `dist/`.
- Коммиты: `facdd16`.
- С задачи 095 (`1aa5f78`) в нём ещё `build_id` и `required_epoch` (W-083), их сверяет `check_bundle.py`.

### W-083. Свой файл выпуска у каждой сборки, проверка раз в 15 минут и при возврате на вкладку, обязательный выпуск по эпохе (задача 095)
- **Статус.** Ветка `task/095-update-prompts` pluma-web, коммит `1aa5f78` (2026-11-13), не влито, не выкачено. Апстрим tweb `aa74832e`.
- **Что и зачем.** Решение владельца 2026-11-13: новая выкладка сайта доходит до открытой вкладки примерно за час, оператор может сделать выпуск обязательным. Апстрим раз в 30 минут читает `version` сайта и показывает кнопку обновления, если она не равна `App.versionFull` (`src/components/sidebarLeft/index.ts:396-412`), но у всех сборок Pluma одного апстрима это одна строка `2.3 (686)` (W-008), и выкладку Pluma он не замечал. `public/version` и `VITE_VERSION_FULL` не тронуты (бриф 095 предлагал менять их; сделано отдельным файлом, чтобы W-008 и `versionFull` в `clientVersion` и выгрузке логов остались апстрима).
- **Где** (`update_prompts()` / `verify_update_prompts()` в `ci/patch.py`, вызов в конце `patch()`):
  - **файл выпуска.** `public/pluma-version` (добавленный файл) — `{"build": "<коммит pluma-web>", "epoch": <PLUMA_REQUIRED_EPOCH>}`. Коммит даёт `ci/configure.sh` (`git rev-parse HEAD`, параметр `--build-id`; на `main` это и тег образа `ghcr.io/sckraaa/pluma-web`). Имя без расширения: service worker отвечает из кэша только на `.js`, `.json` и т. п. (`src/lib/serviceWorker/index.service.ts`, регэксп `SERVICE_WORKER_CACHED`, `expect`); сборка его сохраняет (`keepAsset.js:3`, `asset.includes('version')`, `expect`). Если апстрим сам заведёт файл с таким именем — `PatchError`;
  - **код.** `src/config/app.ts`: после `build: +import.meta.env.VITE_BUILD,` — `plumaBuild: '<коммит>'`, `plumaRequiredEpoch: <N>` (`replace`);
  - **проверка.** `src/components/sidebarLeft/index.ts`: блок `CHECK_UPDATE_INTERVAL = 1800e3` / `fetch('version', …)` заменён целиком (`UPDATE_CHECK`, `replace`): `fetch('pluma-version', {cache: 'no-cache'})` раз в 15 минут (`900e3`) и при `visibilitychange` (вкладка видима) и `focus`, не чаще раза в минуту (`CHECK_UPDATE_AGAIN_AFTER`). Другая сборка — кнопка обновления апстрима (`this.updateBtn`, перезагрузка `appNavigationController.reload()`, `expect`); откат — тоже другая сборка. Импорт `showDeactivatedScreen` (`UPDATE_IMPORT`);
  - **обязательный выпуск.** Эпоха сайта выше `App.plumaRequiredEpoch` — экран `showDeactivatedScreen` апстрима (`src/pages/deactivatedScreen.ts:15`, `closable: true`, `onClose: onClick` — `expect`), любое закрытие перезагружает вкладку, проверки останавливаются. Эпоха — `PLUMA_REQUIRED_EPOCH` в `config/app.env` (сейчас `0`, только целое от 0): поднять на один в изменении, которое выпускается обязательным, и никогда не опускать;
  - **строки.** `src/lang.ts`, после `Deactivated.LoadFailed.Subtitle`: `Pluma.Update.Required.Title` («Update required»), `Pluma.Update.Required.Subtitle`. Остальные языки — из языкового пакета сервера.
- **Апстрим без правки.** Раз в 30 минут `version`; кнопка не появлялась у выкладок Pluma; обязательных обновлений нет. Проверка — в списке чатов после входа, страница входа не спрашивает (и в апстриме, и здесь).
- **Как проверяется.** `verify_update_prompts`: каждая правка ровно один раз и без текста апстрима, строки в `lang.ts` по одному разу, `fetch` файла `version` нигде, `pluma-version` читает только `sidebarLeft/index.ts`, файл выпуска равен коммиту и эпохе сборки; `check_bundle.py` — `pluma-version` сайта равен `build_id`/`required_epoch` из `.pluma-patch.json`, код несёт `build_id`. Тесты `test_update_prompts` (в том числе эпоха 2), `test_update_prompts_upstream_file`, `test_update_prompts_verify`, `BundleTest`, `DAMAGE` (блок проверки, импорт, `VITE_BUILD`, якорь строк, `closable`, сигнатура экрана, кнопка, `keepAsset.js`, кэш service worker).
- **Не проверено.** В браузере: кнопка после выкладки, проверка при возврате на вкладку, экран обязательного выпуска. Строки `Pluma.Update.Required.*` в языковом пакете сервера (`pkg/langpack/own.json`) на 2026-11-13 нет: на других языках экран будет по-английски, пока их не добавят.

---

## Пробелы и замечания

- Номера записей стабильны: новая правка получает следующий свободный номер, удалённая оставляет свой номер пустым с пометкой.
- W-038 и W-047 — не правки, а пометки «здесь патч ничего не меняет».
- Значения флагов `VITE_MTPROTO_*` в апстримном `.env` здесь не приведены: файлы `.env` по правилам проекта не читаются. Что апстрим по умолчанию стартует на HTTP, известно из README и брифа 012.
- `useAppConfig` в W-046 не охранён `expect` (см. замечание в записи).
- Решение на подтверждение (бриф 020): тёмный цвет имён бирюзового `#53CCC6` на всех платформах.

### W-068. Premium для всех: звезда, кнопка статуса (задача 071)
- **Статус.** Ветка `task/071-premium-for-everyone` (`b34d7f8`), не влита, не выпущена (2026-11-09).
- **Что и зачем.** Сервер ставит флаг `premium` всем (ADR 0041). Строка Premium в настройках уже закрыта `isPremiumPurchaseBlocked`.
- **Где** (`PREMIUM_FOR_EVERYONE_EDITS` в `ci/patch.py`):
  - `components/generateTitleIcons.ts`: звезды нет;
  - `components/sidebarLeft/index.ts`: кнопки эмодзи-статуса в шапке нет;
  - `helpers/dom/createStickersContextMenu.ts`: пункта «Set as Status» в меню эмодзи нет (задача 074), `account.updateEmojiStatus` сервер не обслуживает;
  - `components/webApp.tsx`: `web_app_set_emoji_status` сразу отвечает мини-приложению `emoji_status_failed` с `SERVER_ERROR`, без окна согласия; `web_app_request_emoji_status_access` отвечает `cancelled` (`bots.toggleUserEmojiStatusPermission` сервер тоже не обслуживает);
  - `lib/internalLinkProcessor.ts`: ссылка `emoji-status` (из `chats` и `settings`) ничего не открывает; без правки она вела к промо Premium, потому что кнопки в шапке нет.
- **Снято (задача 080, 2026-11-12).** Правки `components/chat/bubbles.ts`, прятавшие расшифровку (`canTranscribeVoice: false` у голосовых и у документа в превью ссылки, вызов `wrapRoundVideoBubble` под `if(false)`), убраны: сервер обслуживает `messages.transcribeAudio` всем, у всех Premium (ADR 0041). Кнопки голосовых и круглых видео — как у апстрима (W-076).
- **Как проверяется.** `verify_premium_for_everyone`, `PremiumForEveryoneTest`, `test_no_way_to_an_emoji_status`.

### W-069. Бустов нет: пункты меню, ссылка, «Не ограничивать бустеров» (задача 071)
- **Статус.** Ветка `task/071-premium-for-everyone` (`18482a0`), не влита, не выпущена (2026-11-09).
- **Что и зачем.** `premium.getBoostsStatus` отвечает уровнем 0. Ограничения своих реакций по уровню в Web K нет (`sidebarRight/tabs/chatReactions.tsx`), правки не требует.
- **Где** (`PREMIUM_FOR_EVERYONE_EDITS` в `ci/patch.py`):
  - `components/chat/topbar.ts`: пунктов `BoostChannel`, `BoostGroup` нет, через них открывалась и вкладка `boosts.tsx`;
  - `lib/internalLinkProcessor.ts`: ссылка `boost` открывает канал;
  - `groupPermissions.tsx`: секция бустеров не показывается.
- **Как проверяется.** `verify_premium_for_everyone`, `PremiumForEveryoneTest`; якоря — на `346844bf`. Сборка и экран не проверены.

### W-072. Подарков нет: меню чата, профиль, QR-код (задача 074)
- **Что и зачем.** Подарки продаются за Stars, которых в Pluma нет (ADR 0041). `stargifts_blocked` из конфигурации tweb не читает (ключ есть только в `appConfig.d.ts`), поэтому входы показывались бы всем.
- **Где** (`PREMIUM_FOR_EVERYONE_EDITS` в `ci/patch.py`):
  - `components/chat/topbar.ts`: «Send a Gift» в меню чата, был и на 2.2;
  - `components/peerProfile.tsx`: тот же пункт в меню профиля, новое в 2.3;
  - `components/popups/myQrCode.tsx`: панели «Подарки» нет, новое в 2.3 (её «Browse Gifts» открывал магазин). Код панели остаётся недостижимым;
  - `components/chat/input.ts`: `hasGift = false`, на нижней плашке канала, куда пользователь не может писать, нет кнопки подарка (новое в 2.3);
  - `lib/internalLinkProcessor.ts`: ссылки `send-gift` и `send-gift/self` ничего не открывают.
- **Без правки.** `Chat.canGiftPremium` и строка в настройках закрыты `premium_purchase_blocked`; строка дня рождения в профиле — W-046, баннер — W-043; `btnSendGift` требует `display_gifts_button`, сервер его не ставит.
- **Как проверяется.** `verify_premium_for_everyone`, `PremiumForEveryoneTest`, `test_patch` (нет `id: 'gifts'`), `test_no_gift_entries`.

### W-084. Telegram Business снова виден, без переключателя рекламы (задача 105)
- **Статус.** Ветка `task/105-client-patches` pluma-web поверх `origin/main` (`c3d28d8`), коммит `5283d94`, не влита, не выпущена (2026-11-16). Апстрим tweb 2.3 (686), `aa74832e`.
- **Что и зачем.** Задача 105 (ADR 0067): сервер обслуживает Telegram Business всем с Premium, а Premium у всех (ADR 0041).
  - Строка «Telegram Business» в настройках была внутри `<Show when={!premiumBlocked()}>` вместе с Premium, звёздами и подарком (`components/sidebarLeft/tabs/settings.tsx:474-483`); Pluma этот блок не показывает (`premium_purchase_blocked`). Строка вынесена в свой `<Section>` перед блоком, остальное в блоке как было.
  - Поиск по настройкам: `TelegramBusiness` убран из `SETTINGS_SEARCH_SALE_ROWS` (частичный откат W-070), запись `AppSettingsTab:TelegramBusiness` снова в поиске. Раздел Business в редактировании профиля (`editProfile.tsx:422-…`) был виден и раньше.
  - Окно Business у пользователя с Premium открывает редакторы часов, местоположения, ссылок, вступления и бота (`components/popups/premium.tsx:108-114`); переключатель «Не скрывать рекламу» (`SponsoredToggle`, `components/premium/promoSlide.tsx:110-112`) убран вместе с импортом: рекламы в Pluma нет, `account.toggleSponsoredMessages` сервер не обслуживает (ADR 0067, п. 7). Файл `sponsoredToggle.tsx` остаётся недостижимым.
- **Где** (`BUSINESS_EDITS`, `business()` в `ci/patch.py`, после `premium_for_everyone`): `settings.tsx` — строка перед блоком с комментарием `{/* pluma: … */}`; `promoSlide.tsx` — импорт удалён, `<Show>` заменён комментарием.
- **Апстрим без правки.** Строка Business только при открытой покупке Premium; окно Business с переключателем рекламы.
- **Как проверяется.** `verify_business`: каждая правка на месте, прежнего текста нет; кнопка `showBusinessPopup()` одна и стоит до блока продажи; `AppSettingsTab:TelegramBusiness` нет в `SALE_ENTRIES`; `SponsoredToggle` в `promoSlide.tsx` нет. `BusinessTest`: строки нет в `SETTINGS_SEARCH_SALE_ROWS`, применение и повторный прогон (строка до блока, `<Section>` сбалансированы), изменённый апстрим, откат каждой правки, строка внутри блока или вторая, запись поиска снова в `SALE_ENTRIES`, переключатель снова в окне. `DAMAGE` — порча каждой правки на закреплённом апстриме (`UpstreamTest.test_damage`). Полный `patch.py` на копии апстрима `aa74832e` — проходит, в диффе только эти места. `python3 -I ci/patch_test.py` со `./upstream`: 60 тестов, OK, без пропусков.
- **Не проверено.** Сборка Vite и браузер: строка в настройках, поиск «Business», окно без переключателя рекламы (строка `TESTING-BACKLOG`, задача 105).

### W-085. Большие файлы через HTTPS-CDN (задача 107)
- **Статус.** Ветка `task/107-web-https-cdn` pluma-web поверх `origin/main` (`c3d28d8`), коммит `63b3162`, не влито, не выпущено (2026-11-16). Апстрим tweb 2.3 (686), `aa74832e`.
- **Что и зачем.** Задача 107 (ADR 0071): большие файлы приходят по HTTPS с CDN сервера, где лежит только шифр; ключ, IV и хэши — по MTProto из дома. Апстрим `cdn_supported` не ставит никогда (`src/lib/appManagers/apiFileManager.ts:480-492`) и `params` в `initConnection` не шлёт (`src/lib/mtproto/networker.ts:429-440`), поэтому признак клиента — `pluma_cdn` = jsonNumber 1 в `params`, а флаг ставит только правка.
- **Где** (`CDN_HTTPS_EDITS`, `cdn_https()` в `ci/patch.py`, после `call_colors`):
  - новый `src/lib/appManagers/cdnHttps.ts` (`CDN_HTTPS_TS`): состояние на файл (ключ — `inputDocumentFileLocation`/`inputPhotoFileLocation` с `id` и `thumb_size`), разбор `file_token` `PLH1` ‖ id[32] ‖ exp u32 BE ‖ URL (UTF-8 строго, только `https://`, без `userinfo` и `#`), `CryptoKey` AES-CTR, счётчик в байтах 12–15 IV = `offset/16`, `length: 128`; блоки 128 КБ, выровненные по 128 КБ, один `Range`-запрос на непрерывный ряд недостающих блоков, общий для частей, которые их ждут; LRU 8 расшифрованных блоков на файл, до 16 файлов, простой файла 5 минут — сброс. SHA-256 каждого блока (`subtle.digest`) против хэша дома и `limit` до выдачи байтов; нет хэша — `upload.getCdnFileHashes(file_token, offset)` на DC файла, по одному запросу за раз. `fetch`: `cache: 'no-store'`, `credentials: 'omit'`, `referrerPolicy: 'no-referrer'`, `redirect: 'manual'`, `AbortController`; принимается только 206 с `Content-Range` ровно `bytes a-b/size` и телом `b−a+1` (`Content-Length`, если виден, — тоже). Тишина 10 с (и до заголовков), весь запрос 30 с; сеть, тишина, 5xx — один повтор через 300–800 мс. 403/410 — новый URL (`getFile` с `cdn_supported`), не больше 3 раз на файл; одновременные 403 частей по одному URL — одно обновление (первая часть просит новый URL, остальные берут его), 403 по уже заменённому URL не считается. Любая другая ошибка — откат: файл 1 час без `cdn_supported` (столько же сервер избегает выдачу после сигнала отката), загруженное остаётся у загрузки, ошибка наверх не уходит. Перерыв: 3 транспортных отказа подряд, по одному на файл, — 10 минут без `cdn_supported` во всём воркере. Отмена — опрос `checkCancel` каждые 200 мс; общий запрос прерывается, когда его не ждёт ни одна часть. В логах — хост, статус или причина, смещение;
  - `apiFileManager.ts`: импорт, поле `cdnHttps`; `requestFilePart` принимает `size` и зовёт `cdnHttps.requestFilePart` внутри `invokeApiWithReference` (ссылки на файл, очередь `downloadRequest` `:495-502` и `floodMaxTimeout` — как в апстриме); `download()` передаёт `size`. Тип ответа `MyUploadFile` (`:77`) не менялся: наверх приходит только `upload.file`;
  - `appDocsManager.ts` (`requestDocPart`, путь Service Worker для стриминга `src/lib/serviceWorker/stream.ts:95-121`): `size: doc.size`;
  - `networker.ts:429-440`: `params: {jsonObject [pluma_cdn: jsonNumber 1]}` в `initConnection`. Бит `flags.1` сериализатор ставит сам: `storeBody` (`src/lib/mtproto/tl_utils.ts:361-405`) поднимает бит необязательного поля, если значение не `undefined` (для `true` — если истинно, так же для `cdn_supported`); на это опирается `expect`.
- **Dev-сборка.** Цель `dev` (`ci/configure.sh` без переменных сервера) подставляет в `DEV_HTTP_HOST` хост URL сервера (`localhost`): тогда принимается и `http://` к этому хосту, и только к нему. Сборка `server` этого разрешения не содержит (`verify` — отдельной ошибкой).
- **CSP.** Блок `{$PLUMA_WEB_DOMAIN}` в `teamgramd/deploy/web/Caddyfile` CSP не ставит; политика страницы (`index.html:9`) ограничивает только картинки, медиа, шрифты, стили, формы, объекты и `base-uri` — `connect-src` нет, `fetch` к `https://<префикс>.gcorecdn.com` разрешён. Правка не нужна; `expect` на строку политики и проверка в `verify` роняют сборку, если апстрим добавит `connect-src` или `default-src`.
- **Требование к CDN (CORS).** Воркер берёт URL с другого источника: ответ нужен с `Access-Control-Allow-Origin` (`*` годится: `credentials: 'omit'`) и `Access-Control-Expose-Headers: Content-Range` — без второго браузер прячет `Content-Range`, и каждая часть уходит в откат. Что `Range` вида `bytes=a-b` проходит без предварительного `OPTIONS` (безопасный заголовок стандарта Fetch) — по памяти, не проверено.
- **Апстрим без правки.** `upload.getCdnFile`, `upload.reuploadCdnFile`, `help.getCdnConfig` клиент не шлёт (`verify` проверяет, что их нет нигде, кроме схемы). Статистики трафика загрузок в tweb нет (`networkStats` закомментирован), п. 12 контракта неприменим. `Accept-Encoding` и `User-Agent` браузер ставить не даёт: тело, которое не совпадает с диапазоном байт в байт, отвергается по длине и хэшу.
- **Как проверяется.** `verify_cdn_https`: файл ровно `CDN_HTTPS_TS` (для `dev` — с хостом), в сборке `server` нет хоста dev; каждая правка ровно раз, прежнего текста нет; `cdn_supported` только в `apiFileManager.ts` (один раз), методов CDN-датацентра в коде нет; `pluma_cdn` в `networker.ts` один раз; ни один вызов `log(...)` в `cdnHttps.ts` не называет URL, токен, ключ, IV или байты; Service Worker не маршрутизирует `/o/`; политика страницы без `connect-src`/`default-src`. Тесты: `test_cdn_https`, `test_cdn_https_of_a_development_build`, `test_cdn_https_is_verified`, `test_cdn_https_logs_no_secret`, `test_cdn_https_file_is_new`, `DAMAGE` (каждая правка, сериализатор, поля схемы, маршрут Service Worker, политика страницы и `connect-src` в ней). Полный `patch.py` на копиях апстрима `aa74832e` (`server` и `dev`) — проходит; `tsc --noEmit` пропатченной копии — ошибок в изменённых файлах нет; `python3 -I ci/patch_test.py` со `./upstream`: 61 тест, OK; после правки счёта обновлений и `expect` на `pFlags` сериализатора — снова OK.
- **Не проверено.** Сборка Vite и браузер против стенда с фальшивым CDN (часть D задачи 107). CORS Gcore: отдаёт ли он `Access-Control-Allow-Origin` и `Access-Control-Expose-Headers` (своей опцией или заголовками источника), и шлют ли браузеры `Range` без предварительного `OPTIONS` (если нет — Gcore должен отвечать на `OPTIONS` с `Access-Control-Allow-Headers: Range`). Для dev-стенда `fakecdn` должен быть виден браузеру как `http://localhost:<порт>`: адрес `http://fakecdn:8080` из сети Docker браузер на хосте не разрешит, и такой редирект уйдёт в откат.

### W-086. Край сервера: страница, открытая с хоста края, ходит через него (задача 109)
- **Статус.** Ветка `task/109-web-edge` pluma-web поверх `origin/main` (`41e5c0b`), коммит `c9228b6`, не влито, не выпущено (2026-11-18). Апстрим tweb 2.3 (686), `aa74832e`.
- **Что и зачем.** Задача 109 (ADR 0072, контракт клиентов п. 1 и 7): Web K доступен и с хостов краёв — CDN Gcore `<префикс2>.gcorecdn.com` и российский узел `ru.pluma.chat`, — которые несут и сайт, и `/apiws` шлюза. Страница, открытая с хоста края, должна ходить в MTProto через тот же край: прямой адрес сервера там, где край нужен, может быть закрыт. Web K не перебирает адреса: выбор — только по хосту страницы.
- **Где** (`server_ws_url_body(c)` в `ci/patch.py`, тело правки W-001 в `src/lib/mtproto/dcConfigurator.ts`). С непустым списком краёв после `assertValidDcId(_dcId)` добавлено `switch(location.host) { case '<хост края>': return 'wss://<хост края>/apiws'; … }`, затем, как раньше, `return '<URL сервера>'`. Литералы — готовые URL из списка, не `wss://${location.host}`: так `verify` и `check_bundle` сверяют их точно. `location` в воркере MTProto — адрес скрипта воркера того же источника, что страница; апстрим читает его там же (`src/config/app.ts:28`, `location.hostname`). Пустой список — тело байт в байт как до правки (проверено диффом пропатченных копий апстрима старым и новым `patch.py`).
- **Хост сервера.** Бриф (контракт п. 7) говорит «хост `PLUMA_SERVER_URL` или края → `wss://<location.host>/apiws`». Для хоста сервера правка возвращает сам `PLUMA_SERVER_URL`: при `wss://<хост>/apiws` это одно и то же, а при другом пути или порте сервера правильный адрес — его собственный. Хост края, совпадающий с хостом сервера, — ошибка конфигурации.
- **Конфигурация.** `--edge-ws-urls` (`ci/configure.sh` ← `EDGE_WS_URLS` ← `vars.PLUMA_EDGE_WS_URLS` в `.github/workflows/web.yml`; для `dev` — `PLUMA_EDGE_WS_URLS=` в `config/dev/server.env`). `parse_edge_ws_urls`: через запятую, пробелы вокруг допускаются, от 0 до 4; каждый ровно `wss://<имя>/apiws` (без порта: край на 443 по контракту, и `location.host` страницы с 443 порта не содержит), хост — доменное имя с точкой (не IPv4/IPv6, не `localhost`), метки как в `parse_server_url`, хост переводится в нижний регистр; не домены Telegram (`telegram.org`, `telegram.me`, `telegram.dog`, `t.me`, `telegra.ph`, `telesco.pe`, `tg.dev` и их поддомены, плюс `telegram_traces`); без повторов. Список пишется в `.pluma-patch.json` (`edge_ws_urls`) и печатается в строке `patch: …, edges …`. README pluma-web: строка переменной в «Configuration».
- **CSP.** Правки нет. Для сайта Web K политика задаётся только `index.html:9` апстрима (без `connect-src` и `default-src`); блок `{$PLUMA_WEB_DOMAIN}` Caddyfile сервера CSP не ставит (`connect-src 'self'` в Caddyfile — у блока лендинга `{$PLUMA_SITE_DOMAINS}`, не у Web K). Значит `wss://<свой хост>/apiws`, `https://r1.pluma.chat` и `https://<префикс>.gcorecdn.com` (файлы W-085) разрешены. Появление `connect-src`/`default-src` в политике страницы ловит проверка W-085 (`verify_cdn_https`). Если источник края (`edge-origin.caddy`, `ru-edge.caddy`, часть 2) добавит заголовок CSP, в нём нужны свой хост (`'self'`), `https://r1.pluma.chat` и хост файлов Gcore. В Chrome, Firefox, Safari не проверено (нужна сборка и края).
- **Как проверяется.** `verify_server_ws_url`: литералы `wss?://` в `dcConfigurator.ts` — ровно URL сервера и краёв, по одному разу, без шаблонных; функция кончается `return '<URL сервера>';` (край не может стать адресом по умолчанию); `switch(location.host)` есть ровно при непустом списке; каждый край выбирается своим хостом (`case '<хост>': return '<URL>';`). `check_bundle`: множество `wss?://…` в JS бандла равно `{server_url} ∪ edge_ws_urls`. Тесты: `EdgeUrlsTest` (разбор и отказы: не `wss://`, порт, не `/apiws`, IP, `localhost`, домены Telegram, хост сервера, повтор, пустой элемент, пять адресов), `ConfigTest` (запись, dev пуст), `UpstreamTest.test_edges` (без краёв — прежнее тело; два края; dev с краем), `test_edges_are_verified` (порча результата: край потерян, край выбран чужим хостом, край по умолчанию, край вместо сервера в последнем `return`, `ws://` у края, шаблонный `wss://${location.host}`, `location.hostname`; сборка с другим списком), `test_edges_damage` (каждый `DAMAGE` `dcConfigurator.ts` роняет и сборку с краями), `BundleTest.test_edges`. Полный `patch.py` на копиях апстрима `aa74832e`: `server` с двумя краями и `dev` без краёв — проходит; IP-край — отказ; без краёв результат совпадает с результатом `patch.py` из `origin/main` во всём, кроме записи `.pluma-patch.json` (новое поле `edge_ws_urls`). `python3 -I ci/patch_test.py` со `./upstream`: 71 тест, OK; `BundleTest.test_edges` со старым `check_bundle.py` падает. `shellcheck -x ci/*.sh` — чисто.
- **Не проверено.** Сборка Vite и браузер: вход и сообщения через край (проверки владельца 1 и 9 задачи 109), работа из Shared Worker и Service Worker в Chrome, Firefox, Safari. Состояние Web K (вход, кэш) у каждого хоста своё — решение к подтверждению 3 задачи 109.

### W-087. Выбор пути к серверу по пробе шлюза в воркере MTProto (задача 113, часть 7, ADR 0073)
- **Статус.** Ветка `task/113-web-paths` pluma-web от `origin/main` (`c9b2cf2`, в нём W-086), коммиты `c1323fa` (проверки патча на Node.js из `upstream.env`), `2f775ff` (правка), ``b9a5112`` (отказ шлюза — пауза на `failed_ttl_s`); не влито, не выпущено (2026-11-18). Апстрим tweb `aa74832e`. Только вместе с W-086 (сборка с краями).
- **Что и зачем.** W-086 выбирал URL WebSocket по хосту страницы раз и навсегда, а Web K не переключается вовсе (`networker.ts:121-142`, `:728-769`): страница, открытая с пути, который пропускает первые ~16 КБ и замолкает, висела. Теперь воркер пробует пути сборки (`PLUMA_SERVER_URL` и края) пробой шлюза (бриф 113, «Контракт пробы») и переводит все соединения на лучший; сама страница остаётся на своём хосте.
  - Проба — на своём соединении тем же классом WebSocket, что выбирает транспорт tweb (`Socket` или `SocketProxied` в Safari), obfuscated2 + abridged: `req_pq_multi` → `resPQ` → `pluma.probe` → `pluma.probeData`.
  - Гонка: текущий путь и лучший из памяти (без памяти — текущий и первая группа `pluma_edge.order`) сразу, остальные — через `race_stagger_ms` или сразу, если первая группа выбыла; текущий путь остаётся, если прошёл в пределах `race_stagger_ms` от победителя. Выбыли все — сеть: в память ничего, повтор 2 с с удвоением до 5 мин.
  - Замер: через 5 с после гонки (если страна не мерилась `rank_min_interval_s`), затем раз в `reprobe_s` или через `confirm_s` после первого выигрыша. Прямой и текущий путь всегда, прочие края — если страна ставит края первыми или прямой хуже `edge_probe_if_direct_ms`. Оценка `rtt + 256 КиБ / скорость`, ×2 при 2 неудачах из 4; гистерезис брифа; не во время передачи файла (до 2 мин); провал текущего — сразу.
  - Память — `localStorage` `pluma_paths` по стране (отпечатка сети в браузере нет), до 16 сетей, 7 дней.
  - Поводы: запуск воркера (и один `help.getAppConfig(true)` на аккаунт; сервер пускает его без авторизации, `app/interface/session/internal/sess/check_api_request_type.go:107-112`), «подозрение» (`ping_delay_disconnect` без ответа `suspect_ms`, не чаще раза в минуту), `online` и ссылка переподключения (не чаще раза в 2 мин), новая страна в `pluma_probe`.
  - Закрытие сразу после `resPQ` или ошибка транспорта в 4 байта — «не поддерживается»: пробы отдыхают до app config с новым хэшем или `failed_ttl_s`, что раньше, затем снова гонка (шлюз так же закрывает пробу, отказанную по пределам).
- **Где** (апстрим `aa74832e`). Новые `src/lib/mtproto/pathChoice.ts` (чистые правила, без импортов) и `pathSelector.ts` (пробы, таймеры, хранилище, переключение). `dcConfigurator.ts`: `PLUMA_SERVER_PATH`, `PLUMA_EDGE_PATHS` перед :52, тело `constructTelegramWebSocketUrl` (:52-63) — `plumaPaths.url(...)` (вместо `switch(location.host)` W-086). `apiManager.ts`: в `after()` перед :124 — переключатель через `changeUrl` у всех транспортов и `chosenServers.websocket` (образец `premium_toggle`, :124-141). `apiManagerMethods.ts`: `applyAppConfig` (:329-330) → `plumaPaths.setAppConfig`. `networker.ts`: таймер `suspect_ms` в `sendPingDelayDisconnect` (:709, после :743), сброс в `onResolved` и `onTimeout` (:757). `networkerFactory.ts`: `forceReconnectTimeout` (:161) → `plumaPaths.networkChanged()`.
- **Апстрим без правки.** Транспорты, обфускация, `changeUrl` (`tcpObfuscated.ts:238-245`), выбор класса WebSocket (`dcConfigurator.ts:95-99`); `patch.py` проверяет, что эти места на месте.
- **Как проверяется.** `verify_paths`: оба новых файла равны строкам `patch.py`, каждая правка ровно раз и старый текст убран, каждый вызов `plumaPaths.*` ровно раз в своём файле, журнал селектора не называет байты пробы. `ci/path_choice_test.mjs` (Node.js из `upstream.env`): кодек по векторам контракта, чтение abridged, исходы, оценка, гистерезис, разбор `pluma_probe` и `pluma_edge`.
- **Проверено** (2026-11-18, Mac): `python3 -I ci/patch_test.py` со `./upstream` — 77 тестов, OK (после `b9a5112`); селектор после правки проверен `tsc --noEmit` на синтаксис. Сборка Vite и браузер против шлюза с пробой — нет.
- **Не проверено.** Сборка и браузер; `changeUrl` у клиентского (не файлового) соединения без сбоев; несколько аккаунтов в одном воркере.
- **Решения к подтверждению.** Ключ памяти — только страна; пауза после «не поддерживается» — `failed_ttl_s`.

### W-088. Звонки и последние места палитры Telegram (задача 118)
- **Статус.** Ветка `task/118-web-colors-l10n` pluma-web от `origin/main` (`9899991`), коммит `efe1426`; не влито, не выпущено (2026-11-21). Апстрим tweb `aa74832e`.
- **Что и зачем.** Жалоба владельца 2026-11-21 на цвета Telegram в меню звонка. Синих Telegram в UI звонков Web K не осталось (`CALL_COLOR_EDITS`, окна звонков с классом `night` берут ночную тему Pluma), но оставались тёмные серые Telegram:
  - фон панели группового звонка `--gc-background-color: #181818` (`scss/base.scss:285`) → `#0C0E0C` (ночной `background-color`): секция участников (`--surface-color` #131513) была темнее панели, контраст перевёрнут относительно Telegram;
  - вторичный текст `--gc-secondary-text-color: #aaaaaa` (:299) → `#9AA29A` (он же цвет lottie `secondary`);
  - плитка без видео `--gc-tile-background: #2c2c2e` (:305) → `#232623` (ночной `message-background-color`) — на подтверждение владельца, точного аналога в палитре нет.
  - вне звонков: ссылки в тостах (`base.scss:857` #60a5e9) и в подписях просмотрщика (`mediaViewer.scss:155`) → `#9DBB9F`; значок функций историй (`featureDetailsIconSticker.module.scss:28`) → переменные кольца историй W-033; «Все» в аудитории истории (`base.scss:2029` #50ABFF/#007AFF) → `#7FA082/#5B7A5E` (синяя идентичность `IDENTITY_COLORS`, как W-039); «Отменить» платного сообщения (`_reactions.scss:67`) и подсказка цены (`priceChangedTooltip.module.scss:26-28`) → `#9DBB9F`; рамка поиска светлой темы (`base.scss:256` #dfe1e5) → `#dfe2df`.
- **Где.** `ci/patch.py`: `_NIGHT` (:3802), `CALL_COLOR_EDITS` (:3824), `TELEGRAM_CALL_COLORS_SHARED` (+`181818`, `aaaaaa`, `2c2c2e`); `PALETTE_EDITS` (:7055), `palette` (:7098), `verify_palette` (:7103).
- **Апстрим без правки.** `_markup.scss:115` (вставки diff) — только из ИИ-редактора, убранного W-073; значок RTMP, таблицы подарков, кошелёк, экраны распродаж Premium, песочницы виджетов, пользовательские пресеты и идентичности, Lottie — недостижимы или оставлены решениями W-038, W-039, W-068, W-072.
- **Как проверяется.** `verify_call_colors` отвергает `181818`, `aaaaaa`, `2c2c2e` в файлах UI звонков и строках `--gc-*`; `verify_palette` — правки на месте и ни одного из 60a5e9, 8edeff, 50abff, 34c76f, 3da1fd, `rgb(142, 222, 255` во всех исходниках.
- **Проверено / не проверено.** См. W-090.

### W-089. Неподдерживаемое сообщение или видео ведёт на сайт Pluma (задача 118)
- **Статус.** Та же ветка, коммит `81004f6`; не влито, не выпущено (2026-11-21).
- **Что и зачем.** «Try getdesktop.telegram.org» и «telegram.org/dl» в `Message.Unsupported.Desktop/Mobile` (`lang.ts:496-497`) и `Video.Unsupported.Desktop/Mobile` (:623-624) отправляли к приложениям Telegram. Теперь `TELEGRAM_SITE_EDITS` (:1687) ведут на `https://pluma.chat/`, где приложения Pluma (как Android `telegram.org/dl` → `pluma.chat/`, и `clientLinks` сервера); правки идут до rebrand, «Telegram Web» становится «Pluma Web». Пакет сервера переписывает те же четыре ключа webk во всех языках (`appLinks` в `pkg/langpack/rebrand.go`, задача 118). `SITE_KEEP` для `lang.ts`: 23 → 17.
- **Проверено / не проверено.** См. W-090.

### W-090. Английский на экранах — строки пакета (задача 118)
- **Статус.** Та же ветка, коммиты `f0c281f` и `1948f0e` (ключ `Pluma.Scheduled.SendNow.Many` — простая строка, после сверки с сервером); не влито, не выпущено (2026-11-21).
- **Что и зачем.** Тексты, которые апстрим пишет по-английски на любом языке:
  - подтверждение «Отправить сейчас» отложенного сообщения (`popups/sendNow.ts:6-7`; вызовы `chat/contextMenu.ts:2428`, `chat/selection.ts:1293`): заголовок — ключ апстрима `MessageScheduleSend` («Send Now»), вопрос — новые `Pluma.Scheduled.SendNow.One` («Send message now?») и `Pluma.Scheduled.SendNow.Many` («Send %d messages now?»). Свои строки сервер отдаёт только простыми (`own.json`), поэтому `Many` — простая строка, а не множественная: она нужна только для двух сообщений и больше; в языках, где у 2+ несколько форм, перевод даёт число в скобках;
  - подсказка полноэкранной кнопки плеера (`lib/mediaPlayer/index.ts:712,715`) → `Call.Fullscreen.Enter/Exit`; вкладка каталога мини-приложений (`components/browser.tsx:1001`) → `MiniApps.OpenApp`; вкладка Instant View без заголовка (:1210) → новый `Pluma.InstantView`; подсказка акцента по умолчанию (`generalSettings.tsx:244`) → `CallSettings.DeviceDefault`;
  - новая группа с местом (`newGroup.tsx:76,85,87`): адрес на языке приложения вместо `accept-language=en`, ошибки → новый `Pluma.Location.PermissionDenied` и ключ апстрима `Error.AnError`.
  Новые ключи — английский в `lang.ts` (`PLUMA_STRINGS`), переводы — пакет сервера (`own.json`, 42 языка, `patchkeys.json`).
- **Где.** `ci/patch.py`: `STRING_EDITS` (:7123), `STRING_RELIES_ON`, `PLUMA_STRINGS` (:7179), `strings` (:7198), `verify_strings` (:7207).
- **Апстрим без правки.** `TOPIC_TITLE_DEFAULT` «New Chat» (`appMessagesManager.ts:138,5055`) и «Saved Messages» в поисковом индексе (`appUsersManager.ts:557`) — в общем воркере, где нет пакета языка (апстрим сам закомментировал I18n в :556); нужна передача строки из UI, отложено. Подписи «богатых» сообщений слоя 233 (`lib/richMessage.ts:257-307`, `richBlockSerialization.ts:26`, `math.ts`, `parseMarkdownToPage.ts:571`, `instantView.tsx:1180`) — целый английский набор, часть общая с воркером; отложено.
- **Как проверяется.** `verify_strings`: правки на месте, ключи апстрима с прежним английским (`STRING_RELIES_ON`), старых английских литералов на этих экранах нет (`_ENGLISH_LEFT`); тест `test_strings`.
- **Проверено** (2026-11-21, Mac): `python3 -I ci/patch_test.py` с `./upstream` — 79 тестов, OK (после `1948f0e`). Сборка Vite и браузер — нет.
- **Не проверено.** Вид в браузере: панель группового звонка, тосты, «Отправить сейчас» на русском.

### W-091. Градиент Premium в палитре Pluma (задача 118, решение владельца 2026-11-21)
- **Статус.** Ветка `task/118b-web-owner-decisions` pluma-web от `origin/main` (`ad2de78`), коммиты `5e9fed1`, `3522e2e` и `dcfbbf6` (направление по тону, как у остальных клиентов — сверка при интеграции); не влито, не выпущено (2026-11-21). Апстрим tweb `aa74832e`.
- **Что и зачем.** Premium у всех (ADR 0041), но его экраны остаются: окно Premium со списками функций, полосы удвоенных лимитов, окна лимитов, звезда в шапке. Градиент Pluma — `PREMIUM_GRADIENT = #7FA082, #5B7A5E, #4F6E52` вместо синего, фиолетового и розового Telegram (мягкий шалфей, акцент, тёмный шалфей; как `premiumButtonBg1..3` Desktop; холодное мягкое, тёплое глубокое — как на всех клиентах). Все три цвета уже есть в таблицах палитры `ci/patch.py`.
  - `scss/base.scss:214` `--premium-gradient` и `:281` `--premium-color` (`#9275ff` → `#5B7A5E`); их читают шапка окна, значок строки Premium (`rowIconBackground.ts:172-173`), значки звёзд и бустов (`_premium.scss:296`, `_stars.scss:148,290`, `_rightSidebar.scss:561`, `_selector.scss:408`, `_boost.scss:40,97`).
  - Точка карусели `_premium.scss:552` (`#8F77FF`) → `var(--premium-color)`.
  - Полосы и подсказки лимитов `_limitLine.scss:71,140,190`, `limitLineTsx.module.scss:10`; окно лимита аккаунтов `_accountsLimit.scss:78` и его «пин» `public/assets/img/accounts-limit-pin-shape.svg:5-7`; кнопка подарка `_giftPremium.scss:43`.
  - Списки окна Premium (`components/premium/featuresConfig.ts`): значки функций (`PREMIUM_FEATURES_COLORS`, 17, от оранжевого к зелёному → от тёмного шалфея к мягкому), функции историй (`iconColor`, 7) и удвоенные лимиты (`backgroundColor`, 10) — от синего к оранжевому → от мягкого к тёмному. Шаги `premium_shades(n)` равны по расстоянию цветов.
  - Звезда `premium-star.png`/`@2x` (`promoSlide.tsx:159`) — звезда апстрима в градиенте Pluma с тем же углом и стопами: `brand/render.sh` (Lab: светлота градиента с наложением светлоты звезды; форма и искры по альфе), подмена как у значков (`ICONS`), проверка `check_bundle`.
- **Где.** `ci/patch.py`: `ICONS` (:551-552), `PREMIUM_GRADIENT` (:7132), `premium_shades` (:7139), `PREMIUM_EDITS` (:7219), `PREMIUM_FEATURE_LISTS` (:7233), `premium_gradient` (:7251), `verify_premium_gradient` (:7260); `brand/src/premium-gradient.svg`, `brand/src/telegram-premium-star*.png`, `brand/render.sh`, `brand/web/assets/img/premium-star*.png`.
- **Апстрим без правки.** Бейдж прямого эфира в плеере `_ckin.scss:526` (фиолетовый и розовый) — не экран Premium, RTMP недостижим (аудит 118); `premiumboostsstar*.png` — окно бустов через подарки, бусты убраны (W-069); золото Telegram Stars (`index.html:72-83`); анимированного градиента Premium в Web K нет, промо-видео приходят с сервера (`help.getPremiumPromo`).
- **Как проверяется.** `verify_premium_gradient`: правки на месте; цвета списков равны `premium_shades` в своём направлении; ни одного из `6b93ff`, `6c93ff`, `df69d1`, `9275ff`, `8f77ff` во всех исходниках и в SVG пина; `976fff`, `e46ace` — только одна пара в `_ckin.scss`. Тесты `PremiumGradientTest` (цвета из палитры, стопы SVG звезды, шаги оттенков) и `UpstreamTest.test_premium_gradient`; повреждение каждой правки в `DAMAGE` останавливает патч.
- **Проверено** (2026-11-21, Mac): звезда просмотрена на светлом и тёмном фоне; `ci/patch_test.py` — 83 теста OK после `dcfbbf6`. **Не проверено:** сборка Vite и вид в браузере (окно Premium, полосы лимитов, окно лимита аккаунтов в обеих темах).

### W-092. «@all» в группах: право, строка подсказки, ошибка (задача 119, ADR 0076)
- **Статус.** Ветка `task/119-web-mention-all` pluma-web от `origin/main` (`ea63b03`), коммит `50efb08`; не влито, не выпущено (2026-11-22). Апстрим tweb `aa74832e`.
- **Что и зачем.** Сервер упоминает всех участников группы за `@all` и хранит запрет в `chatBannedRights` (ADR 0076). Клиенту нужно то, чего у Telegram нет:
  - **Схема.** `chatBannedRights`: `mention_all_known:flags.30?true` и `mention_all:flags.31?true` после `manage_linked_peers` (`lib/mtproto/schema.ts:22`, тип `layer.d.ts:10105`). Бит 31 сериализатор пишет как `1 << 31` в `Int32Array`, разбор проверяет `flags & (1 << 31)` — оба работают со знаковым числом (`tl_utils.ts:374, 404, 763`).
  - **Маркер.** Ставится в одном месте — `storeObject` перед `storeBody` (`tl_utils.ts:355`): каждый исходящий `chatBannedRights` (права по умолчанию, исключение участника, его снятие, исключение из группы, массовое удаление) несёт бит 30. Иначе снятое исключение (`clearChannelParticipantBannedRights`, пустые права) оставило бы запрет @all. Экраны маркер не ставят: иначе сравнение «что изменилось» (`appChatsManager.ts:448-453`) видело бы его как право.
  - **Право.** `hasRights` (`appManagers/utils/chats/hasRights.ts:196`): случай `mention_all` — только группы (не канал, не монофорум, не community); админ может, участник — если нет ни запрета группы, ни своего (складываются, как у `edit_rank`, там же :182-186); создатель — общей веткой в начале.
  - **«Разрешения».** Строка «Упоминание всех (@all)» после «Закрепление сообщений» (`groupPermissions/sharedPermissions.ts:82`) — в правах по умолчанию группы и супергруппы и в исключениях участника (тот же список полей); `takeOut()` (:135-165) собирает бит из неё. Счётчик «N/M» на экране группы (`editChat.tsx:57`), подпись исключения «нет @all» в списке исключений (`groupPermissions.tsx:270-281`, ключ `Pluma.MentionAll.Exception`), строка в разнице прав журнала действий (`adminRecentActions/participantRightsMap.ts:26`).
  - **Подсказка.** `chat/mentionsHelper.ts:13-22, 66-70`: первой строкой «Упомянуть всех» с аватаром группы и `@all`, пока запрос — начало `@all` в любом регистре. Только обычная группа или мегагруппа (не канал, не монофорум), если `hasRights(chat, 'mention_all')`, в супергруппе — не больше `pluma_mention_all_max_members` участников (без ключа в app config строки нет: сервер без @all его не шлёт). Не в комментариях поста: ни в треде копии поста, ни в ответе на неё (копию поста tweb узнаёт по `fwd_from.channel_post` и `saved_from_msg_id`, `chat/contextMenu.ts:2337`; сервер — `inComments` в `channel_send.go`). Выбор вставляет `@all ` без сущности (`input.ts:4422` `insertAtCaret`), а не пользователя.
  - **Нажатие на @all.** Сущность Mention над `@all` рисуется ссылкой без адреса (`richTextProcessor/wrapRichText.ts:803`): цвет упоминания, нажатие ничего не делает (раньше — `t.me/all`).
  - **Ошибка.** `CHAT_SEND_MENTION_ALL_FORBIDDEN` — тост `Pluma.MentionAll.Forbidden` на ошибку отправки (`appImManager.ts:598`, событие `message_error`) и правки (`chat/input.ts:6016`, вместо `Error.AnError`); тип ошибки — в `global.d.ts:191`. Своего разбора `CHAT_SEND_*_FORBIDDEN` в tweb нет (поиск по `src`), сообщение остаётся с пометкой ошибки, как любая неудачная отправка.
  - **Строки.** `Pluma.MentionAll.Title`, `.Right`, `.Exception`, `.Forbidden` — английский в `lang.ts` после `UserRestrictionsPinMessages` (:2308), переводы — пакет сервера (`own.json` webk, 42 языка; `patchkeys.json`).
- **Где.** `ci/patch.py`: раздел «"@all" in groups» (:7392), `MENTION_ALL_EDITS` (:7487), `MENTION_ALL_RELIES_ON` (:7594), `MENTION_ALL_STRINGS` (:7614), `mention_all` (:7622), `verify_mention_all` (:7634); вызовы — конец `patch()` и `verify()`. `ci/mention_all_test.mjs`.
- **Как проверяется.** `verify_mention_all`: каждая правка на месте один раз и текста апстрима нет; оба поля в схеме и типе; `mention_all_known` нигде, кроме сериализатора, схемы, типа и журнала действий; случай `mention_all` в `hasRights` до последнего `return true`; строка @all первая и не выбирает пользователя; ключи с английским. Тесты `UpstreamTest.test_mention_all` (результат и отказ проверки на семи поломках) и `test_mention_all_rights` (правило `hasRights` в Node.js на пропатченном файле: по умолчанию все, «только админы», админ и создатель, запрет участнику, экран «Разрешения», не группы; поломка правила роняет тест); повреждение каждой правки и опоры в `DAMAGE` останавливает патч.
- **Проверено** (2026-11-22, Mac): `python3 -I ci/patch_test.py` с `./upstream` — 85 тестов OK (до правки 83 OK); `pnpm run typecheck` пропатченного апстрима — без ошибок (первый прогон нашёл `participantRightsMap.ts`, правка добавлена).
- **Не проверено.** Сборка Vite и вид в браузере: строка подсказки, переключатель, тост; круг с сервером (бит 31 и маркер в запросе, ошибка) — сервер задачи 119 ещё не собран. Предупреждения до отправки нет: в tweb нет места, где текст поля разбирается перед отправкой без правки `sendMessage`; запрещённый участник видит тост после отказа сервера.
- **После проверки кода (2026-12-04):** ответ на комментарий поста строку не предлагает; сообщение, начатое с `@all `, не ищет инлайн-бота.
