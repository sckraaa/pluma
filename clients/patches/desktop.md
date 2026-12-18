# Реестр правок Desktop-клиента (pluma-desktop)

Всё, что Pluma меняет в Telegram Desktop: правки исходников апстрима, ресурсы, сборка, подпись, CI. Назначение: при обновлении апстрима сразу видеть, какие места апстрима мы трогаем, на что опирается каждая правка и что сломается, если апстрим их сдвинет.

Состояние реестра: обновление до tdesktop 7.4.1 (layer 233, система обновлений v2) — ветка `task/074-upstream`, коммиты `9af2f24`, `fb65af9`, `d581567` (2026-11-09): записи D-017, D-018, D-019, D-049 и правки D-030, D-079, D-082 после сверки поведения — `a13dd57`, `9053859`, `5dcc340`; записи D-013, D-014, D-030, D-042, D-053, D-055, D-057, D-060, D-070, D-074…D-079, D-082 обновлены, новые — D-086…D-090. До этого: ветка `main` репозитория `sckraaa/pluma-desktop`, коммит `ff05bde` (2026-10-31); в истории 41 коммит, все от Alexandr Skraglenko. Ветка `origin/task/020-parity-fixes` указывает на тот же коммит. Тесты на этом коммите: 65, все проходят (`python3 -I -m unittest discover -s ci -p '*_test.py'` на разреженной выгрузке закреплённого апстрима, 2026-11-03). Ветка `task/053-saved-tags` (задача 053, ещё не в `main`): D-073, тестов 66, все проходят (2026-11-04).

## Общее

**Репозиторий.** `github.com/sckraaa/pluma-desktop`. Кода апстрима в нём нет: CI скачивает закреплённый релиз, правит его скриптом и собирает. Состав: `ci/patch.py` (патч и итоговая проверка), `ci/patch_test.py`, `ci/sign_test.py`, `ci/budget_test.py` (тесты), `ci/*.sh` (выгрузка, сборка, упаковка, подпись, шифрование, кэш), `brand/` (иконки, палитры, таблица строк), `config/app.env` (идентичность), `config/dev/` (dev-сервер и его публичный ключ), `upstream.env` (закрепление апстрима и тулчейна), `.github/workflows/desktop.yml` и `staple-macos.yml`.

**Закреплённый апстрим** (`upstream.env`):
- `UPSTREAM_REPO=https://github.com/telegramdesktop/tdesktop.git`, тег `v7.4.1`, коммит `157f5cfc85e2dd1fa67f129a5e31a81db5ddeb19` (дата 2026-11-06), `UPSTREAM_VERSION=7.4.1`, `UPSTREAM_LAYER=233`.
- Тулчейн тега: `QT_VERSION=6.11.2` (из `Telegram/build/qt_version.py`), `WINDOWS_SDK=10.0.26100.0` и `MSVC_TOOLSET=14.44` (из `docs/building-win.md`), `XCODE_VERSION=26.6` (Xcode по умолчанию образа `macos-26` на момент закрепления), `CCACHE_VERSION=4.13.6` (из `.github/workflows/linux.yml`), `BUILDKIT_IMAGE=moby/buildkit:v0.33.1@sha256:cec9f139…`.

**Как применяется патч.**
- Точка входа: `ci/configure.sh dev|server` → `python3 -I ci/patch.py --source <checkout> --upstream upstream.env --app config/app.env --server-ipv4 … --server-port … [--server-ipv6 …] --rsa-public-key <PEM>`.
- `dev` берёт `config/dev/server.env` (`127.0.0.1:10443`) и `config/dev/server_public.pem`; `server` — переменные `SERVER_IPV4`, `SERVER_PORT`, `SERVER_IPV6`, `RSA_PUBLIC_KEY` (в CI — переменные репозитория `PLUMA_SERVER_*`, `PLUMA_RSA_PUBLIC_KEY`).
- Порядок внутри `patch()`: `check_upstream()` → `BACKPORTS` + `BUILD_EDITS` → DC и ключи → запасные пути к Telegram → CMake (updater, crash reports) → Info.plist → идентичность → баннер дня рождения (`BIRTHDAY_BANNER`, `BIRTHDAY_GIFTS`, `TOP_BAR_WRAP`) → `rebrand()` → маркер `pluma-patch.txt`. Затем `verify()` (с `verify_brand()`).
- Виды правок в `ci/patch.py` (класс `Tree`):
  - `replace(rel, old, new, count=1)` — точная замена текста; текст обязан встретиться ровно `count` раз, иначе `PatchError`;
  - `sub(rel, pattern, repl, count=1)` — замена по регулярному выражению с тем же контролем числа совпадений;
  - `replace_body(rel, head, tail, body, must_contain)` — замена тела между уникальным `head` и первым `tail` после него; в старом теле обязаны быть строки `must_contain`;
  - `replace_block(...)` — то же, но заменяется и сам `head`/`tail`;
  - запись файлов целиком (иконки, zip тем) — только если SHA-256 файла апстрима совпал с закреплённым;
  - `expect` / `expect_some` — только проверка наличия текста.
- Файлы читаются и пишутся байтами; CRLF в любом правленом файле останавливает патч (`lf_only`). `ci/fetch-upstream.sh` выгружает с `core.autocrlf=false`, `core.eol=lf`.
- Повторный патч того же дерева запрещён (есть `pluma-patch.txt` → ошибка).

**Как запускать тесты.**
```sh
ci/fetch-upstream.sh sparse                       # ./upstream: только файлы, которые читает патч (секунды)
python3 -I -m unittest discover -s ci -p '*_test.py' -v
ci/configure.sh dev                               # сам патч на разреженной выгрузке
ci/lint.sh                                        # shellcheck и actionlint
```
Без выгрузки `./upstream` на закреплённом коммите класс `UpstreamTest` пропускается (в CI — никогда: там `CI` задан и выгрузка делается первым шагом).

Тесты `ci/patch_test.py`:
- `KeyTest` — отпечатки ключей Telegram (`0xD09D1D85DE64FD85` прод, `0xB25898DF208D2603` тест) и dev-ключа, PEM туда-обратно, отказ от других форматов, ключ в C++-литерале;
- `ConfigTest` — `config/app.env`, dev-сервер, отказы (адрес Telegram, GUID Telegram, имя с «telegram», неверный `api_hash` и т. п.);
- `ScanTest` — поиск адресов Telegram, ключей в литералах, конструирования `SpecialConfigRequest`/`DomainResolver`;
- `TreeTest` — механика `replace`/`replace_body`/`replace_block`, сохранение окончаний строк;
- `BrandTest` — таблицы бренда (strings, палитры, IDENTITY_*), `recolor`, `identity`, `is_blue`, `resolve`, стабильность zip ночной темы, `code_telegram`;
- `UpstreamTest` (на закреплённом апстриме): `test_patch`, `test_brand`, `test_people_colours`, `test_people_colours_are_verified`, `test_people_colours_kept`, `test_verified_badge`, `test_birthday_banner`, `test_changed_binary_files`, `test_build_edits_stay_in_their_platform`, `test_dev_server`, `test_patched_tree_is_refused`, `test_damage`.
- `test_damage` — главный страж обновлений: таблица `DAMAGE` (82 порчи; 90 с D-073) ломает каждое правленое или проверяемое место апстрима и требует, чтобы патч остановился с ошибкой, называющей файл.

`ci/sign_test.py` (`SignTest`, 11 тестов) гоняет `ci/sign-macos.sh` против подделок macOS-утилит; `ci/budget_test.py` (`BudgetTest`, `AdmitTest`) — бюджет кэша Actions.

**Итоговая проверка `verify()`** — независимо от того, как сделаны правки, по всем `Telegram/SourceFiles/**/*.{cpp,h,mm,m,c,cc,hpp}`:
- нет адресов из опубликованных диапазонов Telegram (`TELEGRAM_NETWORKS`, по `core.telegram.org/resources/cidr.txt`, плюс `95.161.76.100`);
- нет строк MTProto-ключей Telegram (`TELEGRAM_KEY_LINES`); любой PEM-ключ в литерале — либо ключ сервера, либо 1024-битный ключ обновлений Telegram (`UPDATE_KEY_LINES`) только в `config.h` и `_other/packer.cpp`; копий ключа сервера ровно 3;
- нигде, кроме собственных файлов, не конструируются `SpecialConfigRequest` и `DomainResolver` (`CONSTRUCTION`);
- в `mtproto_dc_options.cpp` нет `kBuiltInDcs`, ровно один (или два с IPv6) `applyOneGuarded(1, Flag::f_static…` с адресом сервера; `kDefaultMainDc = 1`; `tryCustomResolve` возвращает `false`; CMake компилирует без updater и crash reports;
- в файлах идентичности не осталось следов Telegram Desktop (таблица в `verify()`); `prepare.py` без пакетов msvcrt, без `dump_syms.vcxproj`, без отладочных Qt/tg_owt на macOS;
- `verify_brand()`: в `lang.strings` никто не называет Telegram, кроме ссылок и `LANG_KEEP`, и нет слова «Teamgram»; в строковых литералах кода «Telegram» остаётся только по таблице `CODE_TELEGRAM`; нигде нет `tg://`; регистрация и объявление только `plm://`; иконки — файлы `brand/tree`; в темах по умолчанию нет синего Telegram, кроме `KEPT_BLUE`; цвета-идентичности как в `IDENTITY_COLORS`; знак подтверждения как в `VERIFIED_BADGE` (D-092); аватары экспорта.
- Чего `verify()` не проверяет: баннер дня рождения и подарки (D-048…D-050, D-070) проверяются только тестом `test_birthday_banner`, теги «Избранного» (D-073) — только `test_saved_tags` на закреплённом апстриме, отдельной итоговой проверки нет (это же отмечено сверкой клиентов в задаче 020, «Перекосы патчей клиентов»).

**`check_upstream()`** перед правками: `api.tl` содержит ровно `// LAYER 228`; `AppVersionStr = "7.0.9"`; Qt в `qt_version.py` (2 раза); SDK и `-vcvars_ver` в `docs/building-win.md`; адрес ccache в `.github/workflows/linux.yml`; тексты `centos_env/build.sh` и `gen_dockerfile.py` (`DEBUG=…`, `LTO=…`), на которые опирается `ci/build-linux.sh` и `ci/linux-env.sh`; `optionsList = ['qt6', …` и `silent` в `prepare.py`; опции `DESKTOP_APP_DISABLE_AUTOUPDATE` и `DESKTOP_APP_DISABLE_CRASH_REPORTS` в `cmake/variables.cmake`; `Telegram/Telegram/Telegram.entitlements` побайтно равен `ci/macos.entitlements`; LF во всех правленых файлах.

## Что проверять при обновлении апстрима

1. Выбрать тег на layer, который говорит сервер (ADR 0008). Обновить в `upstream.env` вместе: тег, коммит, версию, layer, Qt, SDK, MSVC, Xcode образа `macos-26`, ccache. Новый ccache — также SHA-256 трёх архивов в `ci/setup.sh`.
2. `ci/fetch-upstream.sh sparse`, затем тесты. Каждая `PatchError` называет файл и ожидаемый текст: пройти по записям этого реестра для этого файла.
3. `BACKPORTS` (D-053): если новый релиз уже содержит исправление `b244f1b3`, правка перестаёт совпадать — убрать бэкпорт.
4. `BUILD_EDITS` (D-054…D-056): сверить с новым `prepare.py`; `test_build_edits_stay_in_their_platform` требует, чтобы каждая правка лежала в командах одной платформы (`win`, `mac`, `mac`).
5. Строки: `python3 ci/patch.py --strings upstream/Telegram/Resources/langs/lang.strings` → сравнить с `brand/strings.txt`, просмотреть новые строки глазами, переписать таблицу (D-012).
6. Литералы кода: при ошибке `CODE_TELEGRAM` разобрать каждый новый «Telegram» — показать пользователю (добавить в `CODE_NAMES`, D-013) или оставить (добавить в `CODE_TELEGRAM` с причиной).
7. `tg://`: при ошибке счётчиков `SCHEME_FILES` найти новые места `tg://` (D-014). При ошибке `verify_links()` — новые места `t.me` (D-079…D-082): своя ссылка, хост или Telegram-only.
8. Иконки: `ASSETS` хранит SHA-256 файлов апстрима; изменённая иконка → посмотреть, что поменял апстрим, при нужде перерисовать `brand/svg` и `brand/render.sh` (D-019), обновить хэш.
9. Темы: значения апстрима в `brand/palette-day.txt` и `palette-night.txt` (D-021, D-022); `NIGHT_THEME_SHA256`; `TELEGRAM_THEMES` и `IDENTITY_THEMES` (D-027); новые ключи палитры, которые окажутся синими, остановят `verify_brand()`; значения Telegram и новые цветные ключи звонков — `CALL_COLORS` и `verify_call_colors()` (D-101).
10. `Telegram.entitlements` изменился → решить, что приложению можно, и обновить `ci/macos.entitlements` (D-065).
11. Каталог ассетов macOS: `ci/package.sh` остановит упаковку, если `Assets.car` апстрима держит что-то кроме иконки (D-020).
12. `centos_env` изменился → `linux-env` соберёт новый образ (2–4 ч); проверить, что `gen_dockerfile.py` по-прежнему читает `DEBUG` и `LTO` (D-059).
13. Поведение, которое правки обходят (D-048…D-050, D-070, D-029, D-073): прочитать новые версии `suggestion_birthday_contacts.cpp`, `dialogs_top_bar_suggestion.cpp`, `history_widget.cpp` (`refreshSendGiftToggle`), `info_profile_actions.cpp`, `data_peer.cpp` — исправил ли апстрим сам, не изменился ли смысл. Для D-073 — найти новые проверки Premium у тегов (`grep -rn 'TagsForMessages\|reactionsAreTags'`) и решить, закрывают ли они теги.
13а. Групповые звонки (D-096…D-101): новая проверка `conference()`, новый путь входа, создания, трансляции или записи, новое место звонка живой истории останавливают `verify_group_calls_e2e()` — прочитать место и решить, относится ли оно к криптографии; новый коммит tgcalls — перенести `sendE2EStatus`.
14. Пройти разделы «Сервер и ключ» и «Идентичность»: новые сетевые запасные пути (DNS-over-HTTPS, Firebase, новые классы), новые места с именами `Telegram.lnk`, `org.telegram.desktop`, GUID.
15. Собрать dev-сборки трёх систем и проверить на стенде вход, QR (`plm://login?token=`), тёмную и светлую темы, баннер дня рождения.

---

## Сервер и ключ

### D-001. Встроенные датацентры и ключи Telegram заменены ключом сервера Pluma
- **Что и зачем.** Удаляются таблицы встроенных DC Telegram (прод, тест, IPv6) и оба MTProto-ключа Telegram; на их место — ключ сервера Pluma для прод- и тест-бэкенда. Иначе свежий клиент стучится в Telegram и не проходит рукопожатие с нашим сервером.
- **Где.** `Telegram/SourceFiles/mtproto/mtproto_dc_options.cpp`, `replace_block` от `struct BuiltInDc {\n` (стр. 25 в 7.0.9) до `-----END RSA PUBLIC KEY-----" };\n\n} // namespace\n`. `must_contain`: все 11 адресов `DC_ADDRESSES` (`149.154.175.50`, `149.154.167.51`, `95.161.76.100`, …, `2001:0b28:f23d:f003:0000:0000:0000:000e`) и две первые строки ключей Telegram. Новый текст: `const char *kTestPublicRSAKeys[] = { "…" };` и `const char *kPublicRSAKeys[] = { "…" };` с ключом сервера в раскладке tdesktop (`cpp_key`: каждая строка PEM с `\n\` в конце). Перед заменой `expect`: `\t\t? gsl::make_span(kTestPublicRSAKeys)\n\t\t: gsl::make_span(kPublicRSAKeys);\n`.
- **Ключ.** PKCS#1 PEM (`BEGIN RSA PUBLIC KEY`), 2048 бит, e=65537; `Config` отказывает другим размерам и ключам Telegram по отпечатку (`key_fingerprint` = младшие 64 бита SHA-1 от TL-сериализации n и e, как `MTP::details::RSAPublicKey`).
- **Проверка.** `verify()`: ни одного адреса из диапазонов Telegram, ни одной строки ключа Telegram, ключ сервера ровно в 3 копиях. Тесты: `test_patch` (2 копии в `mtproto_dc_options.cpp`), `KeyTest.*`, `ScanTest.*`; `DAMAGE`: изменённый адрес DC5, изменённая строка ключа, `kProductionPublicRSAKeys`.
- **Если апстрим сдвинет.** Новый адрес/ключ, переименованные массивы или другой хвост блока → `PatchError` (замена не найдена или `must_contain` не выполнен). Новый адрес Telegram в другом файле → `verify()` остановит сборку.
- **Апстрим до правки.** 5 прод-DC и 3 тест-DC Telegram с IPv4/IPv6, ключи Telegram с отпечатками выше. Официальный клиент так и работает.
- **Коммит.** `9cbdbf0` (2026-10-27), задача 006.

### D-002. Сервер Pluma — единственный встроенный DC 1
- **Что и зачем.** Тело `DcOptions::constructFromBuiltIn()` заменено: читаются встроенные ключи (`readBuiltInPublicKeys()`), затем `applyOneGuarded(1, Flag::f_static | 0, "<IPv4>", <port>, {});` и, если задан IPv6, то же с `Flag::f_ipv6` (IPv6 записан полностью, `exploded`, как пишет tdesktop). Один и тот же DC для прод- и тест-бэкенда.
- **Где.** `mtproto_dc_options.cpp`, `replace_body` от `void DcOptions::constructFromBuiltIn() {\n` (стр. 166) до `\n}\n`; `must_contain`: `readBuiltInPublicKeys();`, `kBuiltInDcsTest`, `kBuiltInDcsIPv6Test`.
- **Проверка.** `verify()`: нет `kBuiltInDcs`, нужное число `applyOneGuarded(1, Flag::f_static`, адрес и порт сервера. Тесты `test_patch` (IPv4+IPv6, порт 8443), `test_dev_server` (`127.0.0.1`, `10443`, без IPv6); `DAMAGE`: сигнатура `constructFromBuiltIn(bool test)`.
- **Если апстрим сдвинет.** Изменение сигнатуры или исчезновение тестовых таблиц → `PatchError`.
- **Апстрим до правки.** Обход `kBuiltInDcs`/`kBuiltInDcsIPv6` или тестовых таблиц по `isTestMode()`.
- **Конфигурация.** Адрес должен быть IP, не имя (встроенный DC принимает адрес); адрес из диапазонов Telegram отвергается.
- **Коммит.** `9cbdbf0`, задача 006.

### D-003. Свежая установка начинает с DC 1
- **Что.** `\t\tstatic constexpr auto kDefaultMainDc = 2;\n` → `= 1; // pluma: the server is datacenter 1.` Точная замена.
- **Где.** `Telegram/SourceFiles/mtproto/mtp_instance.h`, стр. 43.
- **Проверка.** `verify()` ищет `static constexpr auto kDefaultMainDc = 1;`; `test_patch`; `DAMAGE`: `kDefaultMainDc = 4;`.
- **Апстрим до правки.** Главный DC по умолчанию — 2 (Telegram).
- **Коммит.** `9cbdbf0`, задача 006.

### D-004. Ключ «special config» заменён ключом сервера
- **Что и зачем.** Ключ, которым Telegram подписывает резервные адреса («special config»), заменён ключом сервера, чтобы ни одного ключа Telegram не осталось в клиенте (запросы special config всё равно выключены, D-005).
- **Где.** `Telegram/SourceFiles/mtproto/special_config_request.cpp`, `replace_block` от `constexpr auto kPublicKey = "\\\n` (стр. 26) до `-----END RSA PUBLIC KEY-----\\\n"_cs;\n`; `must_contain`: третья строка `TELEGRAM_KEY_LINES` (`MIIBCgKCAQEAyr+18Rex…`).
- **Проверка.** `verify()` (3 копии ключа сервера); `test_patch` (одна копия в этом файле); `DAMAGE`: `kSpecialConfigKey`.
- **Апстрим до правки.** Ключ Telegram для проверки подписи резервных адресов.
- **Коммит.** `9cbdbf0`, задача 006.

### D-005. Нет резервных адресов через Google, Mozilla и Firebase
- **Что и зачем.** Тело `ConfigLoader::createSpecialLoader()` заменено на `_triedSpecialEndpoints.clear(); _specialLoader = nullptr;`. Telegram публикует резервные адреса в DNS-записях (DNS-over-HTTPS у Google и Mozilla) и в Firebase; они ведут к Telegram.
- **Где.** `Telegram/SourceFiles/mtproto/config_loader.cpp`, `replace_body` от `void ConfigLoader::createSpecialLoader() {\n` (стр. 138); `must_contain`: `std::make_unique<SpecialConfigRequest>(`.
- **Проверка.** `verify()` (`CONSTRUCTION`: класс нигде не конструируется); `test_patch`; `DAMAGE`: сигнатура `createSpecialLoader(bool force)`, вставка `make_unique<SpecialConfigRequest>` в `refreshSpecialLoader`.
- **Апстрим до правки.** Создаёт `SpecialConfigRequest` (DoH Google/Mozilla, Firebase Remote Config/Firestore) с `txtDomainString` и телефоном.
- **Коммит.** `9cbdbf0`, задача 006.

### D-006. Нет времени из HTTP-заголовков Google, Mozilla, Firebase
- **Что.** Тело `Instance::Private::syncHttpUnixtime()` заменено комментарием (пустая функция): часы по-прежнему поправляют сообщения сервера.
- **Где.** `Telegram/SourceFiles/mtproto/mtp_instance.cpp`, `replace_body` от `void Instance::Private::syncHttpUnixtime() {\n` (стр. 543); `must_contain`: `std::make_unique<SpecialConfigRequest>(`.
- **Проверка.** `verify()`, `test_patch`; `DAMAGE`: сигнатура `syncHttpUnixtime(bool force)`.
- **Апстрим до правки.** Создаёт `SpecialConfigRequest` ради заголовка `Date`.
- **Коммит.** `9cbdbf0`, задача 006.

### D-007. Имена прокси — через системный резолвер
- **Что.** Тело `ProxyData::tryCustomResolve() const` → `return false;`.
- **Где.** `Telegram/SourceFiles/mtproto/mtproto_proxy_data.cpp`, `replace_body` от `bool ProxyData::tryCustomResolve() const {\n` (стр. 165); `must_contain`: `Type::Socks5`, `is_ipv6(host)`.
- **Проверка.** `verify()` — регулярное выражение «тело — только комментарии и `return false;`»; `DAMAGE`: условие без `Socks5`.
- **Апстрим до правки.** Для SOCKS5 и MTProto-прокси с именем хоста (не IP) — DoH у Google и Mozilla (`MTP::details::DomainResolver`).
- **Сверка клиентов (задача 020).** iOS и Desktop резолвят системно; Android ходит через DoH Google — перекос.
- **Коммит.** `9cbdbf0`, задача 006.

### D-008. `resolveProxyDomain` никогда не создаёт `DomainResolver`
- **Что.** Тело `Instance::Private::resolveProxyDomain(const QString &host)` → `Q_UNUSED(host);` (после D-007 не вызывается).
- **Где.** `mtp_instance.cpp`, `replace_body` от `void Instance::Private::resolveProxyDomain(const QString &host) {\n` (стр. 390); `must_contain`: `std::make_unique<DomainResolver>(`.
- **Проверка.** `verify()` (`CONSTRUCTION`), `test_patch`; `DAMAGE`: `_domainResolver.reset(new DomainResolver(…`.
- **Коммит.** `9cbdbf0`, задача 006.

### D-009. Автообновление и отчёты о сбоях вырезаны при компиляции
- **Что и зачем.** Updater Telegram скачал бы сборки Telegram (другой layer, другие ключи); crash reports шлют на `tdesktop.com`. Условные `target_compile_definitions` заменены безусловными `TDESKTOP_DISABLE_AUTOUPDATE TDESKTOP_DISABLE_CRASH_REPORTS`, а конфигурация без обеих опций останавливается `message(FATAL_ERROR "Pluma: configure with -D DESKTOP_APP_DISABLE_AUTOUPDATE=ON -D DESKTOP_APP_DISABLE_CRASH_REPORTS=ON")`.
- **Где.** `Telegram/cmake/telegram_options.cmake`, точная замена блока `CMAKE_OPTIONS_OLD` (от `if (DESKTOP_APP_DISABLE_AUTOUPDATE)`, стр. 39, до `endif()` блока crash reports). Плюс `check_upstream()` требует опции в `cmake/variables.cmake` (сабмодуль `cmake`): `option(DESKTOP_APP_DISABLE_AUTOUPDATE "Disable autoupdate."` и `option(DESKTOP_APP_DISABLE_CRASH_REPORTS "Disable crash report generation."`.
- **Сборка.** Все три сборочных скрипта передают `-D DESKTOP_APP_DISABLE_AUTOUPDATE=ON -D DESKTOP_APP_DISABLE_CRASH_REPORTS=ON` (D-010).
- **Проверка.** `verify()`: есть `CMAKE_DEFINITIONS`, нет `if (DESKTOP_APP_DISABLE_AUTOUPDATE)`; `test_patch`; `DAMAGE`: `TDESKTOP_DISABLE_AUTOUPDATE=1`, переименование опции `DESKTOP_APP_NO_AUTOUPDATE`.
- **Остаётся.** 1024-битные ключи пакетов обновлений Telegram в `config.h` и `_other/packer.cpp` (`UPDATE_KEY_LINES`): ничего не проверяют, updater не собирается.
- **Коммит.** `9cbdbf0`, задача 006.

### D-010. `api_id`, `api_hash` и опции CMake — параметры сборки, не правки
- **Что.** `-D TDESKTOP_API_ID=$PLUMA_API_ID -D TDESKTOP_API_HASH=$PLUMA_API_HASH` (10003, `c62739c93dc105640862bf4dcea3ba1d` из `config/app.env`; не секрет) вместе с опциями D-009 передаются CMake:
  - Linux: `ci/build-linux.sh` → `centos_env/build.sh` (`-D CMAKE_CONFIGURATION_TYPES=Release`, `CMAKE_C/CXX_FLAGS_RELEASE="-O3 -DNDEBUG -fpch-preprocess"`);
  - Windows: `ci/windows.sh client` → `configure.bat -G "Ninja Multi-Config" qt6 … -D CMAKE_CONFIGURATION_TYPES=Release -D CMAKE_MSVC_DEBUG_INFORMATION_FORMAT=`;
  - macOS: `ci/macos.sh client` → `./configure.sh -D CMAKE_CONFIGURATION_TYPES=Release -D CMAKE_XCODE_ATTRIBUTE_CODE_SIGNING_ALLOWED=NO …`.
- **Проверка.** `ConfigTest` (`api_id` > 0, `api_hash` — 32 строчные hex-цифры). Сам факт передачи — только по сборке (вход на стенде с `api_id` 10003, задача 006).
- **Апстрим до правки.** Без `TDESKTOP_API_ID/HASH` CMake апстрима сборку не настраивает (официальные сборки несут ключи Telegram Desktop). В `api/api_authorizations.cpp` остаётся `api_id` Telegram Desktop для списка сессий (`CODE_TELEGRAM`).
- **Коммиты.** `9cbdbf0` (значения), `b441350` (скрипты сборки), `006c33d` (Windows: без отладочной информации), задача 006.

### D-011. Адрес и ключ сервера: dev-конфигурация и переменные репозитория
- **Что.** `config/dev/server.env` (`PLUMA_SERVER_IPV4=127.0.0.1`, `PLUMA_SERVER_PORT=10443`) и публичный dev-ключ `config/dev/server_public.pem` (публичный, закоммичен); для сервера — переменные Actions `PLUMA_SERVER_IPV4`, `PLUMA_SERVER_PORT`, `PLUMA_SERVER_IPV6`, `PLUMA_RSA_PUBLIC_KEY`. Половина переменных → job `check` падает (`configure.sh server`).
- **Проверка.** `ConfigTest.test_dev_server`, `KeyTest.test_dev_key_fingerprint`, `UpstreamTest.test_dev_server`; job `check` патчит и под dev, и под сервер.
- **Коммиты.** `9cbdbf0`, `b441350`, задача 006.

---

## Брендинг и тексты

Источник: задача 017 серверного репозитория (палитра «графит и шалфей», схема `plm://`).

### D-012. Встроенный английский: «Telegram» → «Pluma» в 321 строке
- **Что и зачем.** В `lang.strings` каждое «Telegram» вне ссылки, включая «Telegram Desktop», «Telegram Premium», «Telegram Stars», заменяется именем (`PLUMA_APP_NAME`); «Telegram Desktop» → «Pluma» целиком. Ссылки (`telegram.org`, `telegram.me`, `t.me`, `fragment.com`, регэксп `LANG_LINK`) не трогаются. Исключение `LANG_KEEP`: `lng_about_text1_api` = «Telegram API» (упоминание протокола в «О программе»). Другие языки приходят языковым пакетом сервера.
- **Где.** `Telegram/Resources/langs/lang.strings`, регулярное выражение по записям `LANG_ENTRY` (`"key" = "value";`), замена значения функцией `name_telegram`. Ключи и число вхождений закреплены в `brand/strings.txt` (321 ключ, 357 вхождений по коммиту); если найденная таблица отличается — `PatchError` с новыми/пропавшими/изменёнными ключами. Запись в форме, которую регэксп не читает, тоже ошибка (`lang_entries`).
- **Проверка.** `verify_brand()` (ни одна строка не называет Telegram, нет «Teamgram»); `BrandTest.test_strings_table`, `test_name_telegram`, `test_lang_entries`; `test_brand` (`lng_intro_qr_title` = «Scan From Mobile Pluma», `lng_premium_summary_title` = «Pluma Premium», ссылка `lng_telegram_features_url` нетронута); `DAMAGE`: новая строка с Telegram, изменённое число, изменённый `lng_about_text1_api`.
- **Если апстрим сдвинет.** Любая новая/изменённая строка с «Telegram» → ошибка; таблицу печатает `python3 ci/patch.py --strings <lang.strings>`.
- **Коммит.** `7b07c40` (2026-10-29), задача 017.

### D-013. «Telegram» в текстах кода → «Pluma» (`CODE_NAMES`)
- **Что.** Точные замены `replace` с числом вхождений; `{name}` = `PLUMA_APP_NAME`:

| Файл (`Telegram/SourceFiles/…` если не указано) | Текст апстрима | Раз |
|---|---|---|
| `intro/intro_start.cpp` | `setTitleText(rpl::single(u"Telegram Desktop"_q));` | 1 |
| `boxes/about_box.cpp` | `box->setTitle(u"Telegram Desktop"_q);` | 1 |
| `window/main_window.cpp` | `(user.isEmpty() ? u"Telegram"_q : user)` | 1 |
| `window/notifications_manager_default.cpp` | `TextWithEntities{ u"Telegram Desktop"_q }` | 1 |
| `settings/sections/settings_notifications.cpp` | `elided(u"Telegram Desktop"_q, rectForName.width())` | 1 |
| `platform/mac/window_title_mac.mm` | `p.drawText(titleRect, u"Telegram"_q, style::al_center);` | 1 |
| `platform/mac/global_menu_mac.mm` | `u"About Telegram"_q,`; `u"Show Telegram"_q,`; `_menuBar->addMenu(u"Telegram"_q)` | 1+1+1 |
| `platform/linux/main_window_linux.cpp` | `u"Telegram"_q)` («Quit/About {telegram}») | 2 |
| `platform/win/specific_win.cpp` | `L"Telegram autorun link.\n" … "in Telegram settings."`; то же для «send to link» | 1+1 |
| `ui/controls/round_video_recorder.cpp` | `u"Telegram"_q.toUpper(),` (кольцо текста вокруг записи кружка) | 1 |
| `ui/chat/attach/attach_bot_webview_linux_shell.cpp` | `"document.title = 'Telegram';"` | 1 |
| `Telegram/Resources/bot_webview_shell_html/page.js` | `document.title = (data && data.title) \|\| 'Telegram';` | 2 |
| `data/data_session.cpp` | `MTP_string("Telegram"),` (имя служебного аккаунта 777000 до ответа сервера) | 1 |
| `data/data_message_reactions.cpp` | `.title = u"Telegram Star"_q,` | 1 |
| `lang/lang_hardcoded.h` | `Telegram Passport` | 5 |
| `export/output/export_output_html.cpp` | `"of Telegram Desktop. Please update the application."`; `" joined Telegram";`; `Telegram Premium` (7); `" Telegram Stars."` (5); `"Telegram and received` (2); `"selected by Telegram and received` (2); `" was randomly selected by Telegram."` | — |
| `core/crash_report_window.cpp` | `setWindowTitle(title.isEmpty() ? u"Telegram"_q : title);`; `u"Could not start Telegram Desktop!\nYou can see complete log below:"_q` | 1+1 |
| `core/external_control.cpp` | `u"Telegram Desktop over the local socket`; `u"Telegram window to enable"_q` | 1+1 |
| `core/mime_type.cpp` | `u"Telegram sticker (*.tgs)"_q` | 1 |
| `core/shortcuts.cpp` | заголовки файлов `// This is a list of default/changed shortcuts for Telegram Desktop` | 1+1 |
| `Telegram/Resources/default_shortcuts-custom.json` | `// This is a list of your own shortcuts for Telegram Desktop` | 1 |

- **Что остаётся намеренно (`CODE_TELEGRAM`, счётчик по файлу).** Updater и его задачи (`_other/startup_task_win.cpp` 1, `updater_linux.cpp` 4, `updater_osx.m` 2, `updater_win.cpp` 9, `core/update_checker.cpp` 1); строки логов (`api/api_updates.cpp`, `core/crash_reports.cpp`, `core/launcher.cpp` 2, `core/sandbox.cpp`); окна crash report, вырезанные компиляцией (`core/crash_report_window.cpp` 7); сборки, которых Pluma не делает — альфа, Mac App Store, Windows Store (`boxes/about_box.cpp`, `core/file_utilities.cpp`, `platform/win/specific_win.cpp`, `platform/win/windows_app_user_model_id.cpp`); `api_id` Telegram Desktop в списке сессий (`api/api_authorizations.cpp`); имена в форматах, которые никто не читает (`core/click_handler_types.cpp` PRODID календаря, `iv/iv_rich_page.h`, `export/output/export_output_abstract.cpp`, `payments/payments_form.cpp` — имя компании для Stripe, `platform/mac/launcher_mac.mm`).
- **Проверка.** `verify_brand()` считает «Telegram» как слово в строковых литералах всех исходников (ссылки и комментарии не считаются, `code_telegram`) и сравнивает с `CODE_TELEGRAM`; `BrandTest.test_code_telegram`; `test_brand`; `DAMAGE`: `intro_start.cpp` с `u"Telegram"_q`, `export_output_html.cpp` с `" has joined Telegram"`, новый литерал в `main_window.cpp`.
- **Обновление 7.4.1 (задача 074).** Новые строки таблицы: `window/window_restore_shell.cpp`, `window/window_saved_windows.cpp` (заголовки окон), `platform/mac/window_title_mac.mm` (второй вызов, `style::al_left`), `platform/mac/global_menu_mac.mm` (`: u"Telegram"_q;`), `platform/mac/specific_mac.mm` (сообщение App Translocation, 2 строки), `_other/updater_win.cpp` (`L"Failed to update Telegram :(`), `platform/linux/launcher_linux.cpp`, `mtproto/web_proxy/web_proxy_transport.cpp` (страница WEB-прокси в браузере: заголовок 2, статусы 4, подсказка 1). `page.js` — теперь `data.windowTitle`, 2 раза. В `CODE_TELEGRAM` добавлен `platform/linux/update_install_linux.cpp` 6 (имя бинарника в пакете и сообщение журнала).
- **Если апстрим сдвинет.** Изменённый текст → `PatchError` в `replace`; новый литерал с «Telegram» где угодно → `verify_brand()`.
- **Коммит.** `7b07c40` (2026-10-29), задача 017. Ранее (`9cbdbf0`) были только имена идентичности (D-035…D-046).

### D-014. Ссылки `plm://` вместо `tg://` в исходниках
- **Что и зачем.** Схема Pluma — `plm://` (задача 017). Во всех `tg://` 23 файлов исходников (67 вхождений) — `plm://`: приложение открывает `plm://`, превращает в них `t.me` как прежде и создаёт их везде, где создавал `tg://` (QR входа `plm://login?token=…`, скопированные ссылки настроек и постов). `tg://` и `tonsite://` остаются установленному рядом Telegram Desktop.
- **Где.** Точная замена `tg://` → `plm://` с числом вхождений по файлу (`SCHEME_FILES`): `api/api_single_message_search.cpp` 3, `boxes/connection_box.cpp` 3, `core/application.cpp` 4, `core/click_handler_types.cpp` 2, `core/deep_links/deep_links_settings.cpp` 2, `core/local_url_handlers.cpp` 35, `core/ui_integration.cpp` 1, `data/data_cloud_themes.cpp` 1, `data/data_story.cpp` 1, `history/history_drag_area.cpp` 3, `history/view/media/history_view_theme_document.cpp` 1, `history/view/media/history_view_userpic_suggestion.cpp` 1, `inline_bots/bot_attach_web_view.cpp` 3, `intro/intro_qr.cpp` 1, `iv/editor/iv_editor_clipboard_import.cpp` 1, `iv/iv_rich_message_html_export.cpp` 4, `media/stories/media_stories_controller.cpp` 1, `menu/menu_ttl_validator.cpp` 1, `settings/sections/settings_main.cpp` 1, `settings/sections/settings_privacy_security.cpp` 1, `settings/settings_experimental.cpp` 1, `ui/boxes/about_cocoon_box.cpp` 1, `window/window_filters_favorite.cpp` 3.
- **Списки разрешённых схем (7.4.1, `SCHEME_LISTS`).** В `core/file_utilities.cpp` (`IsUrlSchemeAllowed`), `iv/markdown/iv_markdown_prepare_links.cpp` (`IsAllowedExternalTarget`) и `export/output/export_output_html.cpp` перед `u"tg"_q` добавлен `u"plm"_q`: иначе `plm://` отвергается в статье Markdown и в HTML-экспорте, а ссылка `plm://` в тексте считается требующей подтверждения (`SchemeRequiresConfirmation`, `core/ui_integration.cpp`). `tg` остаётся: такая ссылка открывает Telegram Desktop.
- **Проверка.** `verify_brand()`: ни одного `tg://` во всех исходниках, `SCHEME_LISTS` на месте (`test_scheme_lists_take_plm`); `test_brand` (`_qrCodes.fire_copy("plm://login?token=" + encoded);`, `openCustomUrl("plm://", …)`); `DAMAGE`: QR на `https://t.me/login?token=`, новый `tg://resolve` в `core/sandbox.cpp`.
- **Если апстрим сдвинет.** Изменённое число `tg://` в файле → `PatchError`; новый файл с `tg://` → `verify_brand()`.
- **Поведение официального клиента.** Telegram Desktop создаёт и открывает `tg://`. Задача 017: Android и iOS Pluma принимают `plm://login?token=` — QR-вход между клиентами работает, когда все на `plm://`. `t.me` в сообщениях открываются внутри Pluma, как в Telegram; `pluma.chat` — тоже (задача 026, D-079).
- **Коммит.** `7e6c8d6` (2026-10-29), задача 017. В `9cbdbf0` было иначе: схема `tg://` оставалась в коде, но не регистрировалась при первом запуске (`autoRegisterUrlScheme` опустошался), `CFBundleURLTypes` удалялся из Info.plist, `MimeType` — из `.desktop`; `7e6c8d6` это заменил.

### D-015. Регистрация в системе только `plm://`
- **Что.** Тело `Application::RegisterUrlScheme()` заменено одной регистрацией: `.protocol = u"plm"_q`, `.protocolName = u"Pluma Link"_q`, `.shortAppName = u"pluma"_q`, `.longAppName = QCoreApplication::applicationName()`, `.displayAppName/.displayAppDescription = AppName.utf16()`. Регистрация при первом запуске апстрима (`if (!OptionSkipUrlSchemeRegister.value()) { InvokeQueued(this, [] { RegisterUrlScheme(); });`) не тронута; ввод `registertg` в настройках регистрирует `plm://` снова.
- **Где.** `Telegram/SourceFiles/core/application.cpp`, `replace_body` от `void Application::RegisterUrlScheme() {\n` (стр. 1931) до `\n}\n`; `must_contain`: `.protocol = u"tg"_q`, `.protocol = u"tonsite"_q`, `u"Telegram Link"_q`.
- **Проверка.** `verify_brand()`: ровно один `base::Platform::RegisterUrlScheme(`, есть `.protocol = u"plm"_q` и регистрация при первом запуске; `test_brand`; `DAMAGE`: `RegisterUrlSchemes()`, `.protocol = u"telegram"_q`.
- **Апстрим до правки.** Регистрирует `tg` («Telegram Link») и `tonsite` («TonSite Link»), `shortAppName = "tdesktop"`.
- **Коммит.** `7e6c8d6`, задача 017.

### D-016. Info.plist объявляет только `plm`
- **Что.** `\t\t\t\t<string>tg</string>\n\t\t\t\t<string>tonsite</string>\n` → `\t\t\t\t<string>plm</string>\n` в `CFBundleURLSchemes`.
- **Где.** `Telegram/Telegram.plist` (стр. 40), точная замена.
- **Проверка.** `verify_brand()` (`<string>plm</string>\n\t\t\t</array>`); `verify()`: нет `<string>tg</string>`, `<string>tonsite</string>`; `test_patch`; `DAMAGE`: удалённый `tonsite`.
- **Коммит.** `7e6c8d6`, задача 017.

### D-017. lib_ui распознаёт `plm` как локальную ссылку в тексте
- **Что.** `\taddOne(QString::fromLatin1("tg")); // local urls\n` → `"plm"` `// local urls (pluma)`.
- **Где.** Сабмодуль `Telegram/lib_ui`, `ui/text/text_entity.cpp` (стр. 185), точная замена.
- **Проверка.** `verify_brand()`; `test_brand`; `DAMAGE`: изменённый комментарий.
- **7.4.1 (задача 074), сверка.** Весь `lib_ui` и `lib_base` прочитан поиском (сабмодули 7.4.1: `lib_ui` `42c6f1e8`, `lib_base` `42a0e5dd`): список протоколов — по-прежнему только `CreateValidProtocols`; второй `"tg"` в `text_entity.cpp:412` — верхний домен Того, не схема. Правка в силе.
- **Коммит.** `7e6c8d6`, задача 017.

### D-018. lib_base считает `plm` ссылкой
- **Что.** `\t\t|| equals(qstr("tg"))\n` → `\t\t|| equals(qstr("plm")) // pluma\n`.
- **Где.** Сабмодуль `Telegram/lib_base`, `base/qthelp_url.cpp` (стр. 63), точная замена.
- **Проверка.** `verify_brand()` (нет `qstr("tg")`); `DAMAGE`: добавленный `tg2`.
- **7.4.1 (задача 074), сверка.** `IsGoodProtocol` (`qthelp_url.cpp:57-66`) — единственный такой список в `lib_base`; других мест со схемой `tg` нет (сабмодули 7.4.1: `lib_ui` `42c6f1e8`, `lib_base` `42a0e5dd`).
- **Коммит.** `7e6c8d6`, задача 017.

### D-019. Иконки Pluma вместо иконок Telegram (61 файл)
- **Что.** Файлы `brand/tree/<путь апстрима>` записываются поверх файлов апстрима, только если SHA-256 файла апстрима равен закреплённому в `ASSETS`. Состав:
  - `Telegram/Resources/art/`: `icon{16,32,48,64,128,256,512}.png` и `@2x`, `icon256.ico` (иконка exe: BMP до 48, PNG на 256, как у апстрима), `icon_round512@2x.png` (круглый вариант macOS), `logo_256.png` (окно, панель задач, трей Windows/Linux; тело 228 из 256), `logo_256_no_margin.png` (круглый логотип без поля: мелкие иконки трея, уведомления);
  - `Telegram/Resources/icons/`: альфа-маски 1x/2x/3x `intro_plane_{inner,outer,top,trace}` (знак на заставке: кольцо и три пера, окрашиваются палитрой), `intro_qr_plane` (знак в центре QR), `mac_tray_icon` (строка меню macOS); SVG `plane_white.svg`, `tray_monochrome{,_attention,_mute}.svg`, `chat/unsupported_plane.svg` (с 7.4.1: знак на плашке «сообщение не поддерживается» в чатах и статьях, `ui/chat/unsupported_notice.cpp:151`; источник `brand/svg/unsupported-plane.svg`, знак из `plane-white.svg`, 20 × 20);
  - `Telegram/Telegram/Images.xcassets/Icon.appiconset/*` и `Icon.iconset/*` (иконка macOS).
- **Источник.** `brand/svg/*.svg` → `brand/render.sh` (rsvg-convert + ImageMagick 7, без меток времени, воспроизводимо); результат закоммичен, сборке инструменты не нужны.
- **Проверка.** `verify_brand()`: каждый файл равен `brand/tree`, и ни один `*.svg` в `Telegram/Resources/icons` не содержит контур самолётика Telegram (`TELEGRAM_PLANE`); `BrandTest.test_tree_is_the_assets`; `test_brand`; `test_changed_binary_files` (изменённая иконка апстрима останавливает патч); `test_telegram_plane_in_a_new_icon`.
- **Если апстрим сдвинет.** Изменённая иконка апстрима → `PatchError` «not the pinned upstream's file»; нужно посмотреть изменение и перерисовать. Новый SVG с контуром самолётика Telegram останавливает `verify_brand()` (при сборке — на всём дереве, в разреженной выгрузке — на её файлах); знак, нарисованный иначе (PNG, другой контур), не будет замечен — ищите глазами.
- **Коммиты.** `a13dd57` (`unsupported_plane.svg`, задача 074), `9569cc4` (рендер, 2026-10-29), `736e7fd` (применение), `8a3b45d` (`logo_256_no_margin` сделан круглым, как у апстрима: квадрат резался кругом аватара служебного аккаунта), задача 017.

### D-020. Иконка macOS 26 из Icon Composer
- **Что и зачем.** macOS 26 рисует иконку старого формата на серой подложке. `ci/package.sh macos` компилирует `brand/Icon.icon` (знак на белом, без стекла, тени и бликов; `icon.json` + `Assets/mark.png` из `brand/svg/macos-mark.svg`) через `xcrun actool --app-icon Icon` и кладёт `Assets.car` и `Icon.icns` в `Contents/Resources` поверх апстрима; actool рендерит и для старых систем.
- **Где.** Не правка исходников: шаг упаковки. Опирается на `CFBundleIconName = Icon` и `CFBundleIconFile = Icon` в Info.plist и на то, что `Assets.car` апстрима содержит только иконку (иначе упаковка падает: «the upstream asset catalog holds more than the icon»).
- **Проверка.** Только сборкой macOS в CI; локально проверено (задача 017). Тестов нет.
- **Коммит.** `cd537bf` (2026-10-29), задача 017.

### D-021. Светлая тема по умолчанию (Classic): палитра «графит и шалфей»
- **Что.** 94 цвета `Telegram/lib_ui/ui/colors.palette` (сабмодуль lib_ui) заменяются по таблице `brand/palette-day.txt` (`ключ: значение апстрима -> значение Pluma`). Например `windowBgActive: #40a7e3 -> #5b7a5e`, `windowFg: #000000 -> #111111`, `windowActiveTextFg: #168acd -> #4f6e52`. Акцент `#5b7a5e`, ссылки `#4f6e52`, исходящие пузыри `#e3eae2`. Остаются цвета типов файлов, тревоги, серые, палитра Premium, фон чата (узор Telegram, `data/data_wall_paper.cpp`). Палитра звонков с задачи 094 — своя, по `CALL_COLORS` (D-101).
- **Где.** `recolor()`: каждая строка `\nключ: старое;` должна встретиться ровно один раз; старое `-` значит «добавить ключ, которого в апстриме нет».
- **Проверка.** `verify_brand()`: после разрешения ссылок ни один ключ не синий (`is_blue`: тон 185–240°) и не из `TELEGRAM_BLUES`, кроме `KEPT_BLUE` (`msgFile1*`, `mediaviewFileBlueCornerFg`, `settingsIconBg[45]`, `stickerPanPremium[12]`, `premiumButtonBg1`, `statisticsChart*`; до задачи 094 и `groupCall*`, теперь их проверяет `verify_call_colors()`, D-101); `BrandTest.test_palette_tables`, `test_recolor`, `test_load_table_errors`; `test_brand`; `DAMAGE`: `windowBgActive: #40a7e4`, новый ключ `newAccentFg: #3390ec`.
- **Если апстрим сдвинет.** Изменённое значение → `PatchError` «upstream changed the colour»; новый синий ключ → `verify_brand()`.
- **7.4.1 (задача 074), сверка.** `colors.palette` в `lib_ui` `42c6f1e8` побайтно совпадает со старым закреплённым; новых ключей нет.
- **Сверка клиентов (задача 020).** Светлый фон чата — узор Telegram в Android и Desktop, свой в iOS и Web K.
- **Коммиты.** `736e7fd` (2026-10-29), задача 017; `831289b` (2026-10-31) поправил таблицу под цвета-идентичности; `d72eedb` (2026-11-12, ветка `task/094-group-calls-e2e`, не влито, не выпущено): `groupCall\w+` убрано из `KEPT_BLUE`, комментарий таблицы отсылает к `CALL_COLORS`, задача 094.

### D-022. Тёмная тема по умолчанию (Tinted): палитра и zip заново
- **Что.** `Telegram/Resources/night.tdesktop-theme` — zip из `colors.tdesktop-theme` и `background.png`. Патч проверяет SHA-256 (`NIGHT_THEME_SHA256 = 364fcd72…`), что в zip ровно эти два файла, меняет 207 строк по `brand/palette-night.txt` (на ветке `task/094-group-calls-e2e` — 203: строки `callBg`, `callAnswerBg`, `callAnswerRipple`, `callAnswerBgOuter` перенесены в `CALL_COLORS`, который красит звонки во всех темах, D-101) (одна добавляет ключ: `historyPeerSavedMessagesBg: - -> #7fa082`), применяет цвета-идентичности (D-027) и пишет zip заново детерминированно (дата 1980-01-01, deflate) с фоном 1×1 `#0f110f`.
- **Проверка.** `verify_brand()` (нет синего, кроме `KEPT_BLUE`); `test_brand` (`windowBg #131513`, `msgOutBg #2c3a2d`); `BrandTest.test_night_theme_is_stable`; `test_changed_binary_files`.
- **Если апстрим сдвинет.** Любое изменение файла → `PatchError` по SHA-256: сверить таблицу и обновить хэш.
- **Коммиты.** `736e7fd`, `831289b`, задачи 017 и 020; `d72eedb` (2026-11-12, ветка `task/094-group-calls-e2e`, не влито, не выпущено), задача 094.

### D-023. Плитка Classic в «Настройках чатов» и база выбора акцента
- **Что.** В `Telegram/SourceFiles/window/themes/window_themes_embedded.cpp` блок `EmbeddedType::Default` (стр. 241): `qColor("eaffdc")` → `"e3eae2"` (дважды) и последний `qColor("40a7e3")` → `qColor("5b7a5e") // pluma: the accent of brand/palette-day.txt`. Точная замена блока `EMBEDDED_CLASSIC`.
- **Проверка.** `test_brand`, `test_damage` (общий для D-023…D-025: `qColor("5288c2")`).
- **Коммит.** `736e7fd`, задача 017.

### D-024. Плитка Tinted и её акцент
- **Что.** Блок `EmbeddedType::Night` того же файла: цвета плитки `485761/5ca7d4/6b808d` → `3a423a/7fa082/5f685f`, акцент `5288c1` → `9dbb9f`. Точная замена `EMBEDDED_NIGHT`.
- **Проверка.** `test_brand` (`qColor("9dbb9f") // pluma`); `DAMAGE`.
- **Коммит.** `736e7fd`, задача 017.

### D-025. Контраст текста на акценте ночной темы (`keepContrast`)
- **Что.** Таблица `result.keepContrast` (стр. 136): пары синих Telegram заменены парами `9dbb9f`/`b2ceb4` → `ffffff` (у Pluma текст на акценте тёмный; тёмный акцент, выбранный пользователем, делает его белым). Убрана закомментированная строка `windowFgActive`. Точная замена `NIGHT_CONTRAST`.
- **Проверка.** Только точностью замены (`PatchError`) и `test_patch`/`test_brand` через прогон патча; отдельного утверждения нет.
- **Коммит.** `736e7fd`, задача 017.

### D-026. Круг под знаком в центре QR-кодов
- **Что.** `QColor(0x40, 0xA7, 0xE3)` → `QColor(0x5B, 0x7A, 0x5E)` в `intro/intro_qr.cpp` (стр. 61, вход по QR) и `boxes/connection_box.cpp` (стр. 158, QR прокси). Точные замены.
- **Проверка.** `test_brand`; `DAMAGE`: без комментария `// Default windowBgActive.`.
- **Коммит.** `736e7fd`, задача 017.

### D-027. Цвета-идентичности людей: синий → шалфей, бирюзовый → teal во всех темах
- **Что и зачем.** Telegram даёт пользователю/чату один из семи цветов по id (`id % 7`: 0 красный, 1 оранжевый, 2 фиолетовый, 3 зелёный, 4 бирюзовый, 5 синий, 6 розовый) для буквенного аватара (градиент), имени в группах и полос ответов/превью. Синий — слот 4 палитры (`historyPeer4*`), бирюзовый — слот 7. По `IDENTITY_COLORS`:
  - `historyPeer4NameFg`: светлые `#4f6e52`, тёмные `#9dbb9f`;
  - `historyPeer4UserpicBg` `#5caffa` → `#7fa082`, `historyPeer4UserpicBg2` `#408acf` → `#5b7a5e`;
  - `historyPeer7NameFg`: светлые `#1f8a80`, тёмные `#53ccc6` (teal ночного Android-клиента Telegram);
  - `historyPeer7UserpicBg` `#5bcbe3` → `#5bcbc4`, `historyPeer7UserpicBg2` `#359ad4` → `#2c9c98`.
  Остальные пять цветов и цвета от 7 (сервер, `help.getPeerColors`) остаются Telegram. Следуют им: иконки сессий в «Устройствах», заглушка фото, картинка ссылки на папку, иконки фильтров папок, бусты, аватары «Избранного»/ответов/заметок в Day, Night и базах (их `historyPeerSavedMessagesBg2` ссылается на синий слот), `st::colorIndexBlue` (на деле бирюзовый, id 4) и др. — полный список в комментарии `IDENTITY_COLORS`.
- **Где.** Шесть тем (`IDENTITY_THEMES`): `colors.palette` (lib_ui), `night.tdesktop-theme`, `day-blue.tdesktop-theme`, `night-green.tdesktop-theme`, `day-custom-base.tdesktop-theme`, `night-custom-base.tdesktop-theme`. Регулярное выражение `^ключ: <значение Telegram>( | fallback)?;` должно совпасть ровно раз; значение Telegram — общее или своё у темы (например имя бирюзового `#2996ad` в светлых, `#62d4e3` в Tinted, `#57c9e0` в Night). Четыре zip-темы закреплены SHA-256 (`TELEGRAM_THEMES`) и пишутся заново с изменённым только `colors.tdesktop-theme`.
- **Проверка.** `verify_brand()`: в каждой теме каждый ключ разрешается в значение Pluma (или остаётся Telegram, где значение `None`); `BrandTest.test_identity_tables`, `test_identity`, `test_with_colors`; `UpstreamTest.test_people_colours`, `test_people_colours_are_verified`, `test_people_colours_kept`; `test_changed_binary_files`; `DAMAGE`: `historyPeer7NameFg: #2996ae`.
- **Если апстрим сдвинет.** Иное значение или изменённая zip-тема → `PatchError`.
- **Поведение официального клиента.** Синий и бирюзовый Telegram. Значения взяты из Android Pluma (утверждены владельцем); `#53ccc6` в тёмных — решение на подтверждение (задача 020).
- **Коммиты.** `831289b` (2026-10-31), `ff05bde` (2026-10-31: тёмные имена бирюзового тоже teal, исключение `historyPeer7NameFg` из `KEPT_BLUE` убрано), задача 020.

### D-092. Знак подтверждения (`user.verified`) в цветах Pluma (задача 080)
- **Что и зачем.** Служебный аккаунт Pluma получает флаг `verified`; клиент рисует знак подтверждения Telegram (розетка с галочкой) той же формы, но в цветах Pluma. Правок исходников и картинок нет: знак окрашивается палитрой, а её уже перекрашивают D-021, D-022 и D-025. Правка — итоговая проверка `verify_verified_badge()` (из `verify_brand()`), которая держит эти цвета при любом обновлении апстрима. Таблица `VERIFIED_BADGE` (Classic / Tinted): розетка `dialogsVerifiedIconBg`, `dialogsVerifiedIconBgOver`, `profileVerifiedCheckBg` — акцент `#5b7a5e` / `#9dbb9f`; галочка `dialogsVerifiedIconFg`, `dialogsVerifiedIconFgOver`, `profileVerifiedCheckFg` — текст на акценте `#ffffff` / `#131513`; выбранная строка списка чатов: розетка `dialogsVerifiedIconBgActive` белая, галочка `dialogsVerifiedIconFgActive` цвета строки `#5b7a5e` / `#2c3a2d`.
- **Где рисуется.** Все места берут эти ключи: список чатов и поиск (`dialogs.style`: `dialogsVerifiedIcon`, `…Over`, `…Active`; `dialogs_layout.cpp`, `dialogs_inner_widget.cpp`), шапка чата (`history_view_top_bar_widget.cpp`), списки участников и выбора людей (`peer_list_box.cpp`), профиль (`info.style`: `infoVerifiedStar`, `infoVerifiedCheck`, `infoPeerBadge`; `info_profile_badge.cpp`), «Настройки» (`settings.style`), окно веб-приложения бота (`attach_bot_webview.cpp`), панель эмодзи-статуса (`info_profile_emoji_status_panel.cpp`). Иконки `profile_verified_star/check`, `dialogs/dialogs_verified_star/check` — одноцветные маски, их цвет задаёт стиль. Картинки `Resources/art/verified_bg.webp`, `verified_fg.webp` апстрима ничем не используются и в сборку не входят.
- **Апстрим / официальный.** `colors.palette` (lib_ui) v7.4.1: `dialogsVerifiedIconBg: windowBgActive`, `dialogsVerifiedIconFg: windowFgActive`, `profileVerifiedCheckBg/Fg` — те же; `…Over` ссылаются на обычные, `…BgActive: dialogsTextFgActive`, `…FgActive: dialogsBgActive`. В Tinted (`night.tdesktop-theme`) свои значения: `dialogsVerifiedIconBg`/`…BgOver` `#6ab3f3`, `dialogsVerifiedIconFg` `#17212b`, `profileVerifiedCheckFg` `#ffffff`; их меняет `brand/palette-night.txt`. То есть Telegram рисует знак акцентом темы; Day (`day-blue`), Night (`night-green`) и базы тем чата остаются темами Telegram (D-027), и знак в них — их акцент, как у Telegram. Профиль со своим цветом (коллекционный подарок, цвет профиля) рисует знак белым с галочкой цвета профиля (`infoColoredPeerBadge`, `info_profile_top_bar.cpp`), как Telegram, — единственное допустимое исключение `VERIFIED_ON_COVER`. Выбор акцента в «Настройках чатов» перекрашивает знак вместе с акцентом, как в Telegram; контраст галочки в Tinted — `keepContrast` (D-025).
- **Проверка.** `verify_verified_badge()`: в Classic и Tinted каждый ключ `VERIFIED_BADGE` после разрешения ссылок равен значению таблицы; каждая иконка `*_verified_star`/`*_verified_check` во всех `*.style` исходников окрашена ключом таблицы (или `groupCallMembersFg` только в `info_profile_top_bar.style`); хотя бы одна такая иконка есть. `BrandTest.test_verified_badge_table` (розетка — `windowBgActive` палитр, галочка — текст на акценте, ни одного синего), `BrandTest.test_verified_badge` (проверка на синтетическом дереве: ссылка разрешается; другой цвет в любой теме, пропавший ключ, чужой ключ в стиле, цвет обложки в другом файле, ни одной иконки — `PatchError`); `UpstreamTest.test_verified_badge` (значения в шести темах: Classic и Tinted — Pluma, четыре темы Telegram не тронуты; `keepContrast` Tinted; порча пропатченных `colors.palette` и `night.tdesktop-theme` останавливает `verify()`). `DAMAGE` (3): `dialogsVerifiedIconBg: #8a5cf5` в палитре (не синий — видит только эта проверка), `activeButtonBg` у розетки в `dialogs.style`, `windowFgActive` у галочки в `info.style`. Без вызова проверки все пять порч проходят (проверено). Всего тестов 111, все проходят (`python3 -I -m unittest discover -s ci -p '*_test.py'`, апстрим v7.4.1).
- **Если апстрим сдвинет.** Новый цвет знака в палитре или теме, новая иконка знака в стиле с другим ключом, переименованные иконки → `PatchError`; сверить с новой версией и обновить `VERIFIED_BADGE`.
- **Решение на подтверждение.** Знак в Day, Night и базах остаётся акцентом этих тем Telegram (синий, бирюзовый), как и весь их акцент; в цвета Pluma он переходит вместе с темой, если её перекрасят.
- **Коммит.** Ветка `task/080-verified-badge` репозитория `pluma-desktop`, не закоммичено.

### D-094. Статус служебного аккаунта: «service account» вместо «support» (задача 080)
- **Статус.** Ветка `task/080-service-account` репозитория `pluma-desktop` (от `origin/main` `82c9a55`), не закоммичено, не влито, не выпущено (2026-11-11).
- **Что и зачем.** Решение владельца 2026-11-11: аккаунт сервера (`@support`, `user.support = true`, без статуса «в сети») там, где у человека «был(а) в сети», показывает «service account» — не «support» Telegram и не «service notifications». Текст — ключ локализации во всех языках, не литерал.
- **Где** (`service_account()` в `ci/patch.py`; апстрим v7.4.1, `157f5cfc`):
  - `Telegram/Resources/langs/lang.strings`: `"lng_status_support" = "support";` → `"lng_status_support" = "service account";` (`SERVICE_ACCOUNT_OLD` → `SERVICE_ACCOUNT_NEW`). Это встроенный английский; исходники не правятся.
  - Остальные языки (и английский пакет тоже: tdesktop запрашивает облачный пакет `en` и на языке по умолчанию — `Instance::cloudLangCode`, `lang_instance.cpp:324`; `CloudManager::requestLangPackDifference`, `lang_cloud_manager.cpp:215`) приходят с сервера: `pkg/langpack/override.json` серверного репозитория, пакет `tdesktop`, ключ `lng_status_support`, 37 языков. Без этой записи на сервере языковой пакет вернёт слово Telegram («поддержка»).
- **Кто получает текст.** Ключ читает только `Data::OnlineTextSpecial` (`data/data_peer_values.cpp:54`), дважды: для `user->isSupport()` (строка 57) и для `user->isServiceUser()` (строка 67; `PeerData::isServiceUser`, `data_peer.h:295` — пользователь с id, кратным 1000). Оба случая теперь «service account» — согласованно, отдельного ключа нет. Аккаунт служебных уведомлений (`isNotificationsUser`, `lng_status_service_notifications`) не тронут.
- **Где рисуется.** Всё, что берёт статус через `Data::OnlineText` / `Data::OnlineTextFull`: шапка чата (`history_view_top_bar_widget.cpp:1937`), профиль (`info_profile_status_label.cpp:141`), списки людей (`peer_list_box.cpp:727`), предпросмотр чата (`history_view_chat_preview.cpp:238`), короткая карточка (`prepare_short_info_box.cpp:257`), «Настройки → Информация» (`settings_information.cpp:252`).
- **Апстрим без правки.** «support» в этих местах; у остальных языков — перевод Telegram из облачного пакета.
- **Проверка.** `verify_service_account()`: в `lang.strings` ключ один и его текст — «service account»; в исходниках ключ встречается только в двух ветках `OnlineTextSpecial` (`SERVICE_ACCOUNT_USES`), по разу. `ServiceAccountTest` (6 тестов), `UpstreamTest.test_service_account`; три порчи в `DAMAGE` (строка `lang.strings` и обе ветки).
- **Если апстрим сдвинет.** Другой текст ключа, ключ для другого рода аккаунта или в новом месте → `PatchError` с именем файла: прочитать новое место и решить, годится ли там «service account».
- **Замечено, не исправлено.** `edit_participant_box.cpp:198, 337` (окно прав участника) берёт `Data::OnlineText(_user->lastseen(), …)` мимо `OnlineTextSpecial`: служебный аккаунт там показал бы «был(а) давно», как и в Telegram. Пользователь Pluma с id, кратным 1000, получит статус «service account» (в апстриме — «support»): выдаёт ли сервер такие id, не проверялось.
- **Не проверено.** Компиляция и окно клиента; сверка с сервером (импорт пакета с `override.json`).

### D-095. Расшифровка голосовых и кружков — апстрима; не на сообщениях «на один раз» (задача 080)
- **Статус.** Ветка `task/080-service-account`, не закоммичено, не выпущено (2026-11-12).
- **Что и зачем.** Сервер расшифровывает голосовые и кружки всем без ограничений (решение владельца 2026-11-12, ADR 0041), поэтому кнопка расшифровки снова как в апстриме (скрытие из D-084 снято). С Premium клиент не ограничивает длину (`history_view_transcribe_button.cpp:381-386`). На сообщениях «на один раз» и самоуничтожающихся кнопки нет: апстрим не создаёт её для медиа с ttl, а у сообщения «на один раз» ttl = `kTimeToLiveSingleView` (`data_media_types.h:211`, из `vttl_seconds`, `history_item.cpp:461`); сервер такие сообщения тоже не расшифровывает.
- **Где** (`TRANSCRIBE_TTL_CHECKS`, `TRANSCRIBE_BUTTONS` в `ci/patch.py`; только проверка, исходники не правятся):
  - `history_view_document.cpp:501-511` (`Document::countOptimalSize`): условие целиком, с `(media && media->ttlSeconds())` → `voice->transcribe = nullptr`;
  - `history_view_gif.cpp:2730-2733` (`Gif::ensureTranscribeButton`): кнопка только при `(!media || !media->ttlSeconds())`;
  - все места создания `TranscribeButton`: `history_view_document.cpp:516`, `history_view_gif.cpp:2740` и `history_view_message.cpp:7314` (кнопка summary текста, не аудио). Других нет.
- **Что сломается при обновлении апстрима.** Если апстрим изменит любое из двух условий или место создания кнопки, `transcription()` остановит патч (`expect`), `verify_transcription()` — проверку. Если апстрим создаст кнопку в любом другом исходнике (новая поверхность без условия ttl), `verify_transcription()` остановит проверку с именем файла. Место нужно перечитать и, если кнопка показывается на «на один раз», закрыть правкой.
- **Как проверяется.** `transcription`, `verify_transcription`, `TranscriptionTest` (в т. ч. `test_another_button`), `UpstreamTest.test_transcribe_button`, порча якорей и мест создания в `DAMAGE`. Сборка и окно клиента не проверены.

### D-028. Буквенные аватары HTML-экспорта
- **Что.** В `Telegram/Resources/export_html/css/style.css` правила `.color_blue,\n.userpic4,\n.media_audio_file .fill,\n.media_voice_message .fill { background-color: #4f9cd9; }` и `.color_sea,\n.userpic7,\n.media_location .fill,\n.media_video .fill { background-color: #47bcd1; }` теряют `.userpic4`/`.userpic7`, а после них добавлены `.userpic4 { background-color: #6d8d70; /* pluma */ }` и `.userpic7 { background-color: #44b4ae; /* pluma */ }` — середина градиента Pluma (`export_userpic`). Иконки медиа, делившие правило, остаются цвета Telegram.
- **Проверка.** `verify_brand()`: `.userpicN` в единственном правиле с этим цветом; `DAMAGE`: `.media_audio .fill`.
- **Коммит.** `831289b`, задача 020.

### D-029. Служебный аккаунт рисуется по своему фото, а не логотипом приложения
- **Что и зачем.** В `PeerData` удалена ветка `} else if (isNotificationsUser()) { static auto result = Window::LogoNoMargin().scaledToWidth(…); return &result; }`. Сервер даёт аккаунту 777000 фото (`pluma-admin service-photo`), до загрузки — буква. Апстрим рисовал логотип, а список чатов держал закэшированный логотип поверх загруженного фото (кэш перерисовывается только после буквы).
- **Где.** `Telegram/SourceFiles/data/data_peer.cpp` (стр. 443), точная замена.
- **Проверка.** `test_brand` (нет `isNotificationsUser()`); `DAMAGE`: `Window::Logo()`.
- **Поведение официального клиента.** Telegram рисует логотип (у служебного аккаунта Telegram фото нет — не проверено).
- **Коммит.** `deef719` (2026-10-29), задача 017.

### D-030. В «Настройках» нет FAQ, Telegram Features и Ask a Question
- **Что и зачем.** Тело `BuildHelpSection(SectionBuilder &builder)` → `Q_UNUSED(builder);`. Они ведут на страницы и поддержку Telegram (`help.getSupport` сервер не обслуживает).
- **Где.** `Telegram/SourceFiles/settings/sections/settings_main.cpp`, `replace_body` от `void BuildHelpSection(SectionBuilder &builder) {\n` (стр. 574); `must_contain`: `OpenFaq(controller);`, `OpenFeatures(controller);` (с 7.4.1, было `lng_telegram_features_url`), `OpenAskQuestionConfirm(controller);`.
- **Ссылки (задача 074).** `HELP_ROUTES`: из `core/deep_links/deep_links_settings.cpp` убраны маршруты `settings/faq`, `settings/ask-question`, `settings/features` и функция `ShowFaq` — `plm://settings/faq` и т. п. вели туда же, минуя `BuildHelpSection` (`features` — новый с 7.4; `faq` и `features` работали без сессии). Без маршрута ссылка получает обычный ответ роутера на незнакомый путь (`Result::Unsupported`, тост апстрима). Поиск по настройкам не задет.
- **Проверка.** `test_brand`; `DAMAGE`: `OpenAskQuestion(controller)`; `verify_help_and_gifts()` — вызовы `OpenFaq`, `OpenFeatures`, `OpenAskQuestionConfirm` есть только в `settings_main.{cpp,h}` (`HELP_OPENERS_KEPT`); `test_help_and_gift_links`.
- **Коммит.** `a1fa34a` (2026-10-29), задача 017; маршруты — `5dcc340`, задача 074.

### D-031. Нет FAQ в настройках экрана входа
- **Что.** Удалены `Ui::AddDivider`, `Ui::AddSkip` и кнопка `tr::lng_settings_faq()` с `OpenFaq(nullptr);`.
- **Где.** `Telegram/SourceFiles/settings/settings_intro.cpp` (около стр. 113), точная замена блока.
- **Проверка.** `test_brand` (нет `OpenFaq`); `DAMAGE`: `OpenFaq({})`.
- **Коммит.** `a1fa34a`, задача 017.

### D-032. Нет FAQ в «О программе»
- **Что.** Удалена функция `Text3()` (`replace_block` от `rpl::producer<TextWithEntities> Text3() {\n` до `}\n\n`, `must_contain`: `telegramFaqLink()`) и её вызов `\taddText(Text3());\n`.
- **Где.** `Telegram/SourceFiles/boxes/about_box.cpp` (стр. 57 и 128).
- **Проверка.** `test_brand` (нет `Text3`); `DAMAGE`: `addText(Text3(), true)`.
- **Коммит.** `a1fa34a`, задача 017.

### D-033. Подвал главного меню без ссылки на desktop.telegram.org
- **Что.** `_telegram->setMarkedText(tr::link(u"Telegram Desktop"_q, u"https://desktop.telegram.org"_q));` → `_telegram->setMarkedText(TextWithEntities{ u"Pluma"_q });`.
- **Где.** `Telegram/SourceFiles/window/window_main_menu.cpp` (стр. 386–387), точная замена.
- **Проверка.** `test_brand`; `DAMAGE`: другой URL.
- **Сверка клиентов (задача 020).** Ссылки на сайты клиентов Telegram в других текстах Desktop остаются — открытый перекос.
- **Коммит.** `a1fa34a`, задача 017.

### D-034. Заблокированный номер: без «Help», писавшего на login@stel.com
- **Что.** Удалена `SendToBannedHelp` (`replace_block` от `namespace {\n\nvoid SendToBannedHelp(` до `} // namespace\n\n`, `must_contain`: `"login@stel.com"`); тело функции показа (`replace_body` от `\t\tconst QString &phone) {\n`, `must_contain`: `SendToBannedHelp(phone);`) → `controller->show(Ui::MakeInformBox(tr::lng_signin_banned_text()), Ui::LayerOption::CloseOther);`.
- **Где.** `Telegram/SourceFiles/boxes/phone_banned_box.cpp` (стр. 22, 63).
- **Проверка.** `test_brand`; `DAMAGE`: `recover@telegram.org`.
- **Сверка клиентов (задача 020).** Письма в поддержку Telegram с экранов входа убраны только в Desktop; Android и iOS оставляют.
- **Коммит.** `a1fa34a`, задача 017.

### Идентичность приложения (сосуществование с Telegram Desktop)

Значения — `config/app.env` (D-047). Смена любого после выпуска делает приложение для системы другим (новая папка данных, новые ярлыки).

### D-035. Свой GUID приложения (Windows, ключ удаления)
- **Что.** Регулярное выражение `constexpr auto AppId = "\{[0-9A-F-]{36}\}"_cs;` → `"{BB4EA67A-F90A-4B50-B202-49660CE32557}"_cs; // pluma: Pluma's own`.
- **Где.** `Telegram/SourceFiles/core/version.h` (стр. 21), `sub`, 1 совпадение.
- **Проверка.** `test_patch`; `Config` отвергает GUID Telegram Desktop (`TELEGRAM_GUIDS`) и совпадающие GUID.
- **Апстрим до правки.** `{53F49750-6209-4FBF-9CA8-7A333C87D1ED}`.
- **Коммит.** `9cbdbf0`, задача 006.

### D-036. Нет старой папки для переноса данных
- **Что.** `constexpr auto AppNameOld = "Telegram Win (Unofficial)"_cs;` → `"Pluma"_cs; // pluma: no older folder to move data from`.
- **Где.** `version.h` (стр. 22), точная замена.
- **Проверка.** `verify()`: в `version.h` нет `Unofficial`.
- **Коммит.** `9cbdbf0`, задача 006.

### D-037. Имя приложения и файла
- **Что.** `AppName = "Telegram Desktop"_cs` → `"Pluma"_cs`; `AppFile = "Telegram"_cs` → `"Pluma"_cs`. С `AppName` меняется папка данных: `%APPDATA%\Pluma` или переносная рядом с `Pluma.exe`, `~/Library/Application Support/Pluma`.
- **Где.** `version.h` (стр. 23–24), точные замены.
- **Проверка.** `verify()` (`AppName = "Pluma"`, нет `"Telegram Desktop"`, `"Telegram"_cs`); `test_patch`; `DAMAGE`: `"Telegram"_cs`.
- **Коммит.** `9cbdbf0`, задача 006.

### D-038. Свой GUID блокировки единственного экземпляра
- **Что.** `static const char *gGuidStr = "{87A94AB0-E370-4cde-98D3-ACC110C5967D}";` → `"{BC9AF030-72DA-400E-8363-5E5CC0C05F70}"; // pluma: Pluma's own`.
- **Где.** `Telegram/SourceFiles/config.h` (стр. 37), точная замена.
- **Проверка.** `verify()`; `test_patch`; `DAMAGE`: GUID в верхнем регистре.
- **Коммит.** `9cbdbf0`, задача 006.

### D-039. Имя приложения Qt (папка данных Linux)
- **Что.** `QApplication::setApplicationName(u"TelegramDesktop"_q);` → `u"Pluma"_q` → `~/.local/share/Pluma`.
- **Где.** `Telegram/SourceFiles/core/launcher.cpp` (стр. 339), точная замена.
- **Проверка.** `verify()`; `DAMAGE`: `u"Telegram"_q`.
- **Коммит.** `9cbdbf0`, задача 006.

### D-040. ID приложения Linux (Wayland app_id, D-Bus, .desktop)
- **Что.** `\t\treturn u"org.telegram.desktop"_q;\n` → `chat.pluma.desktop`; `\t\t\treturn u"org.telegram.desktop._%1"_q.arg(\n` → `chat.pluma.desktop._%1`.
- **Где.** `Telegram/SourceFiles/platform/linux/specific_linux.cpp` (стр. 744, 740), точные замены. Остальные упоминания `org.telegram.desktop` в файле (ресурс `:/misc/org.telegram.desktop.desktop`, удаление старых файлов) не трогаются.
- **Проверка.** `verify()` (`return u"chat.pluma.desktop"_q;`, нет `return u"org.telegram.desktop`); `test_patch`; `DAMAGE`: `org.telegram.Desktop`.
- **Коммит.** `9cbdbf0`, задача 006.

### D-041. Linux: не смотреть в `~/.TelegramDesktop`
- **Что.** Тело `psAppDataPath()` → `return QStandardPaths::writableLocation(QStandardPaths::AppLocalDataLocation) + '/';`.
- **Где.** `specific_linux.cpp`, `replace_body` от `QString psAppDataPath() {\n` (стр. 687); `must_contain`: `u"/.TelegramDesktop/"_q`, `AppLocalDataLocation`.
- **Апстрим до правки.** Если есть `~/.TelegramDesktop/tdata/settings{0,1,s}`, данные берутся оттуда (старый Telegram Desktop).
- **Проверка.** `verify()` (нет `/.TelegramDesktop/`); `DAMAGE`: `/.telegram-desktop/`.
- **Коммит.** `9cbdbf0`, задача 006.

### D-042. Файл `.desktop`
- **7.4.1 (задача 074).** В `MimeType` апстрима добавлен `x-scheme-handler/ton`: Pluma объявляет только `plm`, как и в `Telegram.plist` (`<string>ton</string>` убран вместе с `tg`/`tonsite`) и в `RegisterUrlScheme` (`.protocol = u"ton"_q` в `must_contain`, тело заменяется целиком).
- **Что.** В `lib/xdg/org.telegram.desktop.desktop` 10 точных замен: `Name=Telegram` → `Name=Pluma`; `TryExec=Telegram` → `TryExec=Pluma`; `Exec=Telegram -- %U` → `Exec=Pluma -- %U`; `Icon=org.telegram.desktop` → `Icon=chat.pluma.desktop`; `StartupWMClass=TelegramDesktop` → `StartupWMClass=Pluma`; `MimeType=x-scheme-handler/tg;x-scheme-handler/tonsite;` → `MimeType=x-scheme-handler/plm;`; `Keywords=tg;chat;im;messaging;messenger;sms;tdesktop;` → `Keywords=chat;im;messaging;messenger;`; строка `DBusActivatable=true` удалена (с приложением не идёт D-Bus service file); `Exec=Telegram -quit` → `Exec=Pluma -quit`; `Name=Quit Telegram` → `Name=Quit Pluma`. Упаковка кладёт его как `Pluma/chat.pluma.desktop.desktop` (D-063).
- **Проверка.** `verify()` (нет `Telegram`, `x-scheme-handler/tg`, `tonsite`); `verify_brand()` (`MimeType=x-scheme-handler/plm;`); `test_patch`; `DAMAGE`: `Name=Telegram Desktop`, `MimeType` без `tonsite`.
- **Коммиты.** `9cbdbf0` (в нём `MimeType` удалялся), `7e6c8d6` (`MimeType` → `plm`), задачи 006 и 017.

### D-043. Windows: ярлыки `Pluma.lnk`
- **Что.**
  - `windows_app_user_model_id.cpp`: `u"Telegram.lnk"_q` → `u"Pluma.lnk"_q` (2 раза); `const auto installed = u"Telegram Desktop/Telegram.lnk"_q;` → `u"Pluma/Pluma.lnk"_q`; `const auto old = u"Telegram Win (Unofficial)/Telegram.lnk"_q;` → `u"Pluma/Pluma.lnk"_q`.
  - `specific_win.cpp`: `"\\Telegram.lnk";` → `"\\Pluma.lnk";` (2 раза: рабочий стол пользователя и общий).
  Ярлыки меню «Пуск», автозапуска, «Отправить», рабочего стола.
- **Где.** `Telegram/SourceFiles/platform/win/windows_app_user_model_id.cpp`, `platform/win/specific_win.cpp` (стр. 325, 328), точные замены.
- **Проверка.** `verify()` (нет `Telegram.lnk`); `test_patch` (2 × `"Pluma.lnk"_q`); `DAMAGE`: `Telegram Desktop.lnk` в обоих файлах.
- **Коммит.** `9cbdbf0`, задача 006.

### D-044. Windows: сведения о версии exe
- **Что.** `VALUE "FileDescription", "Telegram Desktop"` и `VALUE "ProductName", "Telegram Desktop"` → `"Pluma"`; `VALUE "CompanyName", "Telegram FZ-LLC"` → `"Pluma"`.
- **Где.** `Telegram/Resources/winrc/Telegram.rc` (стр. 63 и рядом), точные замены.
- **Проверка.** `verify()` (нет `Telegram FZ-LLC`, `Telegram Desktop`); `DAMAGE`.
- **Коммит.** `9cbdbf0`, задача 006.

### D-045. macOS: bundle ID
- **Что.** `set(bundle_identifier "com.tdesktop.Telegram$<$<CONFIG:Debug>:Debug>")` → `"chat.pluma.desktop$<$<CONFIG:Debug>:.debug>"`; `set(bundle_identifier "com.tdesktop.Telegram")` → `"chat.pluma.desktop"`.
- **Где.** `Telegram/CMakeLists.txt` (стр. 2278, 2280), точные замены.
- **Проверка.** `verify()`; `test_patch`; `DAMAGE`; упаковка сверяет `CFBundleIdentifier` с `PLUMA_APP_ID` (D-063).
- **Коммит.** `9cbdbf0`, задача 006.

### D-046. macOS: имя в Info.plist
- **Что.** `CFBundleName` `@output_name@` → `Pluma`; `CFBundleGetInfoString` `Telegram Desktop messaging app` → `Pluma`.
- **Где.** `Telegram/Telegram.plist` (стр. 17 и далее), точные замены.
- **Проверка.** `verify()` (нет `Telegram Desktop`); `test_patch`.
- **Известно (задача 006).** Внутри `Pluma.app` исполняемый файл и ресурсы по-прежнему называются `Telegram` (переименовывается только бандл при упаковке).
- **Коммит.** `9cbdbf0`, задача 006.

### D-047. `config/app.env` — значения идентичности
- **Что.** `PLUMA_APP_NAME=Pluma`, `PLUMA_APP_ID=chat.pluma.desktop`, `PLUMA_WINDOWS_APP_USER_MODEL_ID=Pluma.PlumaDesktop`, `PLUMA_WINDOWS_APP_GUID=BB4EA67A-…`, `PLUMA_INSTANCE_GUID=BC9AF030-…`, `PLUMA_TOAST_ACTIVATOR_CLSID=1BE834F0-…`, `PLUMA_API_ID=10003`, `PLUMA_API_HASH=…` (не секрет). Правила в `Config`: имя с заглавной, без «telegram»; reverse-DNS не `org.telegram.`/`com.tdesktop.`; AUMID не `Telegram.`; три разных GUID, не Telegram Desktop.
- **Проверка.** `ConfigTest.test_repository_config`, `test_rejects`.
- **Коммит.** `9cbdbf0`, задача 006.

---

## Premium и платные функции

Сервер Pluma ставит `premium_purchase_blocked` (`help.getAppConfig`), поэтому `Session::premiumCanBuy()` ложно (`main/main_session.cpp:372`).

### D-048. Баннер дней рождения контактов: без Premium, нажатие открывает чат
- **Что и зачем.** Четыре точные замены в `Telegram/SourceFiles/dialogs/suggestions/suggestion_birthday_contacts.cpp` (`BIRTHDAY_BANNER`):
  1. `#include "boxes/star_gift_box.h"` → `#include "boxes/peer_list_controllers.h"`;
  2. `bool Available(const Context &context)` (стр. 32): убрано условие `session->premiumCanBuy() &&` — баннер показывается всем, если сервер держит подсказку `BIRTHDAY_CONTACTS_TODAY`; перед функцией добавлен класс `BirthdayContactsController : ContactsBoxController` (строки только для пользователей из списка; без search controller поиск фильтрует по имени и не шлёт `contacts.search`);
  3. колбэки (стр. 59–): нажатие при одном имениннике — `controller->showPeerHistory(first)` вместо `Ui::ShowStarGiftBox`, при нескольких — `PeerListBox` с `BirthdayContactsController`, заголовком `tr::lng_gift_subtitle_birthdays()` («Birthdays») и кнопкой `tr::lng_close()` вместо `Ui::ChooseStarGiftRecipient`; закрытие по-прежнему `promo->dismiss(kSugBirthdayContacts…)`, но без тоста `lng_dialogs_suggestions_birthday_contact_dismiss` («подарок можно отправить позже»);
  4. подпись: `lng_dialogs_suggestions_birthday_contact(s)_about` («Send them a Gift.») → `tr::lng_context_send_message` («Send message»).
  Когда показывается и как выглядит — как у апстрима. Решение владельца — вариант А (задача 020).
- **Проверка.** `UpstreamTest.test_birthday_banner` (тексты кода, отсутствие `ShowStarGiftBox`/`ChooseStarGiftRecipient`/тоста, ключи `lang.strings` без слова gift); `DAMAGE`: `premiumPossible()`, `ChooseStarGiftRecipient(controller, users)`, `birthday_gift_about`, `birthday_contacts_dismiss`. В `verify()` проверки нет.
- **Если апстрим сдвинет.** Любое изменение четырёх фрагментов → `PatchError`.
- **Апстрим до правки / официальный клиент.** Баннер только тем, кто может купить Premium; нажатие открывает окно подарка. В Telegram Premium продаётся, так что баннер ведёт к подарку. Telegram сам снимает `BIRTHDAY_CONTACTS_TODAY` после подарка (core.telegram.org/api/config, по записи задачи 020); у нас — до закрытия.
- **Зависимости на сервере.** `contacts.getBirthdays` (пользователи с флагом `contact`), `help.getPromoData`, `help.dismissSuggestion` (задача 020).
- **Коммит.** `2f6fbbe` (2026-10-31), задача 020.

### D-049. Кнопка подарка в чате — только когда Premium продаётся
- **Что.** В `HistoryWidget::refreshSendGiftToggle` после `\t\t&& !user->isBot()\n` вставлено `\t\t&& session().premiumCanBuy()\n` (перед `&& ((disallowed & Type::SendHide)`).
- **Где.** `Telegram/SourceFiles/history/history_widget.cpp` (стр. 3745), точная замена.
- **Ссылки (задача 074).** `BIRTHDAY_GIFTS`: маршруты `settings/send-gift`, `settings/send-gift/self` (`core/deep_links/deep_links_settings.cpp`) при `!premiumCanBuy()` отвечают `Result::Unsupported`, `ResolvePremiumMultigift` (`core/local_url_handlers.cpp`) — `false`. Были и на старом закреплённом апстриме.
- **Проверка.** `test_birthday_banner`; `DAMAGE`: вставка `isInaccessible()`; `verify_help_and_gifts()` — число открытий окна подарка и проверок в этих файлах задано (новая ссылка останавливает патч); `test_help_and_gift_links`.
- **Апстрим до правки.** Кнопка подарка у поля ввода в день рождения контакта независимо от Premium.
- **Коммит.** `2f6fbbe`, задача 020.

### D-050. Строка дня рождения в профиле — подарок только в день рождения и только при продаже Premium
- **Что.** `const auto disable = !today && user->session().premiumCanBuy();` → `const auto disable = !today || !user->session().premiumCanBuy();`.
- **Где.** `Telegram/SourceFiles/info/profile/info_profile_actions.cpp` (стр. 967), точная замена.
- **Проверка.** `test_birthday_banner`; `DAMAGE`: `premiumPossible()`.
- **Апстрим до правки.** При непродаваемом Premium строка открывала окно подарка (подарки за Stars) в любой день. Теперь как у кнопки подарка верхней панели профиля (`info_profile_top_bar.cpp`) и у Android/Web K.
- **Коммит.** `2f6fbbe`, задача 020.

### D-073. Теги «Избранного» без Premium
- **Что и зачем.** Решение владельца 2026-11-03 (задача 053): теги сообщений в «Избранном» доступны всем, как в Telegram у Premium; Premium в Pluma нет. Сигнала с сервера для тегов клиент не читает: все гейты смотрят на `Session::premium()` (`main/main_session.cpp:345-347`), а `user.premium=true` открыло бы весь Premium. Поэтому одна функция `Main::Session::savedTagsAvailable()` (всегда `true`) подставлена вместо `premium()` только в местах тегов. Шесть точных замен (`SAVED_TAGS` в `ci/patch.py`):
  1. `main/main_session.h:132` — объявление `savedTagsAvailable()` после `premiumCanBuy()`;
  2. `main/main_session.cpp:372-374` — определение после `Session::premiumCanBuy()`, `return true;`;
  3. `window/section_widget.cpp:621-626` (`Window::ShowReactPremiumError`, ветка `reactionsAreTags()`) — добавление и снятие тега через селектор, быструю реакцию и клик больше не показывают окно Premium `TagsForMessages`; вызовы: `history/history_inner_widget.cpp:559,2741`, `history/view/history_view_element.cpp:2738`, `history/view/history_view_list_widget.cpp:201`, `info/saved/info_saved_sublist_inline.cpp:566`;
  4. `history/view/history_view_element.cpp:2714-2722` — клик по тегу на сообщении ищет по тегу (`HashtagClickHandler(Data::SearchTagToQuery(id))`), а не открывает окно Premium;
  5. `history/view/reactions/history_view_reactions_selector.cpp:1535-1545` (`ItemReactionsAbout`) — подсказка над тегами селектора: `lng_add_tag_about` («Tag this message with an emoji for quick search.») вместо `lng_subscribe_tag_about` со ссылкой `internal:about_tags` на окно Premium;
  6. `dialogs/dialogs_search_tags.cpp:92-99` — `Data::AmPremiumValue(&owner->session())` → `rpl::single(owner->session().savedTagsAvailable())`: теги над поиском «Избранного» (в списке чатов, `dialogs/dialogs_inner_widget.cpp:4148`, и в чате, `history/view/controls/history_view_compose_search.cpp:479`) — фильтр по тегу и правое меню с переименованием (`HistoryView::ShowTagInListMenu`, `history/view/history_view_context_menu.cpp`) вместо промо-чипа «Add tags»/«Unlock» (`:126-129`, `:163-174`).
  Меню тега из сообщения (`ShowTagMenu`, `history_view_context_menu.cpp:2385`) своей проверки Premium не имеет. Промо `internal:about_tags` (`core/local_url_handlers.cpp:903-911`) и код промо-чипа остаются в апстриме, но после правки недостижимы. Новых строк нет.
- **Что не открывается (сверено по коду, опоры — `tree.expect`, `SAVED_TAGS_KEPT`).**
  - Число тегов (и реакций) на сообщение: `SentReactionsLimit` (`data/data_message_reactions.cpp:114-120`) у не-Premium берёт `reactions_user_max_default` из appConfig сервера (по умолчанию 1); сервер шлёт 3 — значит, до трёх тегов и трёх реакций, как у Premium в Telegram. Лимит не патчится. `MessageReactions::add` (`:1951-1975`) снимает самый старый свой тег/реакцию сверх лимита.
  - Custom emoji в тегах: `LookupPossibleReactions` (`:234-246`) для тегов даёт `customAllowed = premiumPossible` и в полосе только теги из `Reactions::Type::Tags` (`messages.getDefaultTagReactions`) — при `premium_purchase_blocked=true` custom emoji недоступны, как и прочий Premium.
- **Проверка.** `UpstreamTest.test_saved_tags`: тексты всех шести мест; `savedTagsAvailable` встречается только в этих файлах и по одному разу в каждом гейте; каждый файл отличается от апстрима ровно заменой; `SAVED_TAGS_KEPT` на месте; ключ `lng_add_tag_about` есть во встроенном английском. Без `SAVED_TAGS` тест падает (проверено). `DAMAGE` (8): `premiumCanBuy()` без `const`, тело `premiumCanBuy`, `premiumPossible()` в трёх гейтах, `AmPremiumValue(owner)`, лимит `: 1;`, `customAllowed = true`. В `verify()` нет.
- **Если апстрим сдвинет.** Любое изменение шести фрагментов или опор `SAVED_TAGS_KEPT` → `PatchError`. Новый гейт тегов апстрима патч не заметит — см. п. 13 раздела «Что проверять при обновлении апстрима».
- **Апстрим до правки / официальный клиент.** Не-Premium видит промо-чип, окно Premium `TagsForMessages` при попытке поставить тег или нажать на него и текст-предложение подписки в селекторе.
- **Зависимости на сервере.** appConfig `reactions_user_max_default=3`, `reactions_user_max_premium=3`, `premium_purchase_blocked=true`; `messages.sendReaction`, `messages.getSavedReactionTags`, `messages.updateSavedReactionTag`, `messages.getDefaultTagReactions`, `messages.search` с `saved_reaction`, апдейт `updateSavedReactionTags` (задача 053).
- **Не проверено.** Сборка клиента и поведение на стенде (полная сборка не запускалась; только применение патча к закреплённому апстриму в тестах).
- **Коммит.** Не закоммичено (ветка `task/053-saved-tags`, 2026-11-04), задача 053.

Прочие места Premium/Stars/подарков в Desktop не правятся: их скрывает `premium_purchase_blocked` сервера и поведение апстрима. Тексты «Telegram Premium»/«Telegram Stars» переименованы в D-012, D-013.

---

### D-083. Премиум-стикеры без Premium (задача 058)
- **Статус.** Ветка `task/058-premium-stickers` (`4522de5`), не влита, не выпущена (2026-11-08).
- **Что и зачем.** Премиум-стикеры (видео-миниатюра `"f"`, `data_session.cpp:4003`) отправляются, показываются и предлагаются всем, как с Premium в Telegram; Pluma Premium не продаёт (отчёт владельца 2026-11-07, подтвердить решение). `Main::Session::premiumStickersAvailable()` (`true`) используется только у гейтов стикеров.
- **Где** (`PREMIUM_STICKERS` в `ci/patch.py`):
  - `window/section_widget.cpp:600` (`ShowSendPremiumError`, общий гейт всех путей отправки: история, отложенные, раздел чата, опрос, истории);
  - `chat_helpers/stickers_list_widget.cpp` (`skipPremium` ×6) и `boxes/sticker_set_box.cpp:1112` — стикеры не выпадают из панели и окна набора; `boxes/stickers_box.cpp:2455` (`skipPremium`) — счётчик стикеров набора в окне наборов их учитывает;
  - `data/stickers/data_stickers.cpp:1503` — порядок в подсказках;
  - `boxes/sticker_set_box.{h,cpp}` (`StickerPremiumMark`, новый параметр `unlocked`), `stickers_list_widget.cpp:250`, `field_autocomplete.cpp:1054`, `sticker_set_box.cpp:1076` — звезда вместо замка на стикерах; панель эмодзи (`emoji_list_widget.cpp:511`) и подарки не меняются;
  - `history/history_item.cpp:788`, `data/data_media_types.cpp:1092` — своя копия отправленного и пересланного стикера играет эффект.
- **Не правится.** Эффект у получателя (`history_view_sticker.cpp:140`: нет `nopremium` от сервера) и кастомные эмодзи (вопрос владельцу в брифе).
- **Как проверяется.** `UpstreamTest.test_premium_stickers` и порча каждой правки в `DAMAGE` (патч падает с именем файла). `ci/patch_test.py` со `./upstream`: 51 тест, OK. Компиляция (Qt/CMake) и проверка в клиенте не делались.

### D-091. Нет ИИ-редактора сообщений (задача 079)
- **Статус.** Ветка `task/079-remove-ai-editor` pluma-desktop, не закоммичено, не влито (2026-11-11).
- **Что и зачем.** Решение владельца 2026-11-11 (задача 079): у Pluma нет языковой модели, поэтому ИИ-редактор сообщений (переписать, исправить, сменить стиль, перевести набранный текст; `messages.composeMessageWithAI`, `messages.composeRichMessageWithAI`, `aicompose.*`) не предлагается ни в одном клиенте. Сервер их не обслуживает: `messages.composeRichMessageWithAI` отвечает `ErrEnterpriseIsBlocked` (`app/bff/messages/internal/core/messages.composeRichMessageWithAI_handler.go`), а служба `RPCAiComposeTone` (`messages.composeMessageWithAI`, `aicompose.*`) не маршрутизирована в `session.yaml`, и прокси отвечает `ERR_ENTERPRISE_IS_BLOCKED`. В tdesktop это `ComposeAiBox` и `CreateAiBox`.
- **Где** (`NO_AI_EDITOR_EDITS`, `no_ai_editor()` в `ci/patch.py`; апстрим v7.4.1, `157f5cfc`):
  - `ui/controls/compose_ai_button_factory.cpp`, `HasEnoughLinesForAi`: `if (true // pluma … || HideAiButtonOption.value() || …)` → всегда false. От неё зависят все кнопки ИИ полей ввода: чат (`history_widget.cpp`), поля других разделов (`history_view_compose_controls.cpp`), подписи файлов, GIF и правки подписи (`SetupCaptionAiButton`, `send_files_box.cpp`). Апстрим делает то же опцией `hide-ai-button` или при пустом списке тонов;
  - `iv/editor/iv_editor_box.cpp`: таблетка ИИ редактора rich не создаётся (`if (false // pluma … && …)`), как при опции `hide-ai-button`;
  - `settings/sections/settings_shortcuts.cpp`: строка «Apply AI style to text» (`ComposeAiApplyInPlace`) убрана из списка сочетаний: стиль для неё выбирается только в редакторе.
- **Апстрим без правки.** Кнопка ИИ появляется с трёх строк текста, если сервер отдал список тонов (`aicompose.getTones`); сервер Pluma его не отдаёт, так что в полях ввода кнопки и раньше не было, но это зависело от сервера. Таблетка ИИ в редакторе rich видна всегда.
- **Как проверяется.** `verify_no_ai_editor`: правки на месте; `Ui::HasEnoughLinesForAi(` вызывается по разу в `history_widget.cpp`, `history_view_compose_controls.cpp`, `send_files_box.cpp`, в фабрике одна проверка; в редакторе rich одно создание таблетки, два `ShowComposeAiBox(`, один `ShowCreateAiBox(`. `NoAiEditorTest`; порча каждого якоря в `DAMAGE` на настоящем апстриме (`UpstreamTest`, 28 тестов OK); файлы — в `lf_only`.
- **Осталось (сознательно).** Опция «Hide AI button» в экспериментальных настройках (ничего не меняет); команда `ai_compose_apply`, если пользователь сам впишет её в `shortcuts-custom.json`, покажет подсказку, что стиль не привязан; ссылки на стиль (`local_url_handlers.cpp`) — ошибка сервера. Экран Premium: `ai_compose` нет в `premium_promo_order`.
- **Не проверено.** Компиляция и окно клиента (CI после пуша).


## Медиа

Кроме параметров звонков (D-093), правок поведения медиа нет. Связанное с медиа: текст кольца вокруг записываемого кружка (D-013, `round_video_recorder.cpp`), фильтр файлов «Pluma sticker (*.tgs)» (D-013, `mime_type.cpp`), аватары HTML-экспорта (D-028). Папка загрузок называется по `AppName` — «Pluma» (задача 020, сверка клиентов).

### D-093. Параметры качества звонка — от сервера, по умолчанию как в Telegram (задача 077, этап 2)
- **Статус.** Ветка `task/080-call-parameters` pluma-desktop (от `origin/main` `3df9681`), не закоммичено, не влито, не выпущено (2026-11-11).
- **Что и зачем.** Качество звонка 1:1 в tgcalls задано литералами, до которых не доходит ни одна настройка (`docs/tasks/077-research/audio.md`, `video.md` серверного репозитория). Сервер кладёт значения в `phoneCall.custom_parameters` (JSON) на каждый звонок; tgcalls уже разбирает его в словарь для своих ключей `network_*`, но tdesktop, в отличие от Android и iOS, его не передавал. Каждый ключ заменяет один литерал там, где tgcalls ставит его сегодня. Ключ отсутствует, не число или вне диапазона сервера (`pkg/phonecalls/parameters.go`) — остаётся значение апстрима, поэтому сервер, который ничего не шлёт, даёт поведение Telegram, и владелец сравнивает (A/B), меняя значения на сервере. Договор — сервера (`pkg/phonecalls/parameters.go`, `docs/ops/calls.md`): кбит/с — 1000 бит/с, целые — числа JSON, флаг — JSON bool, ключа нет или он вне диапазона — поведение апстрима. Свои значения апстрим пишет как кбит × 1024 (`32 * 1024`), поэтому члены движка хранят бит/с. Ключи (первые восемь — как у Android, A-115):

  | Ключ | Telegram (апстрим) | Диапазон | Где действует |
  |---|---|---|---|
  | `audio_ptime_ms` | 60 | 10, 20, 40, 60, 120 | `OutgoingAudioChannel`: `kCodecParamPTime` отправителя |
  | `audio_max_bitrate_kbps` | 32·1024 бит/с | 6–128 | `adjustBitratePreferences`: потолок аудио |
  | `audio_min_bitrate_kbps` | нет (Opus стоит на потолке, min = max, `UpdateAllowedBitrateRange`) | 6–128 | полевое испытание `WebRTC-Audio-Allocation/min:…bps,max:…bps/`, только если не выше потолка |
  | `audio_jitter_min_ms` | 50 | 1–500 | `IncomingV2AudioChannel`: `audio_jitter_buffer_min_delay_ms` получателя |
  | `audio_rnnoise` | выключено | `true`/`false` | APM: RNNoise после классического шумоподавления, как в групповых звонках |
  | `video_max_bitrate_kbps` | 1000·1024 бит/с | 100–20000 | `adjustBitratePreferences`: потолок камеры |
  | `screen_max_bitrate_kbps` | нет (умолчание WebRTC по размеру кадра) | 100–20000 | `adjustBitratePreferences`: потолок экрана |
  | `start_bitrate_kbps` | нет (300 кбит/с WebRTC) | 30–20000 | `CallConfig.bitrate_config.start_bitrate_bps` |
  | `video_fps` | 25 (адаптация), камера снимает 30 | 1–60 | `VideoCaptureInterfaceObject::updateAspectRateAdaptation` → `adaptVideoSource`, когда звонок берёт камеру (`setVideoCapture`), как на iOS (I-119). Действует только на macOS |
  | `screen_fps` | 24 (Windows, Linux), 25 (macOS) | 1–60 | пауза цикла захвата экрана `DesktopSourceRenderer::loop` |
  | `screen_max_size_px` | кадр от 2×1280×720 (macOS 2×1920×1080) делится пополам, меньший идёт целиком | 320–3840 | `SourceFrameCallbackImpl::OnCaptureResult`: больший кадр уменьшается до длинной стороны целиком, меньший идёт как есть, не увеличивается |

  - `video_fps`: на macOS `adaptVideoSource` прореживает 30 кадров камеры (`DarwinInterface.mm:120-121`, `VideoCapturerInterfaceImpl.mm:236`). На Windows и Linux `adaptVideoSource` пустой (`DesktopInterface.cpp:45-46`), камера снимает 30, которые просит у устройства (`VideoCameraCapturer.cpp:21-23`); ключ это не меняет — 30 и есть значение профиля Pluma. Без ключа объект захвата не трогается (25). Частота остаётся на объекте захвата: звонок, переведённый в конференцию, отдаёт ей захват (`calls_call.cpp:448`), и на macOS конференция сохраняет частоту звонка.
  - Экран: захват не принадлежит звонку — tdesktop создаёт его вне звонка и делит в процессе (`calls_instance.cpp:1028-1049`, `Instance::getVideoCapture`). Поэтому движок при создании ставит два ключа экрана на процесс (`SetCallScreenCaptureLimits(this, …)`, 0 — значение апстрима) и снимает их в деструкторе (`ClearCallScreenCaptureLimits(this)`; снять может только звонок, поставивший последним, — под мьютексом). Читают их только захваты экрана звонков (`DesktopCaptureSourceData::followsCallLimits`, его ставят `platform/tdesktop/VideoCapturerInterfaceImpl.cpp` и `platform/darwin/DesktopSharingCapturer.mm`) — на каждом кадре, поэтому показ, начатый до соединения, тоже их получает; превью выбора источника (`desktop_capture_choose_source.cpp`, свои `DesktopCaptureSourceData`) не затронуты. Личный звонок идёт один, и не вместе с групповым (`calls_instance.cpp:705` отвечает «занято», `:346` спрашивает и завершает): экран группового звонка (`calls_group_call.cpp:2903-2906`, тот же захватчик) остаётся у апстрима, а звонок, переведённый в конференцию, отдаёт ей захват со значениями апстрима после своего конца.
- **Где** (`CALL_PARAMETERS_EDITS`, `call_parameters()` в `ci/patch.py`; апстрим v7.4.1 `157f5cfc`, сабмодуль `Telegram/ThirdParty/tgcalls` на `1c236c09`):
  - `Telegram/SourceFiles/calls/calls_call.cpp`, `createAndStartController`, `tgcalls::Config` после `.maxApiLayer`: `.customParameters` из `call.vcustom_parameters()` (`DataJSON.data`), иначе пустая строка, как раньше;
  - `tgcalls/v2/CustomParameters.h`: `getCustomParameterIntOr` (отсутствие, не число, вне диапазона → значение апстрима; так 0 сервера отличается от отсутствия ключа, чего не умеет `getCustomParameterInt`) и `getCustomParameterKbpsAsBps` — тот же текст, что у Android;
  - `tgcalls/v2/InstanceV2Impl.cpp` (движок версий 7, 8, 9, 12, 13; между родными клиентами сервер выбирает 9.0.0): подключения `<cmath>`, `<cstring>`, `<mutex>`, `<set>`, `audio_processing.h`, `desktop_capturer/DesktopCaptureSourceHelper.h`, `rnnoise.h` (под `USE_RNNOISE`, как в групповом движке; `lib_tgcalls.cmake` уже линкует `external_rnnoise`); `PersistentFieldTrials` (WebRTC держит указатель на строку испытаний, `field_trial.cc` `InitFieldTrialsFromString`, поэтому каждая разная строка живёт до конца процесса); `RnnoiseCapturePostProcessor` — RNNoise на 10 мс при 48 кГц, как `AudioCapturePostProcessor` групп (без копирования буфера другой частоты, которое у групп теряет результат: такой буфер проходит без изменений); `OutgoingAudioChannel(… int packetTimeMs)`, `IncomingV2AudioChannel(… int jitterBufferMinDelayMs)` и их два живых вызова; в конструкторе `InstanceV2ImplInternal` параметры читаются до испытаний (`audio_ptime_ms` вне 10, 20, 40, 60, 120 → 60), строка испытаний — та же, что у апстрима, плюс `WebRTC-Audio-Allocation`; `SetCallScreenCaptureLimits`; одна строка лога с числами; `ClearCallScreenCaptureLimits` в деструкторе; `setAdaptationFramerate` в ветке камеры `setVideoCapture`; `callConfig.bitrate_config.start_bitrate_bps`; `SetCapturePostProcessing` при `audio_rnnoise`; потолки в `adjustBitratePreferences`; члены с умолчаниями апстрима после `_customParameters` (и `_videoFps = 0`).
  - `tgcalls/VideoCaptureInterfaceImpl.h`, `.cpp`: метод `setAdaptationFramerate`, член `_adaptationFramerate = 25`; `, 25);` → `, _adaptationFramerate);` в двух вызовах `adaptVideoSource` — тот же текст, что у iOS (файлы на `1c236c09` и на tgcalls iOS 13.2 `c1de0882` совпадают).
  - `tgcalls/desktop_capturer/DesktopCaptureSource.h`: поле `followsCallLimits = false` у `DesktopCaptureSourceData`; `DesktopCaptureSourceHelper.h`: `SetCallScreenCaptureLimits`, `ClearCallScreenCaptureLimits`; `DesktopCaptureSourceHelper.cpp`: `<atomic>`, `<mutex>`, владелец и два `std::atomic<int>`, флаг в `SourceFrameCallbackImpl` и `DesktopSourceRenderer`, масштаб после деления апстрима, пауза цикла по частоте звонка.
  - `tgcalls/platform/tdesktop/VideoCapturerInterfaceImpl.cpp` (Windows, Linux) и `tgcalls/platform/darwin/DesktopSharingCapturer.mm` (macOS): `followsCallLimits = true` у данных захвата экрана.
- **Апстрим без правки.** Opus 60 мс (три кадра по 20 мс, FEC восстанавливает только последние 20 мс потерянного пакета), фиксированные 32 768 бит/с, буфер джиттера от 50 мс, без RNNoise в 1:1, камера до 1 024 000 бит/с и 25 кадров/с на macOS, экран без потолка, 24 кадра/с (macOS 25), экран от 2560 точек по ширине (macOS от 3840) — вдвое меньше, старт 300 кбит/с; `custom_parameters` до tgcalls на Desktop не доходили, поэтому и серверные `network_*` на Desktop не действовали — теперь действуют, как на Android и iOS.
- **Не входит.** Частота камеры на Windows и Linux: устройство открывается на 30 кадрах при включении камеры (`VideoCameraCapturer.cpp:21-23, 127-137`), часто до того, как у звонка есть параметры (камера исходящего видеозвонка включается при наборе), а адаптации на этих платформах нет; значение сервера 30 совпадает. Разрешение камеры (1280×720). TURN через TCP/TLS: в `NativeNetworkingImpl` нет `PROTO_TLS`, а проверка сертификата требует решения (в TL только IP, корней ISRG в сборке нет). Переключатель RNNoise для пользователя, ускорение переключения реле. Движок `InstanceV2ReferenceImpl` (10.0.0, 11.0.0) не правится.
- **Как проверяется.** `verify_call_parameters()`: каждая правка на месте ровно раз и старого текста нет; в `InstanceV2Impl.cpp` один `kCodecParamPTime`, один `audio_jitter_buffer_min_delay_ms`, один `InitFieldTrialsFromString(`, три `->setMaxBitrate(`, один `SetCapturePostProcessing(`, один `bitrate_config`, два `new OutgoingAudioChannel(` (второй — в закомментированном коде апстрима), один `new IncomingV2AudioChannel(`, каждый ключ читается ровно раз; в `calls_call.cpp` один `tgcalls::Descriptor descriptor = {`; в движке по одному `setAdaptationFramerate(`, `SetCallScreenCaptureLimits(`, `ClearCallScreenCaptureLimits(`; в `VideoCaptureInterfaceImpl.cpp` два `adaptVideoSource(`; в `DesktopCaptureSourceHelper.cpp` два `OnCaptureResult(` и один `_scheduler.runDelayed(` — иначе другое место ставит то же значение мимо сервера, `PatchError`. `CallParametersTest`: применение и отказ повторного запуска; `test_defaults_are_upstreams` (умолчание каждого ключа и члена — число апстрима, строка испытаний та же, камера 25 без ключа, экран без пределов; с подменённым умолчанием `audio_ptime_ms` падает — проверено); `test_keys` (ключи — сервера, каждый с диапазоном в комментарии, `audio_ptime_ms` — только значения сервера); `test_screen_limits` (флаг ставят ровно два захватчика экрана, снятие только владельцем, снятие в деструкторе; без правки macOS падает — проверено); изменённый апстрим; проверка; лишнее место; `lf_only`. Порча каждого якоря в `DAMAGE` на настоящем апстриме. Файлы tgcalls добавлены в `SUBMODULE_PATHS`: разреженная выгрузка (`ci/fetch-upstream.sh sparse`) берёт их из сабмодуля на закреплённом коммите. Тестов 122, все проходят (`python3 -I -m unittest discover -s ci -p '*_test.py'` с `./upstream` v7.4.1 и tgcalls `1c236c09`, 2026-11-11).
- **Не проверено.** Компиляция C++ (tdesktop и tgcalls — CI после пуша) и звонок в клиенте; эффект не замерен.

---

## Групповые звонки (задача 094)

Задача 093 (первый этап групповых звонков) клиент не меняла: патчи клиентов в неё не входили. Все правки ниже — задача 094 и ADR 0060 серверного репозитория: каждый групповой звонок сквозной. Ветка `task/094-group-calls-e2e` pluma-desktop поверх v7.4.1 (`157f5cfc`, tgcalls `1c236c09`), три коммита: `60ed541` (2026-11-12: сквозной звонок, только от себя, без RTMP и живых историй, первый отчёт), `d72eedb` (2026-11-12: отчёт `PlumaE2EStatus` v1 и одно правило повторного входа, без записи, цвета звонков), `92ed8df` (2026-11-13: повторы входа по правилу ADR 0060 §5 от 2026-11-13). Таблицы `GROUP_CALLS_E2E_EDITS`, `GROUP_CALLS_E2E_SPANS`, `GROUP_CALLS_E2E_GUARDS`, `GROUP_CALLS_E2E_SOURCES`, `E2E_REJOIN_RULES`, `E2E_STATUS_FIELDS`, `E2E_STATUS_LIMITS`, `CALL_COLORS`, `CALL_COLORS_EDITS` в `ci/patch.py`; описание — README форка, «Every group call end to end» и «Colours of calls».

Общее «не проверено» для D-096…D-101: компиляция и окно клиента (сборочный хост был выключен), живой звонок с SFU и другими клиентами.

### D-096. Каждый групповой звонок сквозной: звонок чата — криптографией конференции (задача 094)
- **Статус.** Ветка `task/094-group-calls-e2e`, не влито, не выпущено (2026-11-13).
- **Что и зачем.** ADR 0060: любой групповой звонок сквозной. Апстрим шифрует только конференции: `conference()` — origin общего звонка или старт конференции (`calls_group_call.cpp:1236-1243`), `public_key`/`block` уходят только при `_e2e` (`:1650-1667`). Звонок группы или канала сохраняет интерфейс и права звонка чата и берёт криптографию конференции (tde2e).
- **Где** (`calls/group/calls_group_call.{h,cpp}` и др.):
  - `GroupCall::e2e()` = `conference() || !videoStream()`: шифрование не зависит от того, что сервер говорит о звонке. Флаг `rtmp_stream` и трансляция в ответе на вход не выводят звонок из шифрования (`:2364-2365`, `data_group_call.cpp:519`), а ответ никогда не читается как трансляция.
  - `initConferenceE2E` — в конструкторе (`:693-698`) и в `startRejoin` (`:1559`); новый ключ в `rejoin(as)`, если старый уже ушёл на сервер (tde2e `Call::create` отвергает использованный ключ, `Call.cpp:608-617`, td `51743df`).
  - Последний блок запрашивается перед каждым входом (`refreshLastBlockAndJoin`, `:1632-1636`); пустая цепочка → нулевой блок (`tde2e_api.cpp:288-296`).
  - Удаление ушедших, как у конференции: `data_group_call.cpp:71-96` и для звонка чата; `trackParticipantsWithAccess` через `lookupReal()` (`:806-820`); подписка на `staleParticipantIds` в `subscribeToReal` → `deleteConferenceCallParticipants(only_left)` (`:822-860`).
  - `data/data_group_call.cpp`, `calls/group/calls_group_members.cpp:553, 1768`: эмодзи ключа над участниками и строки «есть доступ» для звонков чатов. Кнопки «добавить» и «ссылка» (`:1840`) остаются звонка чата.
- **Повторы входа (`CONF_WRITE_CHAIN_INVALID`, правило ADR 0060 §5 от 2026-11-13).** `joinFail` (`:1863-1872`, апстрим повторяет без конца): последний блок читается заново и вход идёт на нём. Отказы идут к `kE2EChainRetries` (10) только подряд на том же последнем блоке (`_e2eChainBlock`, `_e2eChainRefusedOn`) — цепочка стоит; пока она движется (все входят заново после перезапуска SFU, последний из N проигрывает до N − 1 раз подряд, серверный `TestChainJoinsHerd`), вход повторяется до `kE2EChainAttempts` (100) раз. Затем — общая ошибка входа. Счётчики сбрасываются при успешном входе. Повторный вход транспорта (дубль ssrc, `checkGroupCall`) и эти повторы в предел D-100 не идут. До 2026-11-13 — не больше 10 подряд при любом движении цепочки (`d72eedb`).
- **Апстрим без правки.** Звонки групп и каналов без шифрования; повторы `CONF_WRITE_CHAIN_INVALID` без предела.
- **Как проверяется.** `verify_group_calls_e2e()`: правки на месте; `GROUP_CALLS_E2E_GUARDS` — число `conference()`, `e2e()`, `initConferenceE2E();`, `scheduleE2ERejoin(` (7), `startRejoin();` (9) и др. в `calls_group_call.cpp`; константы `E2E_REJOIN_RULES` (в том числе `kE2EChainRetries` 10 и `kE2EChainAttempts` 100). Тесты `GroupCallsE2ETest` (`test_applies`, `test_upstream_changed`), `UpstreamTest.test_group_calls_e2e` (в том числе отказ входа на том же и на новом последнем блоке), `test_group_calls_e2e_changes_nothing_else`, `test_group_calls_e2e_is_verified`, `DAMAGE` всех правок.
- **Если апстрим сдвинет.** Новая проверка `conference()` в звонке, новый путь входа или создания звонка → `PatchError` с именем файла: прочитать место и решить, относится ли оно к криптографии.
- **Не проверено.** Шифрование вместе с simulcast.
- **Коммиты.** `60ed541` (2026-11-12); повторы входа — `d72eedb` (2026-11-12) и `92ed8df` (2026-11-13); задача 094.

### D-097. Только от своего имени (задача 094)
- **Статус.** Ветка `task/094-group-calls-e2e`, не влито, не выпущено (2026-11-13).
- **Что и зачем.** tgcalls берёт id отправителя из peer (`calls_group_call.cpp:3310, 3435`); у канала это 0, и ключ не найти. Сервер отвергает `join_as` ≠ сам (ADR 0060).
- **Где.** `calls/group/calls_choose_join_as.cpp`: `processList` — список из одного пользователя (`:412-437`); запланированный звонок канала создаётся от пользователя, а не от канала (`:343`).
- **Апстрим без правки.** Выбор «войти от имени» своих каналов.
- **Как проверяется.** `MTPphone_GetGroupCallJoinAs(` — один раз во всех исходниках; правки — в `verify_group_calls_e2e()`.
- **Коммит.** `60ed541`, 2026-11-12, задача 094.

### D-098. Нет RTMP и живых историй (задача 094)
- **Статус.** Ветка `task/094-group-calls-e2e`, не влито, не выпущено (2026-11-13).
- **Что и зачем.** Части трансляции приходят с сервера без шифрования; сервер RTMP и живые истории не обслуживает (ADR 0060 §4).
- **Где.**
  - пункт «Stream with…» (`window_peer_menu.cpp:4401-4403, 4428-4433`);
  - `StartRtmpProcess` и `showStartWithRtmp` (`calls_instance.cpp:191, 376-385`, `.h:41, 97-99, 224`);
  - URL и ключ трансляции в настройках звонка (`calls_group_settings.cpp:702-786`, блоком);
  - `calls_group_rtmp.{cpp,h}` убраны из `Telegram/CMakeLists.txt` (файлы остаются, заголовок подключается без использования);
  - без `f_rtmp_stream` (`:1304-1308`); ответ на вход не разбирается как `stream` (`:112-122`);
  - живая история (`messageMediaVideoStream`, `data/data_stories.cpp:78-96`) отбрасывается. Это единственное место, где создаётся звонок `GroupCallOrigin::VideoStream`, поэтому `media_view_video_stream.cpp` не правится.
- **Как проверяется.** `GROUP_CALLS_E2E_SOURCES`: `StartRtmpProcess`, `MTPphone_GetGroupCallStreamRtmpUrl(`, `GroupCallOrigin::VideoStream`, `StartLive`, `f_rtmp_stream` — только в разрешённых файлах; в CMake нет `calls_group_rtmp`.
- **Если апстрим сдвинет.** Новый путь трансляции или новое место создания звонка живой истории → `PatchError`.
- **Коммит.** `60ed541`, 2026-11-12, задача 094.

### D-099. Нет записи звонка (задача 094)
- **Статус.** Ветка `task/094-group-calls-e2e`, не влито, не выпущено (2026-11-13).
- **Что и зачем.** Сервер звонки не записывает (`phone.toggleGroupCallRecord` → `ErrEnterpriseIsBlocked`), меню её не предлагает.
- **Где.** `calls/group/calls_group_menu.cpp:510-512`: `addEditRecording = false`. Блок кода остаётся и компилируется (иначе предупреждения о неиспользуемых функциях анонимного пространства имён).
- **Как проверяется.** `GROUP_CALLS_E2E_SOURCES`: `toggleRecording(` и `Box(StartGroupCallRecordingBox` — только в меню; правка — в `verify_group_calls_e2e()`, порча в `DAMAGE`.
- **Коммит.** `d72eedb`, 2026-11-12, задача 094.

### D-100. Повторный вход по правилам и отчёт `PlumaE2EStatus` v1 (задача 094, ADR 0060 §5)
- **Статус.** Ветка `task/094-group-calls-e2e`, не влито, не выпущено (2026-11-13).
- **Повторный вход с новым ключом** (`scheduleE2ERejoin`, `E2E_REJOIN_RULES`):
  - причины: сбой tde2e (`failures() | take(1)`; ключ считается один раз — `Call` шлёт сбой на каждый блок пачки, `tde2e_api.cpp:458-505`); `GROUPCALL_FORBIDDEN` записи в цепочку и опроса (`:848-853, 1909-1917, 1930-1934`); `checkE2EHealth` раз в 1 с: подцепочка 0 отстаёт от сервера дольше 12 с; 15 с ни одного расшифрованного кадра ни от кого при отказах и текущей цепочке;
  - не больше 3 за скользящие 5 мин, задержки 0/2/5 с плюс 0–1000 мс; дальше выход с тостом `lng_pluma_group_call_e2e_failed` (английский встроен);
  - повторные входы транспорта и `GROUPCALL_FORBIDDEN` в `editGroupCallMember` и `inviteToConference` — как в апстриме, вне предела (это членство, не цепочка).
- **Отчёт.** Каждые 5 с от входа, только основное соединение, по каналу данных tgcalls, пока он открыт: tgcalls `GroupInstanceCustomImpl::sendE2EStatus(std::function<std::string()>)` собирает отчёт только при открытом канале. Поля `E2E_STATUS_FIELDS`/`E2E_STATUS_SENDER_FIELDS` — ровно v1: `seq` с 1 после каждого входа, высота подцепочки 0 и префикс хэша её блока в форме хранения на сервере (магия −1, tde2e `Blockchain.cpp:742-760`), смещения опроса каждой подцепочки, ошибка tde2e, эпохи шифрования, расшифрованные и неизвестные, по отправителю — кадры расшифрованные и отвергнутые по причинам с прошлого отчёта. Пределы `E2E_STATUS_LIMITS` (15/8/100 отправителей/16 КиБ), лишние отправители отбрасываются по наибольшему `lastOkMs`. Ключей, nonce, эмодзи и кадров нет.
- **Где.** `calls_group_call.cpp` (таймеры `_e2eStatusTimer`, `_e2eCheckTimer`, `_e2eRejoinTimer`); `tde2e/tde2e_api.{h,cpp}`: счётчики в общем колбэке `EncryptDecrypt` (`:78-106`; апстрим ошибки расшифровки выбрасывает, `:91-100`), `EncryptDecrypt::health()/reset()`, `Call::status()`, `Call::laggingSince()`, `StatusReport()`; tgcalls `GroupInstanceCustomImpl`; строка `lng_pluma_group_call_e2e_failed`.
- **Апстрим без правки.** На сбой tde2e — повторный вход без предела (`:786-789`); отчёта нет.
- **Как проверяется.** `verify_group_calls_e2e()`: `sendE2EStatus(` 3, `_instance->sendE2EStatus(` 1; поля отчёта; константы `E2E_STATUS_LIMITS` и `E2E_REJOIN_RULES`. Тесты `GroupCallsE2ETest.test_report_is_v1` (против примера ADR), `test_report_fields`, `test_strings`; `UpstreamTest.test_group_calls_e2e`; `DAMAGE` для tgcalls.
- **Не проверено.** Отчёт на SFU. Повторный вход транспорта с тем же ключом (ADR §5) не сделан: если старый ключ уже ушёл на сервер, берётся новый.
- **Коммиты.** Первый отчёт и повторный вход при сбое — `60ed541` (2026-11-12, своя схема); v1 и правила ADR — `d72eedb` (2026-11-12); задача 094.

### D-101. Цвета звонков «Шалфей» (задача 094, решение владельца 2026-11-12)
- **Статус.** Ветка `task/094-group-calls-e2e`, не влито, не выпущено (2026-11-13).
- **Что и зачем.** Вариант A «Шалфей», в тех же точках, что три градиента iOS (`CallBackgroundLayer.swift:108-124`): подключение `#3a4a3c #4f6e52 #2c3a2d #5b7a5e`; соединено `#5b7a5e #6f8f72 #4f6e52 #7fa082`; слабый сигнал `#8a5a44 #a86b4c #7a4e3b #b97a55`.
  - **Личный звонок.** У tdesktop градиентов состояния нет: фон заливается `callBgOpaque` (`calls_panel_background.cpp:62-95`). Теперь рисуется радиальный градиент состояния, он следует смене палитры. Состояние — как в iOS (`PrivateCallScreen.swift:799-812`, `CallControllerNodeV2.swift:484`): до `Established` и после конца — подключение, 0 полосок сигнала — слабый, иначе соединено. Собственные цвета профиля собеседника — как у апстрима.
  - **Палитра звонков** по смыслу во всех темах: фоны, списки и меню — тёмный шалфей; синий и фиолетовый (заглушён, слушает) — набор подключения или `#9dbb9f`; зелёный (говорит, в эфире) — «соединено» и `#b2ceb4`; красный и розовый (заглушён админом, поднятая рука, запланированный звонок) — слабый сигнал. Ответ, сброс и выход остаются зелёным и красным Classic.
  - **Громкость участника** (`calls_volume_item.cpp:262-267`): цвета слабого сигнала, затем акцент.
- **Где.**
  - `colors.palette` (lib_ui): значения Telegram проверяются; 12 новых ключей `callBg{Connecting,Connected,Weak}1-4`.
  - Темы, если задают ключ: `night.tdesktop-theme` (четыре строки звонков `callBg`, `callAnswerBg`, `callAnswerRipple`, `callAnswerBgOuter` перенесены из `palette-night.txt` в `CALL_COLORS`, D-022), `day-blue` (ключей звонков нет), `night-green`, `day-custom-base`, `night-custom-base`.
  - Код: `calls/calls_panel_background.{h,cpp}` (`PanelBackground::State`, `setState`, `StateColors`, подписка на `style::PaletteChanged()`), `calls/calls_panel.cpp` (`rpl::combine(stateValue, signalBarCountValue)`), `calls/group/calls_volume_item.cpp`.
  - `KEPT_BLUE` больше не исключает `groupCall\w+` (D-021); комментарии `brand/palette-day.txt` и `palette-night.txt` отсылают к `CALL_COLORS`.
- **Апстрим без правки.** Сплошной тёмно-синий фон личного звонка, синие, зелёные и красные цвета группового звонка Telegram.
- **Как проверяется.** `verify_call_colors()`: во всех шести темах каждый ключ `CALL_COLORS` равен значению Pluma; остальные ключи звонков (кроме `callArrow*` и `callBar*`) — только белые или серые; ни в одном исходнике или `.style` звонков (`calls/**`, `ui/controls/call_*`, `ui/chat/group_call_*`) нет `TELEGRAM_CALL_COLORS` и заменённых значений Telegram; каждая правка `CALL_COLORS_EDITS` на месте. Тесты `UpstreamTest.test_call_colors`, `test_call_colors_change_nothing_else`, `test_call_colors_are_verified`; `CallColorsTest` (`test_table`, `test_theme_call_colors`, `test_neutral`); `DAMAGE`.
- **Если апстрим сдвинет.** Изменённое значение звонков в Classic, новый цветной ключ звонков, цвет Telegram в коде звонков → `PatchError`.
- **На подтверждение владельцу.** Сопоставление промежуточных фонов, списков и меню (`#2c3a2d`, `#36473a`, `#3a4a3c`); зелёный и красный Classic у ответа, сброса и выхода; серые Telegram с лёгкой синевой (`#84888f`, `#91979e`, `#aaabac`) оставлены как серые; радиальный градиент вместо четырёхточечного iOS; контраст белого на центре «соединено» `#7fa082` около 3:1, иконка «заглушён админом» `#b97a55` на `#36473a` около 2,9:1.
- **Коммит.** `d72eedb`, 2026-11-12, задача 094.

---

## Уведомления и пуши

Пушей у Desktop нет: уведомления строятся из обновлений MTProto-соединения. Имя в уведомлениях и в настройках уведомлений — D-013.

### D-051. Windows: свой AppUserModelID
- **Что.** `const WCHAR AppUserModelIdBase[] = L"Telegram.TelegramDesktop";` → `L"Pluma.PlumaDesktop"; // pluma`. Группировка в панели задач, уведомления Windows.
- **Где.** `Telegram/SourceFiles/platform/win/windows_app_user_model_id.cpp` (стр. 31), точная замена. Строка `L"Telegram.TelegramDesktop.Store"` (стр. 29, сборка Store) не трогается и учтена в `CODE_TELEGRAM`.
- **Проверка.** `verify()`; `test_patch`; `DAMAGE`: `L"Telegram.Desktop"`.
- **Коммит.** `9cbdbf0`, задача 006.

### D-052. Windows: свой CLSID активатора уведомлений
- **Что.** `// {F11932D3-6110-4BBC-9B02-B2EC07A1BD19}\nclass DECLSPEC_UUID("F11932D3-…")` → `// {1BE834F0-6DC2-429A-9B59-2B262F6AA37C} (pluma: Pluma's own)\nclass DECLSPEC_UUID("1BE834F0-…")`. COM-класс, который активирует уведомление; общий с Telegram Desktop CLSID отправлял бы нажатия не тому приложению.
- **Где.** `Telegram/SourceFiles/platform/win/windows_toast_activator.h` (стр. 15–16), точная замена.
- **Проверка.** `verify()`; `test_patch`; `DAMAGE`: изменённый GUID.
- **Коммит.** `9cbdbf0`, задача 006.

---

## Сборка и подпись

### D-053. Бэкпорт апстрима `b244f1b3`: пакеты MSYS2 UCRT в `prepare.py`
- **Убрана (задача 074).** Коммит `b244f1b3` входит в v7.4.1 (проверено `merge-base`); таблица `BACKPORTS` пуста.
- **Что и зачем.** MSYS2 удалил пакеты `mingw-w64-x86_64-*` (msvcrt), и `prepare.py` 7.0.9 падал на Windows («target not found: mingw-w64-x86_64-diffutils»). Три точные замены в `Telegram/build/prepare/prepare.py`, побайтно как в апстриме (tdesktop `b244f1b3`, 2026-09-30, «Update msys2 and use ucrt versions of packages»):
  - `'ThirdParty\\msys64\\mingw64\\bin',` → `'ThirdParty\\msys64\\ucrt64\\bin',` (стр. 85);
  - установщик `releases/download/2025-08-30/msys2-base-x86_64-20250830.sfx.exe` → `2026-09-27/msys2-base-x86_64-20260927.sfx.exe` (стр. 471);
  - пять пакетов `mingw-w64-x86_64-{diffutils,gperf,nasm,perl,pkgconf}` → `mingw-w64-ucrt-x86_64-…` (стр. 478–482).
- **Проверка.** `verify()`: нет `mingw-w64-x86_64-` и `msys64\\mingw64`; `test_patch`; `DAMAGE`: изменённый список пакетов; апстрим, уже содержащий исправление (тогда бэкпорт надо убрать).
- **При обновлении.** Когда закреплённый релиз содержит `b244f1b3`, замена перестанет совпадать — бэкпорт удалить.
- **Коммит.** `1c49115` (2026-10-27), задача 006.

### D-054. Windows: не собирать `dump_syms` breakpad
- **Что и зачем.** Release-вариант этапа breakpad собирает `dump_syms` (символы для отчётов о сбоях Telegram); ему нужен ATL, которого нет в тулсете MSVC 14.44 образа («Cannot open include file: 'atlbase.h'»). CI апстрима собирает только Debug и сюда не доходит. Удалены три строки после `ninja -C out/Release%FolderPostfix% common crash_generation_client exception_handler`: `cd tools\\windows\\dump_syms`, `gyp dump_syms.gyp --format=msvs` (стр. 1428), `msbuild -m dump_syms.vcxproj …`.
- **Где.** `prepare.py`, точная замена (`BUILD_EDITS[0]`).
- **Проверка.** `verify()`: нет `dump_syms.vcxproj`; `test_patch` (macOS-сборка `dump_syms.xcodeproj` осталась); `test_build_edits_stay_in_their_platform` (правка только в области `win`); `DAMAGE`: `--depth=.`.
- **Коммит.** `9e5e718` (2026-10-27), задача 006.

### D-055. macOS: Qt только release, без `-force-debug-info`, в очищенный префикс
- **Что и зачем.** Библиотеки macOS занимали 20 ГБ (4,8 ГБ кэша) из-за отладочных Qt и tg_owt; Release-клиент их не линкует (cmake_helpers выбирает вариант по `$<CONFIG>`). В mac-ветке `release:` `CONFIGURATIONS=-debug-and-release` → `-release`; перед `./configure -prefix "$USED_PREFIX/Qt-$QT"` добавлено `rm -rf "$USED_PREFIX/Qt-$QT"`; убрана строка `-force-debug-info`.
- **Где.** `prepare.py` (стр. 1603 и далее), точная замена (`BUILD_EDITS[1]`). Windows-строка `SET CONFIGURATIONS=-debug-and-release` (стр. 1539) не трогается.
- **Проверка.** `verify()`: в mac-конфигурации Qt нет `-force-debug-info`, нет `    CONFIGURATIONS=-debug-and-release`; `test_patch` (у Windows 2 × `-force-debug-info` остались); `test_build_edits_stay_in_their_platform` (`mac`); `DAMAGE`: новая область `mac_asserts:` между.
- **Коммит.** `bfbe6b9` (2026-10-28), задача 006.

### D-056. macOS: tg_owt без Debug-сборок
- **Что.** Удалены блоки `mkdir Debug.x86_64 … cmake -DCMAKE_BUILD_TYPE=Debug …` и то же для `arm64` (стр. 1456 и далее), а также `mkdir Debug` и `lipo -create Debug.arm64/libtg_owt.a Debug.x86_64/libtg_owt.a -output Debug/libtg_owt.a`. Release-сборки и `lipo` Release остаются.
- **Где.** `prepare.py`, точная замена на пустую строку (`BUILD_EDITS[2]`).
- **Проверка.** `verify()` (нет `Debug.arm64/libtg_owt.a`); `test_patch`; `test_build_edits_stay_in_their_platform`; `DAMAGE`: `lipo -create Debug.*/libtg_owt.a`.
- **Коммит.** `bfbe6b9`, задача 006.

### D-057. Закрепление апстрима и проверка его тулчейна
- **Что.** `upstream.env` (см. «Общее») и `check_upstream()`: патч отказывается работать с выгрузкой не того layer, не той версии и не того тулчейна, а также если изменились места апстрима, на которые опираются наши скрипты (`centos_env/build.sh`, `gen_dockerfile.py`, опции `prepare.py`, опции `cmake/variables.cmake`, entitlements).
- **Где (опоры `check_upstream`, правок нет).**
  - `Telegram/SourceFiles/mtproto/scheme/api.tl`: ровно одна строка `// LAYER 233` (регулярное выражение `^// LAYER (\d+)$`);
  - `Telegram/SourceFiles/core/version.h`: `constexpr auto AppVersionStr = "7.4.1";\n` (`expect`);
  - `Telegram/build/qt_version.py`: `os.environ['QT'] = '6.11.2'\n`, ровно 2 вхождения (macOS и Windows с qt6);
  - `docs/building-win.md`: `**10.0.26100.0** SDK version` (`expect`) и хотя бы одно `-vcvars_ver=14.44` (`expect_some`);
  - `.github/workflows/linux.yml`: хотя бы одно `/ccache/releases/download/v4.13.6/ccache-4.13.6-linux-x86_64-glibc.tar.xz` (`expect_some`);
  - `Telegram/build/docker/centos_env/build.sh`: `cd Telegram\n./configure.sh "$@"\n` и `cmake --build ../out --config "${CONFIG:-Release}" ${KEEP_GOING:+-- -k 0}\n` (два `expect`, между ними комментарий апстрима); `centos_env/gen_dockerfile.py`: `DEBUG=checkEnv("DEBUG", True),\n` и `LTO=checkEnv("LTO", True),\n`;
  - `Telegram/build/prepare/prepare.py`: `optionsList = [\n    'qt5',\n    'qt6',\n` и `        elif arg == 'silent':\n            rebuildStale = True\n`;
  - `cmake/variables.cmake`: `option(DESKTOP_APP_DISABLE_AUTOUPDATE "Disable autoupdate."` и `option(DESKTOP_APP_DISABLE_CRASH_REPORTS "Disable crash report generation."`;
  - `Telegram/Telegram/Telegram.entitlements` побайтно равен `ci/macos.entitlements` (D-065);
  - каждый правленый файл (`EDITED` и файлы бренда) без CRLF (`lf_only`, D-071).
  Значения версий берутся из `upstream.env` (`UPSTREAM_VERSION`, `UPSTREAM_LAYER`, `QT_VERSION`, `WINDOWS_SDK`, `MSVC_TOOLSET`, `CCACHE_VERSION`).
- **Проверка.** `DAMAGE`: `LAYER 229`, `7.0.10`, Qt `6.12.0`, SDK `10.0.26200.0`, `-vcvars_ver=14.50`, ccache `4.14.0`, `build.sh` с `--config Release`, `ENABLE_LTO`, `quiet` вместо `silent`; `fetch-upstream.sh` проверяет, что `HEAD` = `UPSTREAM_REF`.
- **Коммиты.** `9cbdbf0`; `66af343` (SHA-256 ccache перенесены из `upstream.env` в `ci/setup.sh`), задача 006.

### D-058. Выгрузка апстрима: `ci/fetch-upstream.sh`
- **Что.** `sparse` — только файлы, которые читает патч (`patch.py --paths`, `--submodule-paths`; сабмодули `cmake`, `Telegram/lib_ui`, `Telegram/lib_base` с коммитов, записанных апстримом), `--depth 1 --filter=blob:none`; `full` — со всеми сабмодулями. Всегда `core.autocrlf=false`, `core.eol=lf`, `core.longpaths=true`. Три попытки с таймаутом; повтор `submodule update` с `--force` и проверка, что каждый сабмодуль выгружен (сетевой сбой оставлял `lib_storage` и `lib_qr` пустыми).
- **Проверка.** Шаг CI; отдельных тестов нет.
- **Коммиты.** `9cbdbf0`, `b46ab91` (2026-10-28), задача 006.

### D-059. Образ сборки Linux: `ci/linux-env.sh`
- **Что.** Образ из `Telegram/build/docker/centos_env` апстрима (Rocky Linux 8, gcc-toolset-15, все библиотеки и Qt из исходников): `DEBUG= LTO= python3 gen_dockerfile.py` (вариант CI апстрима: без отладочной информации и LTO библиотек), проверка `FROM rockylinux:8 AS builder`, buildx с `BUILDKIT_IMAGE`, тег `ghcr.io/<owner>/pluma-desktop-linux-env:<16 знаков tree-хэша centos_env>-r1`, слои в `:buildcache`. Собирается только при изменении `centos_env` (2–4 ч).
- **Проверка.** `check_upstream()` требует `DEBUG=checkEnv("DEBUG", True),` и `LTO=checkEnv("LTO", True),` в `gen_dockerfile.py`.
- **Коммит.** `b441350` (2026-10-27), задача 006.

### D-060. Сборка Linux: `ci/build-linux.sh`
- **Что.** В образе D-059 запускается `centos_env/build.sh` апстрима с Release, флагами `-O3 -DNDEBUG -fpch-preprocess`, `api_id`/`api_hash` и опциями D-009; поверх ccache 3.7.7 образа монтируется статический ccache 4.13.6 с раннера (`-v $ccache:/usr/bin/ccache:ro`; 3.7.7 выбрасывал предкомпилированные заголовки), `CCACHE_SLOPPINESS=pch_defines,time_macros`, `CCACHE_MAXSIZE`, журнал статистики. Требует `pluma-patch.txt` и ccache нужной версии.
- **Проверка.** `check_upstream()` требует текст `build.sh` (D-057).
- **Коммиты.** `b441350`, `66af343` (ccache 4), `e7654de` (журнал промахов), задача 006.

### D-061. Сборка Windows: `ci/windows.sh`
- **Что.**
  - Каталог сборки `D:\TBuild` (на C: образа ~30 ГБ).
  - `cmd.exe` с окружением `vcvarsall.bat x64 <SDK> -vcvars_ver=<MSVC>`, с PATH настоящего `shell: cmd` шага (`PLUMA_CMD_PATH`), с проверкой, что `find.exe` — из System32; без `MSYSTEM`, `MSYS_NO_PATHCONV`, `MSYS2_ARG_CONV_EXCL` (`//d //c` для Git Bash).
  - `libraries`: `Telegram\build\prepare\win.bat silent qt6`; перед этим **на раннере правится CMake**: `sed` убирает `${_Zi}` из `CMAKE_${lang}_FLAGS_DEBUG_INIT` в `Windows-MSVC.cmake` (Debug-библиотеки без PDB, как «First set up» CI апстрима); git user `Pluma CI <ci@pluma.invalid>` (этапы коммитят свои патчи); источник nuget.
  - `trim`: удаление ненужного из библиотек, как «Free up some disk space» апстрима.
  - `client`: `configure.bat -G "Ninja Multi-Config" qt6`, Release, `CMAKE_MSVC_DEBUG_INFORMATION_FORMAT=` (без PDB), ccache как `CMAKE_C/CXX_COMPILER_LAUNCHER`, `CCACHE_COMPILERCHECK=string:MSVC %VCToolsVersion% %VSCMD_ARG_TGT_ARCH%`, `QT_RCC_SOURCE_DATE_OVERRIDE` = дата коммита апстрима.
  - В workflow переменная `PLUMA_TARGET` (не `TARGET`: MSBuild падает на двух переменных, различающихся регистром).
- **Проверка.** Только сборкой в CI.
- **Коммиты.** `b441350`, `41b4da1`, `7ba13dd`, `dbcf059`, `e06593f`, `e650b13`, `6293a28`, `f67bf74` (2026-10-27), `006c33d`, `714056d` (2026-10-28), задача 006.

### D-062. Сборка macOS: `ci/macos.sh`
- **Что.**
  - `setup`: `xcode-select` на `/Applications/Xcode_26.6.app` и сверка версии; при нехватке места (по умолчанию нужно 60 ГБ) удаляются другие Xcode и рантаймы симуляторов; `brew install automake libtool meson nasm ninja pkg-config`; Spotlight выключен; git user `Pluma CI`.
  - `libraries`: `Telegram/build/prepare/mac.sh silent` (universal; с D-055, D-056). `trim` — как в апстриме, плюс список крупнейших этапов.
  - `client`: `./configure.sh` Release, `CMAKE_XCODE_ATTRIBUTE_CODE_SIGNING_ALLOWED=NO`, `api_id`/`api_hash`, опции D-009; ccache как `CMAKE_XCODE_ATTRIBUTE_C_COMPILER_LAUNCHER`, `OTHER_PRECOMP_CFLAGS=-Xclang -fno-pch-timestamp`, `SDK_STAT_CACHE_ENABLE=NO`, `CCACHE_COMPILERCHECK=string:Xcode 26.6 (<build>)`.
- **Проверка.** Только сборкой в CI.
- **Коммиты.** `b441350`, `bfbe6b9`, `006c33d`, `775d383`, `714056d` (2026-10-28), задача 006.

### D-063. Упаковка: `ci/package.sh`
- **Что.** Исполняемые файлы сохраняют имена апстрима внутри сборки и получают имена Pluma только здесь:
  - Linux: `out/Release/Telegram` → `Pluma/Pluma`, `lib/xdg/org.telegram.desktop.desktop` → `Pluma/chat.pluma.desktop.desktop`, `pluma-desktop-<версия>-linux[-dev].tar.xz`;
  - Windows: `Telegram.exe` → `Pluma/Pluma.exe`, `.zip`; кодовой подписи нет;
  - macOS: `Telegram.app` → `Pluma.app` (внутри исполняемый файл `Telegram`), сверка `CFBundleIdentifier` = `chat.pluma.desktop` и `CFBundleShortVersionString` = версии апстрима, иконка D-020, ad hoc подпись `codesign --force --deep --sign -` и проверка, `.zip`.
  - macOS, перед подписью: `strip` исполняемого файла и `Contents/Frameworks/Updater`, как в `Telegram/build/build.sh:320-325` апстрима (`a1e89e1f`): сборка Release символы не убирает (`COPY_PHASE_STRIP NO`), без этого приложение весило 1,5 ГБ, а пакет обновления берёт не больше 1 ГиБ (`packer.cpp:312, :380`). Упаковка печатает самые большие файлы и останавливается, если приложение больше 1 ГиБ. После `strip` — 538 МБ, из них исполняемый файл 487 МБ (PR #3, влито `e451e75`, 2026-11-06).
  - Рядом с каждым файлом `.sha256`.
- **Проверка.** Только сборкой в CI.
- **Коммиты.** `b441350`, `cd537bf`, задача 006 (иконка — 017).

### D-064. Подпись Developer ID и нотаризация macOS: `ci/sign-macos.sh`, job `sign-macos`, workflow `staple-macos.yml`
- **Что.** Для сборок под сервер job `sign-macos` в environment `release` (ждёт подтверждения владельца) расшифровывает zip (`PLUMA_AGE_IDENTITY`), подписывает `codesign --force --deep --timestamp --options runtime --entitlements ci/macos.entitlements` (как `Telegram/build/build.sh` апстрима) временной связкой ключей, отправляет в `notarytool submit` без ожидания, берёт id отправки, ждёт 30 мин (`notarytool wait`, затем `info`, читаются оба потока). Accepted → `stapler staple`, `stapler validate`, `spctl --assess`, артефакт `pluma-desktop-macos-signed`; ещё проверяется → подписанное приложение и `<имя>.notary-id`, артефакт `pluma-desktop-macos-notarizing`, дозавершение workflow `staple-macos` (`sign-macos.sh staple`, ждёт 10 мин, выход 75 — повторить позже); Invalid/Rejected → журнал Apple и ошибка. Шаг `sign` — только на раннере GitHub (меняет список связок ключей).
- **Секреты (только имена).** `PLUMA_DEVELOPER_ID_P12`, `PLUMA_DEVELOPER_ID_PASSWORD`, `PLUMA_NOTARY_KEY`, `PLUMA_NOTARY_KEY_ID`, `PLUMA_NOTARY_ISSUER_ID`, `PLUMA_AGE_IDENTITY` в environment `release`. Без `PLUMA_DEVELOPER_ID_P12` job ничего не подписывает и предупреждает.
- **Проверка.** `ci/sign_test.py` (`SignTest`: `test_sign_accepted`, `test_sign_outlasted`, `test_sign_keeps_the_app_when_apple_cannot_be_asked`, `test_sign_rejected`, `test_sign_upload_failed`, `test_sign_on_a_runner_only`, `test_staple_accepted`, `test_staple_still_checking`, `test_staple_rejected`, `test_staple_needs_no_developer_id`, `test_staple_checks_the_id`).
- **Windows** не подписывается (сертификата нет); dev-сборки macOS — ad hoc.
- **Коммиты.** `ead11ff` (2026-10-29), `92a4467` (два шага, `staple-macos.yml`, тесты), `9128b78` (id отправки до ожидания), задача 017 (подпись Desktop).

### D-065. Entitlements macOS — копия апстрима, сверяемая патчем
- **Что.** `ci/macos.entitlements`: `com.apple.security.device.audio-input`, `com.apple.security.device.camera`, `com.apple.security.personal-information.location` (= `Telegram/Telegram/Telegram.entitlements` 7.0.9).
- **Проверка.** `check_upstream()` требует побайтного равенства; `DAMAGE`: `device.usb` вместо `device.camera`.
- **Если апстрим сдвинет.** Изменённые entitlements → `PatchError`: решить, что приложению можно, и обновить копию.
- **Коммит.** `ead11ff`, задача 017.

### D-066. Шифрование сборок под сервер: `ci/encrypt.sh`
- **Что.** Артефакты публичного репозитория читает кто угодно (ADR 0010), поэтому сборки под сервер выходят из job только как `.age` для `PLUMA_AGE_RECIPIENT`; `.sha256` и `.notary-id` остаются открытыми. Job `check` падает, если получатель не похож на ключ age.
- **Коммиты.** `b441350`, `92a4467`, задача 006.

### D-067. Кэш GitHub Actions в пределах 10 ГБ
- **Что.** `ci/cache-budget.sh` (пределы: `linux-ccache` 2000 МБ, `windows-ccache` 2500, `macos-ccache` 2250, `windows-libs` 1500, `macos-libs` 750 — сумма 9000; перед сохранением удаляет вытесняемую запись того же вида; запись сверх предела сохраняется только если кэш не превысит 10 ГБ), `ci/cache-key.sh` (ключ библиотек — хэш `prepare.py` апстрима как закоммичен, плюс хэш `cache_keys` этапов; наши правки `prepare.py` пересобирают только затронутые этапы), `ci/prune-caches.sh`, `ci/ccache-stats.sh`. Сохраняет только `main`.
- **Проверка.** `ci/budget_test.py` (`BudgetTest.test_caps_fit`, `test_readme_lists_the_caps`, `test_workflow_kinds`; `AdmitTest.*`).
- **Коммиты.** `1c49115` (ключ по `prepare.py`), `999d64d`, `8ea3799`, `3528c73`, `e7654de` (2026-10-28), задача 006 (ADR 0010).

### D-068. Workflow `desktop.yml` и dependabot
- **Что.** Jobs: `check` (тесты, патч dev и сервер, проверка ключа age, ссылка на образ, lint) → `linux-env` → `linux`, `windows` (`windows-2025`), `macos` (`macos-26`) → `sign-macos` → `prune-caches`. Триггеры: push в `main`, pull request (без артефактов), ручной запуск (выбор систем, `dev`), еженедельная канарейка `41 2 * * 1` (dev-сборка закреплённого апстрима на свежих образах); изменения `*.md` и `LICENSE` ничего не собирают. Очереди по системе и ветке. Actions закреплены по SHA; `dependabot.yml` еженедельно обновляет только actions (апстрим и тулчейн — вручную через `upstream.env`). Таймауты шагов библиотек: Windows 250 мин, macOS 210 мин. Артефакты: dev — открыто 7 дней, сервер — шифровано 30 дней.
- **Коммиты.** `b441350`, `96788b4`, `e650b13`, `999d64d`, `006c33d`, `e7654de`, `ead11ff`, `92a4467`, задача 006.

### D-069. Закреплённые инструменты, lint и настройки репозитория
- **Что.** `ci/setup.sh`: age 1.3.2 и ccache 4.13.6 по SHA-256 для Linux x86-64 (ccache — статический musl), macOS arm64, Windows x86-64. `ci/lint.sh`: `shellcheck -x ci/*.sh brand/*.sh` и actionlint 1.7.12 по SHA-256. `.gitattributes` `* text=auto eol=lf`; `.shellcheckrc` `source-path=SCRIPTDIR/..`; `.gitignore` (`/upstream/`, `/out/`, `/.ccache/`, `*.agekey`).
- **Коммиты.** `9cbdbf0`, `b441350`, `006c33d`, `66af343`, `9569cc4` (lint охватывает `brand/`), задача 006.

---

## Прочее

### D-070. Исправление апстрима: подсказка над списком чатов, которая грузится первой, показывается
- **Убрана (задача 074, коммит `d581567`).** С 7.4.1 апстрим сам отдаёт обёртку, созданную позже: `deliver()` в `dialogs_top_bar_suggestion.cpp` (`wrapGeneration`/`deliveredGeneration`, вызов из `done`). `test_birthday_banner` проверяет наличие `deliver()`.
- **Что и зачем.** `TopBarSuggestionValue` отдаёт списку чатов новую обёртку, только если подсказка готова, пока обрабатывается событие promo/авторизации/Premium. Баннер дня рождения готов лишь после ответа `contacts.getBirthdays`, и тогда его никто не передавал: баннер не показывался (увидено на dev-сборке против стенда, 2026-10-31). Четыре точные замены в `Telegram/SourceFiles/dialogs/dialogs_top_bar_suggestion.cpp` (`TOP_BAR_WRAP`):
  1. в состояние после `int activationId = 0;` (стр. 82) добавлено поле `bool processing = false;`;
  2. перед `if (!state->wrap) {` запоминается `const auto created = !state->wrap;`;
  3. после `state->desiredWrapToggle.force_assign(Toggle{ true, anim::type::normal });` в `done` подсказки: `if (created && !state->processing) { consumer.put_next_copy(state->wrap.get()); }` — обёртка, созданная после возврата обработки, передаётся один раз (список держит её в `unique_qptr`, повторная передача удалила бы её);
  4. вокруг `processCurrentSuggestion(processCurrentSuggestion);` (стр. 244) — `state->processing = true;` / `= false;`.
- **Проверка.** `test_birthday_banner` (два `consumer.put_next_copy(state->wrap.get());`); `DAMAGE`: `processCurrentSuggestion(…, true)`, `anim::type::slow`. В `verify()` нет.
- **Официальный Telegram.** Затрагивает ли ошибка официальный клиент — не проверено (у Telegram баннер требует ещё `premiumCanBuy`, и день рождения может приходить иначе).
- **При обновлении.** Проверить, не исправил ли апстрим это сам; тогда правку убрать.
- **Коммит.** `adfaeb7` (2026-10-31), задача 020.

### D-071. Маркер патча и защитные проверки
- **Что.** Патч пишет `pluma-patch.txt` («Patched by pluma-desktop ci/patch.py: chat.pluma.desktop "Pluma", layer 228, server <адрес> port <порт>, server key 0x…»); сборочные скрипты отказываются собирать дерево без маркера, патч — дерево с маркером. CRLF в правленом файле — ошибка (`lf_only`). `Tree` отвергает каталог без `core/version.h` и `Telegram/CMakeLists.txt`.
- **Проверка.** `test_patched_tree_is_refused`, `TreeTest.test_not_a_checkout`, `test_keeps_line_endings`; `DAMAGE`: CRLF в `launcher.cpp`.
- **Коммит.** `9cbdbf0`, задача 006.

### D-072. Документация репозитория: `README.md`, `LICENSE`
- **Что.** `README.md` описывает патч, сборки, настройку, кэши компиляторов, бренд и то, что намеренно осталось как в апстриме; на сборку не влияет. `LICENSE` — лицензия репозитория.
- **Коммиты, менявшие только README.** `5611766` (2026-10-27, описание патча, сборок и настройки), `9940637` и `8cd3916` (2026-10-28, повторные сборки, размеры и промахи ccache), `c671fbf` (2026-10-29, бренд); задачи 006, 017. Остальные изменения README идут вместе с правками, к которым относятся (см. их записи).

---

## Что осталось как в апстриме намеренно (по README)

- Ссылки на `t.me`, `telegram.org`, `fragment.com` в интерфейсе (условия, политика, страницы Premium/Stars/рекламы/мини-приложений, исходники, история изменений) — открываются только по нажатию.
- Запросы, которые запускает пользователь: перевод через веб-провайдера, адрес отправляемого места (Mapbox), платёжные формы (Stripe, Smartglocal), веб-приложения ботов, Instant View, файлы по ссылкам.
- 1024-битные ключи обновлений Telegram в `config.h` (D-009).
- Всё, что идёт через MTProto (наборы эмодзи, словари, языковой пакет, звонки), — к серверу Pluma.
- Пресеты акцентов, темы Day и Night (кроме цветов-идентичности и ключей, которые они берут из Classic), фон чата, кольцо историй — цвета Telegram (сверка клиентов, задача 020).

## Обновления (задача 054)

- **Статус.** Локальная ветка `task/054-updates` репозитория `pluma-desktop` (`4ba0ba8`…`1d8168b`, 2026-11-04, с исправлениями ревью), не запушена: проверка CI требует `config/update_public.pem` (владелец: `ci/update-key.sh`), коммит с workflow — права `workflow` у токена `gh`. Патч проверен применением на апстриме `a1e89e1f` и тестами (69 тестов патча, 6 упаковщика); сборка на трёх системах и обновление на устройстве не проверены.
- **Источники.** tdesktop `a1e89e1f`: `core/update_checker.cpp` (HTTP-проверка 717-721, разбор 606-680 и 804-850, распаковка 327-560, Updater 1795-1875), `_other/packer.cpp` (формат 240-470), `_other/updater_win.cpp` (реестр 278-325), `_other/updater_osx.m:11`; `lib_base` `82d182a2` (`AutoUpdateKey`, `AutoUpdateVersion`).

### D-074. Апдейтер включён, отчёты о сбоях — нет

- `telegram_options.cmake`: сборка падает без `DESKTOP_APP_DISABLE_CRASH_REPORTS=ON` или с `DESKTOP_APP_DISABLE_AUTOUPDATE`; определяется только `TDESKTOP_DISABLE_CRASH_REPORTS`. Флаг автообновления убран из `ci/build-linux.sh`, `ci/macos.sh`, `ci/windows.sh`.

### D-075. Ключи, префикс, без MTP-проверки (система обновлений v2, задача 074)

- `Telegram/Resources/update/{root-public.pem,manifest.min.json,manifest.sig}`: файлы Telegram заменяются файлами `config/update` (dev-сборка — `config/dev/update`) с проверкой SHA-256 пинов апстрима (`UPDATE_RESOURCE_FILES`). Обновление принимает только пакет с подписью ключа из манифеста, манифест подписан корневым Ed25519 (`core/update_verify.cpp`, `VerifyUpdate`). `update_verify.cpp`, `update_unpack.cpp` не переписаны, кроме D-087.
- Ключи `UpdatesPublicKey`/`UpdatesPublicBetaKey` из `config.h` удалены апстримом: прежнего RSA-1024 в клиенте нет (D-078 — один выпуск v1 для установленных клиентов).
- `storage/localstorage.cpp:558`: префикс по умолчанию `PLUMA_UPDATE_PREFIX` (`https://pluma.chat/dl/desktop`), у dev-сборки — `https://127.0.0.1/dl/desktop`.
- `core/update_checker.cpp:1768-1772`: `MtpChecker` не запускается (канал `tdhbcfeed`, а для canary — их каналы), `LookupCanaryPrivateSession` помечен `[[maybe_unused]]`.

### D-076. Имена в Updater

- `update_checker.cpp:2129`, `updater_osx.m:11`: `Telegram.app` → `Pluma.app`.
- `updater_win.cpp:431-440`: ключ удаления `{53F49750-…}_is1` (GUID Telegram) → GUID Pluma; имена и издатель → Pluma, ссылка → сайт; `:646` папка в APPDATA → Pluma; сообщение об ошибке копирования (`L"Failed to update Telegram :(`) → Pluma (новое в 074). Иначе рядом с установленным Telegram Desktop Updater перезаписал бы его запись.
- Бинарник в пакете — под именем апстрима (`Telegram.exe`, `Telegram`): Updater сам переименует его в установленный.

### D-077. Апдейтер сравнивает `PlumaBuild`, `AppVersion` — апстрима

- `core/version.h`: после `AppVersion` (не меняется) — `constexpr auto PlumaBuild = N;` (`--build`, в CI `github.run_number`).
- `core/update_checker.cpp`: `AppVersion` → `PlumaBuild` в двух сравнениях (`: uint64(AppVersion);` :883 — версия из `/current4`; `versionNum <= AppVersion` :2116 — готовое обновление); `core/update_channel.h`: `RunningUpdateVersion` строит `MakeUpdateVersion(quint32(PlumaBuild), 0)` — то, что сверяет `VerifyUpdate`. Третьего прежнего сравнения (`int32(version) <= AppVersion`, UnpackUpdate) в 7.4.1 нет.
- Версия пакета в v2 — `<N> << 32`, внутренняя (`Updates::UpdateVersionBase`) — `<N>`, как и номер в `/current4`.
- **Почему не сдвиг `AppVersion`:** tdesktop помечает локальные данные `AppVersion`; версия Pluma выше следующего апстрима заставила бы его неверно читать данные.
- Выпуск — `7.4.1.NNNNN`.

### D-078. Пакеты, упаковщик, выпуск

- `ci/package.sh`: Updater рядом с exe (Windows, Linux), проверка `Contents/Frameworks/Updater` (macOS).
- `ci/pack_update.py` (Python, без `openssl` для v2): `--format v2` — конверт `TDUP` (тело как в Packer: QDataStream Qt_5_1, xz/сырой LZMA; `ed25519.py` — подпись), обратное чтение как в `VerifyUpdate`; `--format v1` — прежний формат Packer для одного выпуска.
- `ci/publish.sh`: формат из `release/update-format`; секреты `PLUMA_UPDATE_KEY_V2_FILE` (v2) и `PLUMA_UPDATE_KEY_FILE` (v1); имена пакетов не менялись (`tx64upd`, `tmacupd`, `tlinuxupd`), сервер не менялся.
- `release/update-format` = `v1` для первого выпуска 7.4.1: установленные 7.0.9 читают только RSA-формат. Новый клиент читает только v2. После этого выпуска — поменять на `v2`; иначе новые клиенты перестанут обновляться (откажутся от v1-пакета). Клиент 7.0.9, не успевший обновиться в окно выпуска, ставится заново с сайта один раз.
- `ci/update-key.sh` + `ci/update-keys-v2.py`: выводят RSA-ключ как раньше и создают Ed25519-ключи в `~/pluma-secrets/desktop` (`update-root.pem` остаётся только там), секрет `PLUMA_UPDATE_KEY_V2`, публичные файлы в `config/update` (коммитить). `config/dev/update` — ключи, закрытой половины которых нет.
- **Проверено (2026-11-09, CachyOS):** образ `centos_env` 7.4.1 и сборка клиента Release с заменами вместо реальных значений (2618/2618, бинарник 507 МБ, Updater 1,6 МБ), запуск под изолированным Xwayland без сети — экран приветствия Pluma; пакет реального размера (99 МБ) принят собственным `VerifyUpdate`/`DecompressUpdatePayload`/`ExtractUpdateFiles` клиента (Linux), файлы совпали; изменённый байт и та же сборка отвергнуты.
- **Не проверено:** полный цикл обновления установленного клиента, первое обновление на Windows и macOS.
- Коммиты: `fb65af9` (packer и выпуск), `d581567` (патч), задача 074.

### D-102. Проверка обновлений раз в 50–70 минут (задача 095)

- **Статус.** Ветка `task/095-update-prompts` pluma-desktop, коммит `7686414` (2026-11-13), не влито, не выпущено. Апстрим v7.4.1, `157f5cfc`.
- **Что и зачем.** Решение владельца 2026-11-13: новый выпуск на сайте доходит до приложений примерно за час. Апдейтер спрашивает `/current4` раз в 50 минут плюс случайные до 20 (50–70 минут), чтобы сто клиентов не шли одновременно. Приложение, чья последняя проверка старше этого, спрашивает при следующем запуске. Обязательных обновлений у апдейтера нет (`current4` несёт только версию и путь пакета, `update_checker.cpp:608-690`).
- **Где.** `Telegram/SourceFiles/config.h:27-28`, `replace` (`UPDATE_DELAY_OLD` → `UPDATE_DELAY_NEW`, в `patch_updates()`): `UpdateDelayConstPart = 8 * 3600` → `50 * 60`, `UpdateDelayRandPart = 8 * 3600` → `20 * 60`, с комментарием `// pluma:`. Читает их `Updater::start` (`core/update_checker.cpp:1726-1739`).
- **Апстрим без правки.** Проверка раз в 8–16 часов при включённом автообновлении.
- **Как проверяется.** `verify_updates` (новый текст ровно один раз, `8 * 3600` в `config.h` нет); `UpstreamTest` (значения на закреплённом апстриме), `test_update_delay_is_verified`, `DAMAGE` (`UpdateDelayConstPart = 12 * 3600`).
- **Не проверено.** Проверка в запущенном приложении (журнал апдейтера, интервал).

## Ссылки pluma.chat (задача 026)

- **Решения владельца (не пересматриваются).** `pluma.chat` — внутренний хост ссылок, как `t.me`: каждый список хостов и регэксп, которые узнают `t.me`/`telegram.me`/`telegram.dog` как свои ссылки, узнаёт и `pluma.chat` — точное имя, без поддоменов-юзернеймов (`web.pluma.chat` и другие — сайты). `t.me`, `telegram.me`, `telegram.dog` остаются внутренними, как в апстриме. Ссылки, которые клиент строит для копирования и показа, — `https://pluma.chat/`, если они не берутся из `me_url_prefix` сервера; ссылки на то, чего в Pluma нет (Premium, Stars, @BotFather и т. п.), не трогаются. Новых текстов интерфейса нет.
- **Источник.** tdesktop `a1e89e1f` (v7.0.9), строки ниже — в закреплённом апстриме (`~/pluma-work/reference-src/tdesktop`, сабмодули `lib_ui` `9e9e5e1f`, `lib_base` `82d182a2`). Исследование: `docs/tasks/026-research/clients.md`, раздел 3; каждая строка перепроверена по исходникам.
- **Где в `ci/patch.py`.** Таблицы `LINK_HOSTS` (распознавание и имена приглашений: файл, текст апстрима, текст Pluma), `LINK_BUILDERS` (файл, текст, число; в каждом `t.me` → `pluma.chat`), `LINKS_KEPT` (что остаётся от `t.me`), функции `links()` (вызывается в `patch()` перед `rebrand()`), `links_edited()` (LF-проверка в `check_upstream()`), `verify_links()` (в `verify()` перед `verify_brand()`), `link_literals()`.

### D-079. `pluma.chat` — внутренний хост ссылок
- **7.4.1 (задача 074).** Хосты, которые открываются без вопроса, апстрим перенёс из регэкспа в `whitelisted_domains` конфига (`core/click_handler_types.cpp:151-156`): список сервера заменяет клиентский `DefaultWhitelistedDomains()`, а сервер Pluma отправляет `["pluma.chat"]` (`teamgramd/bin/app_config.json:84`). Правка в трёх частях (`LINK_HOSTS`, п. 3): `u"pluma.chat"_q` в `DefaultWhitelistedDomains()`; список сервера дополняет клиентский, а не заменяет (иначе `telegram.org`, `telegra.ph`, `fragment.com` и пр. спрашивали бы подтверждение и вырезались бы из био); `HostOpensWithoutAsking` — обёртка над `HostInDomains` в обеих проверках подтверждения (`HiddenUrlRequiresConfirmation`, `UrlRequiresConfirmation`): имена под `pluma.chat` спрашивают, как при старом `^pluma\\.chat$`, это решение владельца. `HostInAnyWhitelist` оставлен широким: он срезает токены чужого входа (`UrlWithoutWebAuthTokens`), и `web.pluma.chat` должен под него попадать. `verify_links()` считает все вызовы `HostInDomains`, `WhitelistedDomains`, `HostOpensWithoutAsking`: новая проверка списка останавливает патч. Коммит `9053859`.
- **Что и зачем.** Ссылка `pluma.chat` (кликнутая, вставленная, перетащенная, переданная при запуске) открывается внутри приложения так же, как `t.me`: юзернейм, приглашение `+hash`, сообщение `c/<id>/<msg>`, наборы стикеров и эмодзи, прокси и остальные пути `t.me`. Сервер отдаёт приглашения, бусты и `me_url_prefix` как `https://pluma.chat/`, а `channels.exportMessageLink` — `https://pluma.chat/<username>/<id>` и `https://pluma.chat/c/<channel_id>/<id>`; без правки клиент открывал бы их в браузере.
- **Где** (`LINK_HOSTS`, точные замены по одному разу; в коде — `// pluma`):
  1. `core/local_url_handlers.cpp:1936`, `TryConvertUrlToLocal` — единственный преобразователь https-ссылок во внутренние (`plm://` после D-014): `^(https?://)?(www\\.)?(telegram\\.(me|dog)|t\\.me)/(.+)$` → `^(https?://)?(?:(www\\.)?(telegram\\.(me|dog)|t\\.me)|pluma\\.chat)/(.+)$`. Группа пути остаётся пятой (`capturedView(5)`), `www.pluma.chat` и поддомены не подходят. Правило поддоменов `user.t.me` (`:1921-1934`) не тронуто.
  1a. Там же, перед этой строкой, — страницы самого сайта `pluma.chat` (`SITE_PATHS`, один список во всех клиентах): корень (пусто, `/`, с `?…`/`#…`) и первые сегменты `iphone`, `ipad`, `android`, `mac`, `windows`, `linux`, `web`, `pero`, `app`, `en`, `dl`, `ios`, `collect`, `assets`, `_l`, `.well-known`, файлы `favicon.svg`, `og.png`, `apple-touch-icon.png`, `404.html`, `progress.json`, без учёта регистра, за сегментом — ничего, `/…`, `?…` или `#…` (`SITE_LINK`). Для них `TryConvertUrlToLocal` возвращает ссылку как есть, и вызывающие открывают её в браузере, как любую внешнюю: `UiIntegration::handleUrlClick` (`core/ui_integration.cpp:406-440`) отдаёт не-`tg://`/`tonsite://`/`internal:` в `File::OpenUrl` (так же уходит `t.me/iv?…`, для которого конвертер тоже возвращает `url`, `:1958-1968`); `HiddenUrlClickHandler::Open` (`core/click_handler_types.cpp:269-300`) — тоже. Без этого `pluma.chat/iphone` и другие страницы сайта открывались бы как профиль. Только `pluma.chat`: `t.me/…` не тронуты. Новая страница сайта — её путь добавляется в `SITE_PATHS` всех клиентов (и в `ReservedUsername` сервера, ADR 0036).
  2. `core/click_handler_types.cpp:81`, `IsTelegramShortLinkHost` — скрытая ссылка (текст со ссылкой под ним) на `pluma.chat` спрашивает подтверждение, как на `t.me`: к `(^|\\.)(telegram\\.(me|dog)|t\\.me)$` добавлено `|^pluma\\.chat$`.
  3. `core/click_handler_types.cpp`, `UrlRequiresConfirmation` — хосты, ссылки на которые открываются без вопроса и остаются в био без Premium (`Info::Profile::StripExternalLinks`, `info/profile/info_profile_values.cpp:81`): с 7.4.1 см. запись в начале D-079.
  4. `boxes/connection_box.cpp:90`, `ExtractLinkCandidates` — ссылки прокси, вставленные в настройки прокси: `(?:(?:www\.)?(?:t\.me|telegram\.me|telegram\.dog)|pluma\.chat)\/[^\s]+`.
  5. `boxes/stickers_box.cpp:2186-2195`, `AddressField::correctValue` — ссылка набора стикеров, вставленная как набор группы: в список срезаемых префиксов после `u"telegram.dog/"_q` добавлено `u"pluma.chat/"_q`.
  6. `boxes/choose_filter_box.cpp:527-528` — ссылка на чат, брошенная на папку (перетащенный юзернейм профиля, который теперь `https://pluma.chat/…`): ветка `startsWith(u"https://pluma.chat/"_q)` → `text.mid(19)` рядом с `https://t.me/` → `mid(13)`.
  7. `chat_helpers/message_field.cpp:574-576`, `IsGoodFactcheckUrl` — к `t.me/`, `https://t.me/` добавлены `pluma.chat/`, `https://pluma.chat/`.
  8. `settings/sections/settings_information.cpp:1232` — поиск по настройкам находит юзернейм и по слову `pluma.chat` (ключевые слова, не текст интерфейса).
  9. Сабмодуль `Telegram/lib_ui`, `ui/text/text_entity.cpp:449`, `CreateValidTopDomains` — после `cat` добавлен домен `chat`: ссылка без схемы `pluma.chat/name` (так приложение показывает юзернейм, `Session::createInternalLink`) — ссылка в текстах, которые клиент размечает сам (био, описания и т. п.), как `t.me/name` (`me` в списке есть). Без схемы проверка верхнего домена (`text_entity.cpp:1786-1789`) отбрасывала `.chat`.
- **Проверка.** `verify_links()`: в каждом файле `LINK_HOSTS`/`LINK_BUILDERS` `pluma.chat` в строковых литералах ровно столько раз, сколько ставят правки; `addOne(QString::fromLatin1("chat"));` в `text_entity.cpp` ровно один раз (иначе апстрим добавил домен сам — правку убрать). `UpstreamTest.test_links`: регэкспы берутся из пропатченных исходников (литералы C++ раскрываются) и прогоняются в Python — `https://pluma.chat/durov`, `pluma.chat/+AbC-d_1`, `HTTP://PLUMA.CHAT/c/1/2`, `addstickers/…`, `t.me`, `www.telegram.me`, `telegram.dog` дают путь в группе 5; `web.pluma.chat`, `www.pluma.chat`, `notpluma.chat`, `pluma.chat.example.com`, `pluma.chat/` без пути, `example.com/pluma.chat/x` — нет; `IsTelegramShortLinkHost` и `UrlRequiresConfirmation` — по таблице хостов (`pluma.chat`, `PLUMA.chat` да; `web.pluma.chat`, `evilpluma.chat`, `pluma.chat.example.com` нет; `t.me`, `user.t.me`, `telegram.org` как в апстриме); регэксп прокси находит `pluma.chat/proxy?…` и `www.t.me/socks?…`; каждый файл отличается от апстрима только своими правками (с учётом `plm://`, `SAVED_TAGS`, `QR_COLORS`, `CODE_NAMES`). Страницы сайта: `verify_site_links()` (из `verify_links()`) — проверка в `TryConvertUrlToLocal` ровно одна, стоит до `telegramMeMatch` и сразу `return url;`; её регэксп читается из пропатченного исходника и прогоняется в Python на корне и каждом пути `SITE_PATHS` (с `/…`, `?…`, `#…`, в верхнем регистре) и на ссылках, которые остаются внутри (`durov`, `+AbC`, `c/1/2`, `iphones`, `xapp`, `en_us`, `favicon.svgx`, `faviconxsvg`, `web.pluma.chat`, `www.pluma.chat/iphone`, `t.me/iphone`). `UpstreamTest.test_links` проверяет то же из исходника, `test_site_links_are_verified` — что `verify()` останавливается на выброшенном пути, без корня, с `.*` вместо `[/?#].*`, с неэкранированной точкой, без `return url;` и при проверке, перенесённой ниже `telegramMeMatch`. Отдельно регэкспы пропатченного файла прогнаны через `QRegularExpression` Qt 6 (CaseInsensitive): страницы сайта уходят в браузер, `durov`, `iphoneuser`, `faviconxsvg`, `t.me/iphone` — в приложение. `DAMAGE` (5): изменённый регэксп `TryConvertUrlToLocal`, `IsTelegramShortLinkHost`, список `UrlRequiresConfirmation`, регэксп прокси, домен `chat`, уже добавленный апстримом.
- **Если апстрим сдвинет.** Любой изменённый якорь → `PatchError` с файлом. Новый список хостов с `t.me` в другом файле → `verify_links()` (число `t.me` не совпадёт с `LINKS_KEPT`) — решить, добавлять ли туда `pluma.chat`.
- **Апстрим до правки / официальный клиент.** Только `t.me`, `telegram.me`, `telegram.dog` (и их поддомены в двух списках `click_handler_types.cpp`); `pluma.chat` — внешняя ссылка, открывается в браузере после подтверждения для скрытых ссылок.
- **Системные ссылки.** Desktop не регистрирует обработчик https: страница `pluma.chat`, открытая в браузере, передаёт ссылку приложению через `plm://` (как кнопки `tg://` на страницах `t.me`). Здесь ничего не меняется.
- **Коммит.** `f608f06` (от `21a2f74`), влито в `main` (`28b85c8`, PR #2), 2026-11-06, задача 026.

### D-080. Ссылки, которые клиент строит сам, — `pluma.chat`
- **Что и зачем.** Большинство ссылок Desktop строит от `me_url_prefix` сервера (`mtproto/mtproto_config.cpp:257`, `main/main_session.cpp:72-93` `ValidatedInternalLinksDomain`, `:466-490` `createInternalLink*`) — на Pluma это уже `https://pluma.chat/`. Остальные зашиты как `t.me`; в каждом `t.me` → `pluma.chat` (`LINK_BUILDERS`, точные замены с числом):
  - `mtproto/mtproto_config.h:32` `internalLinksDomain = u"https://t.me/"_q` (1) — префикс до прихода конфига и когда `me_url_prefix` сервера не ссылка;
  - `boxes/language_box.cpp:535` `u"https://t.me/setlanguage/"_q` (1) — ссылка языка, которую копирует «Поделиться»;
  - `iv/iv_rich_message_html_export.cpp:352, 972` `u"https://t.me/"_q` (2) — ссылки упоминаний и каналов в HTML форматированного сообщения;
  - `history/history_item.cpp:6317`, `history/view/history_view_element.cpp:1787`, `history/admin_log/history_admin_log_item.cpp:751` `u"https://t.me/c/%1/%2"_q` (по 1) — ссылки тем форума в служебных сообщениях и журнале действий. Исследование относило их к внутренним; по коду они завёрнуты в `internal:wrapped?url=` (`UrlClickHandler::EncodeInternalWrappedUrl`, lib_ui `ui/basic_click_handlers.cpp:83-101`), но `readable()` (подсказка) и «Копировать ссылку» (`HiddenUrlClickHandler::copyToClipboardText`, `core/click_handler_types.cpp:234-245`) отдают пользователю сам `https://t.me/c/…`. Открываются по-прежнему внутри (D-079, п. 1);
  - `settings/sections/settings_information.cpp:641` `"t.me/username"` (1) — заглушка юзернейма в настройках, пока его нет;
  - `boxes/peers/create_managed_bot_box.cpp:270` `u"t.me/"_q + full` (1) — подпись со ссылкой юзернейма нового управляемого бота.
- **Проверка.** `verify_links()` (через `LINKS_KEPT`: в этих файлах `t.me` остаётся только там, где он в таблице); `test_links` проверяет тексты и что в файлах `LINK_BUILDERS` не осталось `"https://t.me/` (кроме `create_managed_bot_box.cpp`, где остаётся @BotFather). Без `LINK_HOSTS` и `LINK_BUILDERS` `test_links` падает на `verify_links()` (проверено). `DAMAGE` (2): иной `internalLinksDomain` апстрима, иная ссылка темы.
- **Апстрим до правки.** Эти ссылки — `t.me`, независимо от сервера.
- **Коммит.** `f608f06`, влито в `main` (`28b85c8`, PR #2), 2026-11-06, задача 026.

### D-081. Имя ссылки-приглашения в списке — только хеш
- **Что и зачем.** Список ссылок-приглашений чата и общей папки показывает ссылку без меток как хеш: апстрим срезает `https://`, `t.me/+`, `t.me/joinchat/`. Для `https://pluma.chat/+hash` осталось бы `pluma.chat/+hash`; добавлен ещё один срез `pluma.chat/+` (`LINK_HOSTS`).
- **Где.** `boxes/peers/edit_peer_invite_links.cpp:297-308` (`Row::generateName`) и `boxes/filters/edit_filter_links.cpp:264-275` (`LinkRow::generateName`): после `.replace(u"t.me/joinchat/"_q, QString())` — `.replace(u"pluma.chat/+"_q, QString())`.
- **Что не меняется.** Журнал действий (`history/admin_log/history_admin_log_item.cpp:446-453`, `GenerateInviteLinkText`) в апстриме срезает только `https://` и `t.me/joinchat/` и показывает `t.me/+hash`; у Pluma там будет `pluma.chat/+hash` — то же поведение. `joinchat/` у `pluma.chat` сервер не выдаёт.
- **Проверка.** `test_links` (текст среза); `LINKS_KEPT` (срезы `t.me` на месте); `DAMAGE` (1): изменённый срез `joinchat`.
- **Коммит.** `f608f06`, влито в `main` (`28b85c8`, PR #2), 2026-11-06, задача 026.

### Ссылки на конференции (задача 117): правок нет
- **Ссылка `https://pluma.chat/call/<slug>`** открывается внутри по D-079: `pluma.chat` есть в `telegramMeMatch`, `call` нет в `SITE_PATHS`, а апстрим сам переводит путь `call/<slug>` в `plm://call?slug=` (`core/local_url_handlers.cpp:2220-2222`, знаки slug `[a-zA-Z0-9._-]`; обработчик `ResolveConferenceCall`, `:2000-2003`, `:1801-1815`, затем `phone.getGroupCall` с `inputGroupCallSlug`, `window/window_session_controller.cpp:1120-1135`). slug сервера — 22 знака base64url — под этот набор подходит. Тот же разбор нужен окну «Создать звонок» (`ExtractConferenceSlug`, `calls/group/calls_group_common.cpp:529-541`): от хоста и схемы результат не зависит. Литералов `t.me/call` в `calls/` нет.
- **Зеркало `pluma.sckra.dev`** клиент своим хостом не считает: его ссылка открывается в браузере, и страница службы `links` передаёт её в приложение через `plm://call?slug=` (решение 2 брифа 117: сервер строит ссылки только на `pluma.chat`).
- **Конференции без условий клиента.** «Создать звонок» (`calls/calls_box_controller.cpp:799` → `MakeConferenceCall`, `calls/group/calls_group_common.cpp:488`), приглашение из звонка (`calls/group/calls_group_invite_controller.cpp:1154`); «добавить» в звонке один на один — только по `phoneCall.conference_supported` (`calls/calls_call.cpp:1106`), сервер ставит его всегда; предел `conference_call_size_limit` (`main/main_app_config.cpp:154-158`), сервер отдаёт 100. Правки задачи 094 сохраняют ветки конференции: `e2e()` = `conference() || !videoStream()`, ветка «последний блок перед входом» для конференции пропускается, как у апстрима.
- **Проверка.** Регэкспы `SITE_LINK` и `telegramMeMatch` из `ci/patch.py` (`origin/main` `deb13f9`) прогнаны на `pluma.chat/call/<slug>` (внутренняя, не страница сайта) и `pluma.sckra.dev/call/<slug>` (не внутренняя). Апстрим — tdesktop v7.4.1 `157f5cfc8`. Не проверено в собранном клиенте. 2026-11-21.

### D-082. Что остаётся от `t.me` (`LINKS_KEPT`)
- **7.4.1 (задача 074).** `core/local_url_handlers.cpp` 4 (`name.t.me` как TON-DNS-имя → `t.me/name`), новый файл `tgw/tgw_bridge.cpp` 1 (ответ виджета, не ссылка). Хост-лист: `DefaultWhitelistedDomains` (`core/click_handler_types.cpp`) вместо регэкспа — см. D-079; добавлено `pluma.chat`, для открытия без вопроса — только точное имя (`HostOpensWithoutAsking`).
- **Что.** Итоговая проверка `verify_links()` считает `t.me` (`t.me`, `t\.me`, `t\\.me`) в строковых литералах всех исходников (комментарии не считаются, `link_literals`) и сравнивает с таблицей по файлам. Остаются:
  - хосты, узнаваемые как свои, рядом с `pluma.chat`, и правило `user.t.me`: `core/local_url_handlers.cpp` 3, `core/click_handler_types.cpp` 2, `boxes/connection_box.cpp` 1, `boxes/stickers_box.cpp` 2, `boxes/choose_filter_box.cpp` 1, `chat_helpers/message_field.cpp` 2, `settings/sections/settings_information.cpp` 1 (ключевое слово поиска);
  - срезы имён приглашений: `boxes/peers/edit_peer_invite_links.cpp` 2, `boxes/filters/edit_filter_links.cpp` 2, `history/admin_log/history_admin_log_item.cpp` 1 — ссылки, выданные раньше, по-прежнему показываются хешем;
  - внутреннее: `ui/chat/attach/attach_bot_webview.cpp` 1 (`web_app_open_tg_link` мини-приложения: путь превращается в `https://t.me…` и сразу открывается внутри, `:2809`, пользователю не показывается);
  - описание экспериментальной опции кнопки избранной папки: `window/window_filters_favorite.cpp` 1 («opens a plm:// or t.me/ link» — какие ссылки она принимает);
  - Telegram-only, чего в Pluma нет: `settings/sections/settings_premium.cpp` 1 (счёт Premium `t.me/$slug`), `dialogs/suggestions/suggestion_premium_grace.cpp` 1 (@premiumbot), `dialogs/ui/dialogs_suggestions.cpp` 1 и `boxes/peers/create_managed_bot_box.cpp` 1 (@BotFather), `boxes/sticker_set_box.cpp` 1 (@stickers).
- **Проверка.** `verify_links()`; `BrandTest.test_link_literals` (подсчёт по литералам, комментарии и `part.messages`/`at.me`/`web.pluma.chat` не считаются); `DAMAGE` (2): новая ссылка `https://t.me/durov` в `core/sandbox.cpp`, пропавшая `t.me/stickers` в `sticker_set_box.cpp`.
- **Если апстрим сдвинет.** Новое `t.me` в любом файле → ошибка с именем файла: решить — строит ли клиент ссылку (в `LINK_BUILDERS`), узнаёт ли хост (в `LINK_HOSTS`) или это Telegram-only (в `LINKS_KEPT` с причиной).
- **Тексты `lang.strings` не тронуты.** Во встроенном английском `t.me` есть в `lng_group_about3` («Public links such as t.me/title»), `lng_factcheck_links`, `lng_premium_double_limits_about_links#one/#other` (Premium), `lng_translate_cocoon_text_link`, `lng_telegram_features_url` (Telegram). Это тексты языкового пакета; правка встроенного английского разошлась бы с пакетом сервера — открытый вопрос ниже.
- **Коммит.** `f608f06`, влито в `main` (`28b85c8`, PR #2), 2026-11-06, задача 026.

### D-086. Манифест и корневой ключ Ed25519 (см. D-075)
- **Проверка.** `check_update_keys` (в `Config` и в `verify_updates`): корневой ключ не Telegram, подпись манифеста проверяется (`ed25519.verify`), формат как у `ParseVerifiedManifest`, единственный канал `stable`, ключи манифеста — Ed25519, не Telegram. `DAMAGE`: `UPDATE_ROOT`, `UPDATE_MANIFEST`; `test_update_keys_are_verified`, `ConfigTest.test_rejects`.

### D-087. Имена файлов обновления, цель macOS, LZMA Windows
- **Что и зачем.** `FindUpdateFile` (`core/update_checker.cpp:351`): регулярное выражение принимает и `tx64upd<N>|tmacupd<N>|tlinuxupd<N>` — так называются пакеты на сервере (`pkg/appreleases`); `TargetFromPlatformKey` (`core/update_verify.cpp`): `armac` → `Mac/X64`, чтобы один универсальный пакет подходил обоим процессорам; `DecompressUpdatePayload` (`core/update_unpack.cpp:155-163`): убрано требование прочитать весь сжатый блок — LZMA из Python `lzma` кончается маркером конца (проверено: декодер `eof` только после последнего байта), `LzmaUncompress` останавливается раньше. Полезная нагрузка уже подписана до распаковки.
- **Проверка.** `test_updates`, `DAMAGE`, `verify_updates` (`UPDATE_FILE_NEW`, `UPDATE_TARGET_NEW`, `UPDATE_LZMA_NEW`).

### D-088. Кошелёк выключен по умолчанию
- **Что и зачем.** `AppConfig::walletAvailable` (`main/main_app_config.cpp`): значение по умолчанию `false` вместо `true`, правка в `PREMIUM_FOR_EVERYONE_EDITS`. Сервер не обслуживает кошелёк и `wallet_available` не шлёт; без правки при старте появился бы пункт «Кошелёк» и трафик на `toncenter.com`. Сервер сможет включить его ключом `wallet_available` в `help.getAppConfig`.
- **Проверка.** `test_wallet_is_off`; `verify_premium_for_everyone`.

### D-089. Внешние хосты в литералах: `HOSTS_KEPT`
- **Что и зачем.** `verify_hosts`: в строковых литералах исходников хосты Telegram и TON (`telegram.org`, `telegram.me`, `telegram.dog`, `telegra.ph`, `fragment.com`, `toncenter.com`, `tonviewer.com`) сверяются с таблицей по файлам; новый литерал останавливает патч.
- **Проверка.** `test_new_hosts_stop_the_patch`.

### D-090. Тесты апстрима вне проверок
- `Tree.sources()` пропускает `Telegram/SourceFiles/test/`, `gram/tests/`, `tests/`: это тестовый стенд апстрима, в Release не компилируется (`_DEBUG` или `TDESKTOP_RELEASE_TEST_HARNESS`, выключен), в нём образцы ссылок и имён.

---

## Пробелы и открытые вопросы

- Баннер и подарки (D-048…D-050), исправление D-070 и теги «Избранного» (D-073) не проверяются `verify()`, только тестом на закреплённом апстриме.
- D-025 (`keepContrast`) не имеет собственного утверждения в тестах — держится только точностью замены.
- Иконка macOS 26 (D-020), упаковка, сборочные флаги (D-010, D-060…D-063) проверяются только самой сборкой в CI.
- Windows-сборка не подписана; на Windows проверена под Wine (задача 006).
- Ссылки `pluma.chat` (задача 026, D-079…D-082): сборка клиента и поведение на стенде не проверены — только применение патча к закреплённому апстриму и тесты.
- Тексты с `t.me` во встроенном английском и в языковом пакете сервера (`lng_group_about3` «Public links such as t.me/title», `lng_factcheck_links` «Only **t.me/** links are allowed.»): менять ли их на `pluma.chat` — вопрос к пакету сервера, не к патчу (D-082).
- Вставка `plm://`-ссылки прокси в настройках прокси: регэксп `ExtractLinkCandidates` (`boxes/connection_box.cpp:90`) ищет `tg:\/\/`, которого D-014 не меняет (там нет `tg://` подряд), поэтому `plm://proxy?…` из буфера кандидатом не находится. Не исправлено: к задаче 026 не относится.
- Пути сайта `pluma.chat`, похожие на юзернейм (`/privacy`, `/download` и т. п.), клиент теперь открывает как юзернейм внутри (как любой путь `t.me`); список зарезервированных путей — в `docs/tasks/026-research/site.md`, п. 3.

### D-084. Premium для всех: звезда, раздел Premium, статус (задача 071)
- **Статус.** Ветка `task/071-premium-for-everyone` (`eb3a112`), не влита, не выпущена (2026-11-09).
- **Что и зачем.** Сервер ставит флаг `premium` всем (ADR 0041).
- **Где** (`PREMIUM_FOR_EVERYONE_EDITS` в `ci/patch.py`):
  - `Session::premiumBadgesShown` — только режим поддержки: звезды нет (`Badge::setContent`, `unread_badge.cpp`);
  - `BuildPremiumSection` — по `premiumCanBuy` (с задачи 105 — только кнопки покупки, Business виден, D-103);
  - `MainMenu::setupSetEmojiStatus` скрывает ссылку статуса: сервер не обслуживает `account.updateEmojiStatus`.
- **7.4.1 (задача 074), места, которых патч 071 не закрывал.** Там же:
  - `history_view_message.cpp` (`validateFromNameText`): звезда после имени отправителя в группе; место под значок остаётся только для эмодзи-статуса;
  - `settings_privacy_security.cpp` (`AddPrivacyPremiumStar`): звезда на строках приватности;
  - `menu/menu_emoji_status.cpp` (`AddSetAsStatusAction`, новый файл): пункт «поставить статусом» в меню эмодзи;
  - `history_view_compose_controls.cpp` (`refreshSendGiftToggle`, новая копия D-049): кнопка подарка у поля ввода раздела чата — по `premiumCanBuy`;
  - `info_profile_qr_gifts.cpp` (`BrowseShownValue`, новый экран QR): переход в магазин подарков со своего профиля — по `premiumCanBuy`.
- **Задача 080 (2026-11-12).** Скрытие кнопки расшифровки (`history_view_document.cpp`, `history_view_gif.cpp`) снято: сервер обслуживает `messages.transcribeAudio` всем, у всех Premium (ADR 0041). Кнопка — апстрима, без правок (см. D-095).
- **Не закрыто.** `dialogs_inner_widget_accessibility.cpp` (3 места): экранный диктор называет любого пользователя словом Premium (`lng_premium`), так как флаг есть у всех; на экране этого нет.
- **Как проверяется.** `verify_premium_for_everyone`, `PremiumForEveryoneTest`, `test_no_star_or_store_on_new_surfaces`.

### D-085. Бустов нет: свои реакции и цвета без уровня, пункты и ссылка убраны (задача 071)
- **Статус.** Ветка `task/071-premium-for-everyone` (`a1b03bc`, `e0c615d`, `ea02704`), не влита, не выпущена (2026-11-09).
- **Что и зачем.** `premium.getBoostsStatus` отвечает уровнем 0; ничего не ждёт уровня.
- **Где** (`PREMIUM_FOR_EVERYONE_EDITS` в `ci/patch.py`):
  - `edit_peer_info_box.cpp`: `allowedCustomReactions` = `maxBoostLevel` (жёсткий лимит), этим снято и сравнение в `edit_peer_reactions.cpp:981`, и подсказка об уровне;
  - `api_peer_colors.cpp`: `requiredLevelFor` → 0;
  - `window_peer_menu.cpp`: пункты «Бустить» и «Бусты» убраны;
  - `window_session_controller.cpp`: ссылка `boost` открывает канал;
  - `edit_peer_permissions_box.cpp`: «Не ограничивать бустеров» скрыто;
  - `edit_peer_color_box.cpp`: подпись о бустах в цветах группы (`CreateBoostLevelContainer`) не создаётся.
- **Как проверяется.** `verify_premium_for_everyone`, `PremiumForEveryoneTest`; якоря — на `a1e89e1`. Компиляция и окно клиента не проверены.

### D-103. Telegram Business снова виден, без переключателя рекламы (задача 105)
- **Статус.** Ветка `task/105-client-patches` pluma-desktop поверх `origin/main` (`b2bd876`), коммит `91281bb`, не влита, не выпущена (2026-11-16). Апстрим v7.4.1, `157f5cfc`.
- **Что и зачем.** Задача 105 (ADR 0067): сервер обслуживает Telegram Business всем с Premium, а Premium у всех (ADR 0041). Частичный откат D-084 и скрытие рекламы:
  - кнопка Business лежит в `BuildPremiumSection` (`settings/sections/settings_main.cpp:501-575`), которую D-084 прятал целиком при `!premiumCanBuy()`. Теперь раздел — апстримовский (`if (!session->premiumPossible()) return;`, у всех с Premium он есть), а под `if (session->premiumCanBuy())` только кнопки покупки: Premium, звёзды, TON (вместе с `credits().load()` и `tonLoad()`). Кнопка Business и разделитель раздела видны всем; кнопка подарка — под своим апстримовским `premiumCanBuy`;
  - раздел Business у пользователя с Premium открывает редакторы; `BuildSponsoredSection` (`settings_business.cpp:298-406`, «Не скрывать рекламу» и запись поиска `business/sponsored`) не вызывается (`:523`): рекламы в Pluma нет, `account.toggleSponsoredMessages` сервер не обслуживает (ADR 0067, п. 7). Функция помечена `[[maybe_unused]]` (она в безымянном пространстве имён). Ссылка `settings/business/do-not-hide-ads` (`core/deep_links/deep_links_settings.cpp:1659-1665`) только открывает раздел: `checkHighlightControl` пропускает пустую кнопку (`window/window_controller.cpp:704`).
- **Где** (`BUSINESS_EDITS`, `business()` в `ci/patch.py`, после `premium_for_everyone`): `settings_main.cpp` — открытие условия перед `main/premium` и закрытие перед `main/business` (две правки, тело не переиндентировано); `settings_business.cpp` — `[[maybe_unused]]` у объявления и комментарий `// pluma:` вместо вызова. Из `PREMIUM_FOR_EVERYONE_EDITS` убрана правка раннего выхода `BuildPremiumSection`.
- **Апстрим без правки.** Раздел, кнопка и экран — как у Telegram с Premium, с кнопками Premium, звёзд и переключателем рекламы.
- **Как проверяется.** `verify_business`: каждая правка на месте ровно раз, прежнего текста нет; `BUSINESS_KEPT` — ранний выход по `premiumPossible` и кнопка Business апстрима есть ровно раз (скрыть раздел, как в 071, или сдвинутый апстрим останавливают сборку); вызова `BuildSponsoredSection(builder` нет. `BusinessTest`: ни одна правка 071 не трогает `BuildPremiumSection`, применение и повторный прогон (кнопки покупки внутри условия, Business после него, скобки сбалансированы), изменённый апстрим, откат каждой правки, раздел, скрытый как в 071, вызов, добавленный снова. `DAMAGE` — порча каждой правки и каждого опорного текста на закреплённом апстриме. Полный `patch.py` на копии апстрима `157f5cfc` — проходит, в диффе только эти места. `python3 -I ci/patch_test.py` со `./upstream`: 117 тестов, OK.
- **Не проверено.** Компиляция (MSVC, clang, gcc) и окно клиента: кнопка Business в настройках, раздел без переключателя рекламы, поиск (строка `TESTING-BACKLOG`, задача 105).

### D-104. Большие файлы через HTTPS-CDN (задача 107)
- **Статус.** Ветка `task/107-desktop-https-cdn` pluma-desktop поверх `origin/main` (`b2bd876`), коммит `c7dc387`, не влита, не выпущена (2026-11-16). Апстрим v7.4.1, `157f5cfc`.
- **Что и зачем.** Задача 107 (ADR 0071): большие файлы приходят по HTTPS с CDN сервера; ключ, IV и хэши — по MTProto из дома. Признак сессии — `pluma_cdn` = 1 в `params` `initConnection`, а не флаг `cdn_supported`: апстрим ставит флаг на каждый облачный файл (`storage/download_manager_mtproto.cpp:580-582`). Клиент сам берёт зашифрованные блоки по адресу из `file_token` редиректа и расшифровывает и сверяет их так же, как блоки `upload.getCdnFile` апстрима.
- **Где** (`CDN_HTTPS_EDITS`, `cdn_https()` в `ci/patch.py`, после `call_colors`):
  - новые `storage/download_cdn_https.{h,cpp}` (`CdnHttpsLoader`): свой `QNetworkAccessManager` в своём `QThread`, как `WebLoadManager` (`storage/file_download_web.cpp:154-169`), результаты на главном потоке через `crl::on_main`; `GET` одного блока с `Range: bytes=a-b`, без кэша (`AlwaysNetwork`, у менеджера кэша нет), без редиректов (`ManualRedirectPolicy`), без cookie, `Accept-Encoding: identity`, `User-Agent: Pluma`. Принимается только 206 с `Content-Range` ровно `bytes a-b/total` (конец обрезан по размеру файла, `total` — размер, известный клиенту) и телом `b−a+1`. Таймауты: 5 с до ухода запроса (`requestSent`, либо начало ответа), тишина 10 с (`setTransferTimeout`), весь запрос 30 с; сеть (и оборванное тело), таймаут, 5xx — один повтор через 300–800 мс; TLS и истёкший весь запрос — без повтора. Id запросов отрицательные: id MTProto положительны (`GetNextRequestId`, `mtproto/mtp_instance.cpp:45-51`). Разбор `file_token`: `PLH1` ‖ id[32] ‖ exp u32 BE ‖ URL (UTF-8, строго, без `userinfo`), только `https://`. Перерыв: 3 транспортных отказа подряд — 10 минут без `cdn_supported` во всём приложении. Прокси: разрешено без прокси и с SOCKS5/HTTP (они несут HTTP приложения, `Sandbox::refreshGlobalProxy`, `core/sandbox.cpp:714-731`); MTProto- и WEB-прокси — без CDN. В логах — хост, статус, смещение;
  - `download_manager_mtproto.{h,cpp}`: `cdn_supported` — только при разрешении, без отката этой загрузки и при известном размере файла (новый виртуальный `cdnHttpsFileSize()`, переопределён в `storage/file_download_mtproto.h` — `fullSize()` и `media/streaming/media_streaming_loader_mtproto.h` — `_size`); `switchToCDN` (`:982-992`) принимает токен `PLH1` как HTTPS-адрес без сессии к `dc_id`; новый адрес с тем же ключом не перезапускает идущие запросы; `sendRequest` (`:519-528`) шлёт HTTPS-запрос; расшифровка и сверка хэша `cdnPartLoaded` (`:685-721`) вынесены в `cdnBytesReceived` для обоих путей, блок попадает в файл только с хэшем (нет хэша — `upload.getCdnFileHashes` у мастера); 403/410 — новый адрес у мастера (`getFile` с `cdn_supported`), не больше 3 раз за загрузку; любая другая ошибка, включая неверный хэш (`cancelOnFail` апстрима, `:710-714`, `:768-773`, `:790-796`) и отказ `getCdnFileHashes`, — `fallBackToMaster` (при неверном хэше в ответе `getCdnFileHashes` — от испорченного блока, а не от смещения запроса хэшей: тот блок мог уже лечь в файл, а повторная запись сбила бы `_skippedBytes`, `storage/file_download.cpp:377-410, 443-446`): остаток загрузки и блоки, ждущие хэшей, — из дома без флага, записанные блоки остаются; `upload.reuploadCdnFile` для HTTPS не вызывается; `cancelRequest` (`:898-909`) и перепосылка `changeCDNParams` (`:1033-1035`) отменяют HTTPS-запрос в загрузчике (`abortRequest`);
  - `mtproto/session_private.cpp` (`prepareInitParams`, `:549-570`): `pluma_cdn` = jsonNumber 1 рядом с `tz_offset`;
  - `Telegram/CMakeLists.txt`: два новых файла перед `storage/download_manager_mtproto.cpp`.
- **Dev-сборка.** `ci/configure.sh dev` передаёт `--dev-cdn-http $PLUMA_SERVER_IPV4` (`127.0.0.1`): тогда `UrlFromToken` принимает ещё `http://` к этому адресу и только к нему. Сборка `server` этого разрешения не содержит.
- **Апстрим без правки.** Сессии к CDN-датацентрам, `help.getCdnConfig`, `upload.getCdnFile` и `upload.reuploadCdnFile` остаются для редиректа без `PLH1` (сервер такого не шлёт). Статистики трафика загрузок в tdesktop нет (п. 12 контракта неприменим).
- **Как проверяется.** `verify_cdn_https`: новые файлы ровно такие, как в `patch.py` (для `server` — без `http://`; dev-разрешение в сборке `server` останавливает её отдельной ошибкой); каждая правка на месте ровно раз, прежнего текста нет; `CDN_HTTPS_GUARDS` — число `f_cdn_supported`, `upload.getCdnFile`, `reuploadCdnFile`, отмен в MTProto, `abortRequest`, `fallBackToMaster`, `cdnBytesReceived`, `changeCDNParams`, `pluma_cdn`, строк CMake; `f_cdn_supported` ни в одном другом исходнике; ни одна строка `LOG`/`DEBUG_LOG` в загрузчике и `download_manager_mtproto.cpp` не пишет адрес, токен, ключ, IV или байты. Тесты: `test_cdn_https`, `test_cdn_https_of_a_development_build`, `test_cdn_https_is_verified`, `test_cdn_https_files_are_new`, `ConfigTest.test_rejects` (`--dev-cdn-http` не IP), `DAMAGE` — порча каждой правки на закреплённом апстриме и `f_cdn_supported` в другом файле. Полный `patch.py` на копиях апстрима `157f5cfc` (`server` и `dev`) — проходит. `python3 -I -m unittest discover -s ci -p '*_test.py'` со `./upstream`: 156 тестов, OK.
- **Не проверено.** Компиляция (MSVC, clang, gcc) и работа клиента против стенда с фальшивым CDN (часть D задачи 107): загрузка видео 5 МБ, `/_ctl/down`, `/_ctl/tamper`, `/_ctl/badrange`, `/_ctl/full200`, SOCKS5. Что `QNetworkReply::requestSent` приходит и для запроса по HTTP/2 (если нет — таймаут 5 с считается до начала ответа, запрос повторяется один раз); что `setTransferTimeout(int)` не помечен устаревшим в Qt 6.11.

### D-105. Выбор места на MapLibre GL JS (задача 112, часть F)
- **Статус.** Ветка `task/112-maplibre` pluma-desktop поверх `origin/main` (`3028cf0`), не закоммичена, не влита, не выпущена (2026-11-17). Апстрим v7.4.1, `157f5cfc`; `lib_webview` подмодуля на `c48c5f69` (выгружен для чтения в `~/pluma-work/reference-src-new/tdesktop-submodules/lib_webview`).
- **Что и зачем.** Пункт «Геопозиция» апстрима есть, только если в app config есть токен Mapbox `tdesktop_config_map.maps` (`LocationPicker::Available`, `ui/controls/location_picker.cpp:343-351`); страница выбора грузит Mapbox GL JS 3.4.0 с `api.mapbox.com` (`:111-112`). Сервер Pluma (часть D) кладёт в `maps` адрес своих карт `https://<домен>/<ключ>`, в `pluma_maps_styles` — языки подписей. Клиент показывает свою векторную карту с тайлами дома; ни одного запроса к Mapbox.
- **Чтение `lib_webview` (`c48c5f69`).**
  - macOS: страница — `desktopappresource://domain/location/picker.html` (`webview/platform/mac/webview_mac.mm:46-47`, `:893-901`); запрос `desktopappresource://domain/<host>/<путь>` при `<host>` = `dataRequestRedirectHost` уходит через `NSURLSession` на `https://<host>/<путь>` с `Referer: http://desktop-app-resource/page.html`, код и заголовки ответа передаются странице (`processRedirect`, `:578-651`; `IsAllowedRedirectUrl`, `:191-204`: только https, порт пустой или 443, без userinfo).
  - Linux: страница — `http://127.0.0.1:<порт>/` с Basic-паролем (`platform/linux/webview_linux_webkitgtk.cpp:71`, `:1998`); перенаправление — `QNetworkAccessManager` (`platform/linux/webview_linux_http_server.cpp:101-180`: только https, без порта и userinfo; ответ всегда `200 OK` с `Content-Type`, `Content-Encoding`, `Content-Length` источника и `Cache-Control: no-store`).
  - Windows: страница — `http://desktop-app-resource/` (`platform/win/webview_windows_edge_chromium.cpp:49-50`), `dataRequestRedirectHost` WebView2 не читает: внешние запросы идут сами, нужен CORS сервера (часть C, `Access-Control-Allow-Origin: *`).
  - Выбор: как в апстриме для Mapbox — на macOS и Linux через перенаправление (`dataRequestRedirectHost` = хост сервера), на Windows напрямую. Апстримовский `picker.js:54-56` переписывал API Mapbox на `<origin>/api.mapbox.com` при хосте страницы не `desktop-app-resource`; наш `picker.js` делает то же через `transformRequest` MapLibre для всех адресов сервера (стиль, TileJSON, тайлы, шрифты, спрайты — все запросы MapLibre 5.24.0 проходят `RequestManager.transformRequest` в главном потоке: `src/ui/map.ts:2166`, `src/style/style.ts:433`, `src/source/load_tilejson.ts:29`, `src/source/vector_tile_source.ts:207, 274`, `src/style/load_glyph_range.ts:16`, `src/style/load_sprite.ts:42, 45`; адрес не http(s) из воркера уходит в главный поток, `src/util/ajax.ts:254-268`).
- **Где** (`LOCATION_PICKER_EDITS`, `maplibre_picker()` в `ci/patch.py`, после `cdn_https`):
  - `ui/controls/location_picker.cpp`: `#include <QtCore/QUrl>`; `MapsBase` — значение `maps` как адрес: https, без порта, userinfo, query и фрагмента (иначе перенаправление `lib_webview` его не примет), иначе пункта нет (`Available`, `:350`); `MapsStyle` — язык подписей по правилу bff (`docs/ops/maps.md`, «Языки подписей»: язык интерфейса, если сервер его рисует; `be, kk, ky, tg, uz, hy, az` → `ru`; иначе `en`; если выбранного нет в `pluma_maps_styles` — первый из списка; пустой список — правило как есть); `PickerContent` (`:111-112`) — `/location/maplibre-gl.js` и `.css` из ресурсов (имена проходят проверку `:557`); `.dataRequestRedirectHost` (`:406`) — хост сервера (`QUrl::FullyEncoded`); событие страницы `error` (MapLibre не запустился: нет WebGL 2) — кнопка «Отправить» удаляется, веб-вью закрывается, показывается ошибка веб-вью апстрима (`showWebviewError`, `:572`); `mapReady` (`:650-656`) передаёт `base` и `style` (через `EscapeForScriptString`) вместо `token`;
  - `ui/controls/location_picker.h`: поле `LocationPickerConfig::mapsStyles`;
  - `pluma_maps_styles` передают четыре места, открывающие выбор: `inline_bots/bot_attach_web_view.cpp:286-296`, `iv/editor/iv_editor_session.cpp:235-245`, `boxes/create_poll_box.cpp:2598-2601`, `settings/business/settings_location.cpp:72-82`; пятое (`create_poll_box.cpp:2681-2684`) только проверяет `Available()`;
  - `Telegram/Resources/picker_html/picker.js` заменяется целиком (`location-picker/picker.js`; только если SHA-256 апстримового совпал с `PICKER_JS_UPSTREAM`): `maplibregl` вместо `mapboxgl`; стиль `<base>/styles/<язык>[-dark]/style.json`; ночь — `setStyle` тёмного стиля в `updateStyles` (у MapLibre нет `setConfigProperty`); `transformRequest` для перенаправления; `maxZoom` 18 (как на Android); подпись OSM всегда развёрнута (`attributionControl: { compact: false }`, ODbL); ошибка конструктора карты или не определённый `maplibregl` (веб-вью не разобрала скрипт MapLibre) → `{event: 'error'}`; `narrowTo` до `init` ничего не делает (в апстриме бросал исключение);
  - сетевое ограничение страницы: `init` добавляет `<meta http-equiv="Content-Security-Policy">` с `connect-src` и `img-src` только к своему источнику страницы и серверу (плюс `data: blob:` для картинок), `worker-src`/`child-src blob:`. Источник берётся из `location`, а не `'self'`: для своей схемы macOS смысл `'self'` в WebKit зависит от того, непрозрачен ли источник (`ContentSecurityPolicy.cpp`, `updateSourceSelf`) — не проверено. Политика, добавленная скриптом, при отказе веб-вью её принять не ломает карту; `script-src` не ограничен (скрипты только из ресурсов, `eval` приложения CSP страницы не подчиняется);
  - новые ресурсы `picker_html/maplibre-gl.js`, `maplibre-gl.css`, `maplibre-gl-license.txt` (из `location-picker/`, SHA-256 в `MAPLIBRE_FILES`; совпадающее имя в апстриме останавливает патч) и три строки в `Resources/qrc/telegram/picker.qrc`.
- **MapLibre GL JS 5.24.0, а не 6.16.0 брифа.** 6.x на npm — только ES-модуль `maplibre-gl.mjs` и отдельный воркер-модуль; адрес воркера по умолчанию строится от `import.meta.url` только для `http(s)` (`defaultWorkerUrl`, `dist/maplibre-gl-dev.mjs` 6.16.0), а страница macOS — `desktopappresource://`; модульные воркеры из своей схемы WKWebView и WebKitGTK — не проверено. 5.x — один файл, воркер из `blob:` внутри него (`maplibregl.setWorkerUrl(window.URL.createObjectURL(new Blob(...)))`), как у Mapbox GL JS на странице апстрима. 5.24.0 — 2026-04-23, последний 5.x старше двух недель (5.24.1 от 2026-11-11 исправляет очистку HTML подписи атрибуции, `src/ui/control/attribution_control.ts:177`; подпись у нас из TileJSON своего сервера). Тарбол `maplibre-gl-5.24.0.tgz`, `integrity` `sha512-ALyFxgtd…6ia3A==` совпала. Лицензия BSD-3-Clause — в ресурсах приложения и `location-picker/`. MapLibre 5 требует WebGL 2.
- **Адрес точки.** `geo` сервер не передаёт: macOS — `CLGeocoder` (`platform/mac/current_geo_location_mac.mm:120-140`), Windows и Linux — координаты `(lat, lon)` (`location_picker.cpp:626-630`). Геокодер Mapbox (`core/current_geo_location.cpp:199-215`) вызывается только с токеном; `MAPBOX_GEOCODER_GUARD` следит, чтобы это условие оставалось. Отличие от Telegram (у него Mapbox).
- **Что нужно от сервера (часть D).** `tdesktop_config_map.maps` = `MAPS_PUBLIC_URL`; **и `bmaps` тем же значением** — адрес бизнеса берёт свой ключ (`settings/business/settings_location.cpp:79`), без него пункта выбора на карте там нет; `pluma_maps_styles` — массив строк. Хост без порта (иначе пункта нет: `MapsBase`). CORS на ответах для Windows.
- **Апстрим без правки.** `picker.css`, разметка маркера, кнопка «Отправить», геолокация устройства (`ResolveCurrentGeoLocation`), клавиши, обработчик ресурсов `location/`.
- **Как проверяется.** `verify_maplibre_picker`: файлы страницы побайтно как в `location-picker/` (и их SHA-256), каждая правка на месте ровно раз; `.mapsToken = map[u"` — только в четырёх известных файлах (`MAPS_CONFIG_PLACES`); `api.mapbox.com` — только в `core/current_geo_location.cpp`, раз (`MAPBOX_HOSTS`); геокодер Mapbox ждёт токен; `picker.js`/`picker.css` не называют Mapbox. Тесты: `test_maplibre_picker`, `test_maplibre_picker_is_verified`, `test_maplibre_files_are_new`, `MapLibrePickerTest` (файлы — выпуск 5.24.0 с воркером в `blob:`, изменённый файл, функции и события страницы, пути выгрузки, `lf_only`), `DAMAGE` — порча каждой правки, условия геокодера и `picker.js` апстрима. `picker.js` прогнан в Node с подменой MapLibre: адреса перенаправления для трёх ОС, CSP, смена темы, ошибки.
- **Не проверено.** Компиляция (MSVC, clang, gcc) и окно клиента на трёх ОС: карта, тёмная тема, отправка, адрес; WebGL 2 в WebKitGTK у пользователей Linux; что WKWebView и WebKitGTK принимают CSP, добавленную скриптом, и что источник своей схемы в ней совпадает; ответ `200` вместо `404` у перенаправления Linux на отсутствующий тайл (ошибка тайла в консоли, не сбой карты).

### D-106. Края через CDN: MTProto по WebSocket в TLS, запасной путь к DC 1 (задача 109, часть 4)
- **Статус.** Ветка `task/109-desktop-edge` pluma-desktop поверх `origin/main` (`3028cf0`), коммит `9330c0e`, не влита, не выпущена (2026-11-18). Апстрим v7.4.1, `157f5cfc`. Контракт — бриф 109, «Контракт клиентов»; ADR 0072.
- **Что и зачем.** Там, где адрес сервера заблокирован или «замерзает», клиент ходит к серверу через край: `wss://<край>/apiws` (CDN Gcore или узел amf), для сети — обычный HTTPS. В бинарных сообщениях — те же байты, что по TCP к DC 1 (64-байтовый obfuscated2-заголовок и кадры abridged), без секрета. Края сборки — `PLUMA_EDGE_WS_URLS` (переменная репозитория, `ci/configure.sh` → `--edge-ws-urls`); пустая — ни одной правки этой записи в сборке нет.
- **Чтение апстрима.**
  - `Core::WebSocketClient` (`core/websocket_client.cpp`): сам отвечает pong на ping с тем же содержимым (`:233-234`), сообщает о каждом кадре (`onActivity`, `:209-211`), закрывает соединение по кадру close (`:231-232`), принимает кадры до 4 МиБ (`kMaxFramePayload`, `:24`), TLS через `QSslSocket::connectToHostEncrypted` (SNI и проверка имени по системным корням), прокси — `DefaultProxy`, как у прямого TCP (`ToNetworkProxy`, `mtproto/mtproto_proxy_data.cpp:571-575`). `User-Agent` в запросе `Upgrade` не шлёт (`sendUpgradeRequest`, `:76-97`) — дописан, см. ниже. Другие пользователи клиента — `webauthn/cable_ceremony.cpp`, `wallet/wallet_stream.cpp`.
  - Выбор соединения (`mtproto/session_private.cpp`): `connectToServer` (`:1011-1114`) открывает тестовое соединение на каждый адрес DC сразу (`:1059-1075`); приоритет — `appendTestConnection` (`:203-205`), 0…4; первое ответившее на фальшивый `req_pq` выбирается сразу, если выше нет никого, иначе ждёт лучшего 2 с (`kWaitForBetterTimeout`, `:34`; `onConnected`, `:2369-2402`; `confirmBestConnection`, `:2416-2438`). Тишина после запроса — свой перезапуск апстрима через 4…64 с (`onSentSome` `:1136`, `waitReceivedFailed` `:1214-1236`).
- **Где** (`EDGE_EDITS`, `edges()` в `ci/patch.py`, после `cdn_https`):
  - новые `mtproto/details/mtproto_edge_socket.{h,cpp}` — `EdgeSocket : AbstractSocket` на `Core::WebSocketClient` (по образцу `WebProxySocket`): `connectToHost` открывает URL края (порт из URL или 443), `Sec-WebSocket-Protocol: binary`, `User-Agent: Pluma`, без cookie и `Origin`; запись — одним сообщением, больше 1 МиБ — частями по 1 МиБ; чтение — через буфер; `isGoodStartNonce` как у `TcpSocket`; `debugPostfix` `_edge`; 45 с без единого кадра (ping включительно) — ошибка соединения; события — через очередь (`InvokeQueued`), как у `TcpSocket`: колбэки клиента идут изнутри сигналов его сокета;
  - новые `mtproto/details/mtproto_edge_route.{h,cpp}` — список сборки; `pluma_edge` из `help.getAppConfig` (`v` = 1, `ws` — 1…4 разных `wss://` с хостом и путём, без query и userinfo, `order` — `direct,edge` или `edge,direct`, целый `sticky_s` 60…86400; иначе — список сборки), последний принятый хранится в `tdata/pluma_edge` (JSON ключа, `QSaveFile`) и читается при первом соединении; нет ключа или он неверен — файл удаляется; «края первыми до …» — только в памяти процесса; приоритеты тестовых соединений;
  - `core/websocket_client.{h,cpp}`: поле `userAgent`; непустое — строка `User-Agent` в запросе `Upgrade`; у других пользователей пусто, запрос прежний;
  - `mtproto/connection_tcp.cpp` (`connectToServer`, `:535-541`): адрес `wss://…` вместо IP и прокси нет → `EdgeSocket`;
  - `mtproto/session_private.{h,cpp}`: в `connectToServer` план краёв берётся только для DC 1 без прокси пользователя (MTProto-, WEB-, SOCKS5-, HTTP-прокси отключают край, как прямой путь); края — тестовыми соединениями после всех прямых адресов, в порядке списка; приоритеты: прямые — апстримовские 0…4 плюс 4, края 3…0; когда края первыми — прямые 0…4, края 8…5 (`EdgePriority`, `DirectPriority`); `TestConnection::edge`; `connectionChosen` — выбранный край при прямом первым включает «края первыми» на `sticky_s`; «замерзание» — запрос на прямом соединении и 15 с без единого байта в ответ (`onSentSome` → таймер, `onReceivedSome` сбрасывает) или разрыв апстримом за ту же тишину (`waitReceivedFailed`), не больше одного на соединение; два «замерзания» в пределах 10 минут (`kDirectFreezeRow`) — подряд, второе — «края первыми» и немедленное переподключение;
  - `main/main_app_config.cpp` (`AppConfig::refresh`, `:323-367`): значение `pluma_edge` (или его отсутствие) после каждого полного ответа `help.getAppConfig` передаётся в `EdgeApplyAppConfig`;
  - `Telegram/CMakeLists.txt`: четыре новых файла перед `mtproto_web_proxy_socket`.
  - `ci/configure.sh`: `server` — `EDGE_WS_URLS` (в CI — `vars.PLUMA_EDGE_WS_URLS`), `dev` — `PLUMA_EDGE_WS_URLS` окружения (в `config/dev` нет). `.github/workflows/desktop.yml`: `EDGE_WS_URLS` во всех четырёх шагах патча. `README.md`: пункт «Edges through a CDN» и строка переменной.
- **Проверка конфигурации** (`parse_edge_urls`): 1…4 адреса через запятую, только `wss://`, хост — имя в нижнем регистре с буквой в последней метке (не IP), не домены Telegram (`EXTERNAL_HOSTS`, `t.me`), порт 1…65535 при наличии, путь обязателен, без повторов.
- **Решения.**
  - «Замерзание» считается по таймеру 15 с от первого неотвеченного запроса, а не по перезапускам апстрима: апстрим рвёт тихое соединение уже через 4–8 с, и «15 с на одном соединении» до третьего перезапуска не набралось бы. Переход — примерно через 30 с тишины. Медленный канал отдачи (часть загрузки 512 КБ дольше 15 с, то есть меньше ≈35 КБ/с) тоже даёт «замерзание» — тогда края первыми на `sticky_s`, вреда нет.
  - «Подряд» — два «замерзания» в пределах 10 минут, что бы ни ответили соединения между ними. Проверка на стенде показала, что правило «соединение, отвечавшее 15 с, обрывает ряд» не срабатывает на пути, который «замерзает» после первых килобайт: у простаивающего клиента такое соединение отвечает на пинги минуту и больше, и ряд обрывался каждый раз. Цена окна: два несвязанных сбоя за 10 минут (сон ноутбука, смена сети) уводят на край на `sticky_s`.
  - Края подключаются параллельно с прямым при каждом подключении (как требует бриф): прямой, соединившийся первым, выбирается сразу и закрывает попытки краёв; край, соединившийся первым, ждёт прямого 2 с.
  - `tdata/pluma_edge` — открытый файл, как `tdata/prefix` апстрима: адреса краёв и порядок (порядок по стране выдаёт, что клиент был в России).
- **Апстрим без правки.** Перебор и переподключения апстрима, HTTP-транспорт, прокси, `help.getConfig` (адресов краёв в `dc_options` нет: края не попадают в `DcOptions`, только в тестовые соединения сессии).
- **Как проверяется.** `verify_edges`: новые файлы ровно такие, как в `patch.py`; список сборки — `PLUMA_EDGE_WS_URLS`, все `wss://`; порядок по умолчанию — прямой первым (`.first = false`); приоритеты, прочитанные из заголовка: края ниже всех прямых по умолчанию, выше — когда первыми, в порядке списка; каждая правка на месте ровно раз, прежнего текста нет; `EDGE_GUARDS` — `EdgeSocket` и `IsEdgeAddress` в `connection_tcp.cpp`, `appendTestConnection(` (4), `EdgeCurrentPlan()`, `EdgeTakeOver()`, `connectionChosen(`, `_connection = std::move(` (2), `User-Agent`, `pluma_edge`, строки CMake; `EdgeSocket` ни в одном другом исходнике; сборка без переменной не содержит ни одной правки. Тесты: `EdgeConfigTest` (список, приоритеты с порчей чисел, `configure.sh` и workflow), `ConfigTest.test_rejects` (17 неверных значений), `test_edges`, `test_no_edges`, `test_edges_are_verified` (откат каждой правки, потерянная метка краёв, край выше прямого по умолчанию, URL не `wss://`, изменённые файлы, охрана, сокет края в другом файле), `test_edge_files_are_new`, `DAMAGE` — порча каждой правки на закреплённом апстриме, `EdgeSocket` в `mtproto_tcp_socket.cpp`, лишний `appendTestConnection`. В тестах края по умолчанию включены (`EDGE_URLS`): все прочие проверки идут на сборке с краями. `python3 -I -m unittest discover -s ci -p '*_test.py'` со `./upstream`: 167 тестов, OK; `ci/lint.sh` чист. Полный `patch.py` на копии апстрима `157f5cfc` (`dev` с `PLUMA_EDGE_WS_URLS` и без) — проходит.
- **Сборка и проверка на CachyOS (2026-11-18).** Linux Release в образе `pluma-desktop-linux-env` (`build.sh` апстрима, 4 ядра): собирается и линкуется без ошибок. Стенд `test/e2e/run.sh up` партии `batch/20261117` (вход `Edge` шлюза), прямой путь — ретранслятор на 10444 с режимами «отказ» и «заморозка после N байт», край — TLS-прокси `wss://edge.pluma.test:11446/apiws` (тестовый CA, имя на loopback в своём пространстве имён `bwrap`) перед `11445` с `X-Pluma-Client-Addr`; клиент на Xwayland :9:
  - прямой путь отвергает соединение: клиент соединился через край (`User-Agent: Pluma`, `Sec-WebSocket-Protocol: binary` в запросе), создал ключ, вошёл по номеру и коду, зарегистрировался, открылся список чатов; соединение края живёт минутами без данных (ping шлюза каждые 20 с), в журнале «the edges go first for 1800 s»;
  - прямой путь «замерзает» после 3000 байт: два «замерзания» за 49 с — «froze 2 times in a row», «края первыми», прямой ответил первым и ждал 2 с края, выбран край, клиент работает через него.
- **Не проверено.** `pluma_edge` из `help.getAppConfig` на живом сервере (ключ — часть 2, на стенде его нет; разбор и хранение — только код и тесты патча); сборки macOS и Windows; Gcore и узел amf.
- **Известное ограничение.** «Замерзание» посреди пакета во время создания временного ключа (часть ответа `req_DH_params` пришла, остальное нет) не ловится ни апстримом, ни правкой: после частичного чтения запросов нет, таймеры молчат, до разрыва сервером (на стенде — 60 с). На пути, который «замерзает» после ~16 КБ (задача 092), обмен ключами (≈1,5 КБ) проходит, и «замерзание» ловится на следующих запросах.
- **Мелочь.** В журнале отладки тег соединения края — `wss://…/apiws:443_edge` (порт из `appendTestConnection`, не из URL); на поведение не влияет.

### D-107. Выбор пути к серверу по пробе шлюза: гонка по пропуску, память по сети, фоновый замер (задача 113, часть 4, ADR 0073)
- **Статус.** Ветка `task/113-desktop-paths` pluma-desktop от `origin/main` (`8452afa`, в нём D-106), коммиты `dcc8001` (правила), `7d254fa` (приложение), `f5513e0` (отказ шлюза — пауза на `failed_ttl_s`); не влито, не выпущено (2026-11-18). Апстрим v7.4.1, `157f5cfc`. Только в сборке с краями (`PLUMA_EDGE_WS_URLS`): без них ни одной правки этой записи, как у D-106.
- **Что и зачем.** Путь, который пропускает первые ~16 КБ соединения и замолкает (бриф 092), выглядел здоровым: тестовое соединение готово по `resPQ` (`mtproto/connection_tcp.cpp:413-421`, `:614-621`). Теперь путь меряется пробой шлюза по контракту брифа 113 («Контракт пробы»): `req_pq_multi` → `resPQ` → `pluma.probe` (`down` 64 КиБ — пропуск, 192 КиБ — замер; `pad` — `up`, 20 КиБ) → `pluma.probeData`.
  - Сессии подключаются сразу, по порядку из памяти этой сети (решение владельца 2026-11-18); главная сессия DC 1 рядом пробует пути на своих соединениях (`PathProber`). Исходы `ok`/`slow`/`frozen`/`failed`/`unsupported`; тишина `stall_ms` считается от позднего из последнего байта и записи пробы плюс `rtt`; `frozen` — только если путь уже отдал байт.
  - Пропуск — при первом подключении запуска, после смены сети и после аварии; лучший путь из памяти (или первая группа `pluma_edge.order`) стартует сразу, остальные через `race_stagger_ms`. Замер — через 5 с после пропуска (если не было `rank_min_interval_s`), после смены сети (не чаще раза в 2 мин), при «подозрении» (запрос ждёт `suspect_ms` без байта, не чаще раза в минуту), раз в `reprobe_s` при активности пользователя. В замере прямой и текущий путь всегда, прочие края — по правилу ADR 0073 §6.
  - Оценка `rtt + 256 КиБ / скорость`, ×2 при 2 неудачах из 4; ничья в 30% — по `pluma_edge.order`. Переход: 0,25× один раз или 0,7× дважды (второй в пределах 2×`confirm_s`), не раньше `min_dwell_s`, плановый ждёт конца передачи файлов до 2 мин; авария (путь не прошёл пробу или защита D-106) — сразу. Переключение — `Instance::Private::restart(1)` во всех аккаунтах.
  - Память — `tdata/pluma_edge_paths` (`QSaveFile`): последний `pluma_probe` и до 16 сетей, свежесть 7 дней; ключ — FNV-1a 64 страны `pluma_probe.country` и вида и префиксов поднятых интерфейсов (`QNetworkInterface`), сырых адресов нет. Смена сети перечитывает app config.
  - Закрытие сразу после `resPQ` на всех пробах раунда («не поддерживается» или отказ по пределам шлюза) — пробы отдыхают до следующего app config или `failed_ttl_s`, что раньше, затем снова пропуск; порядок тем временем решает D-106. Прокси пользователя выключает пробы вместе с краями.
- **Где.** Новые файлы `path-selection/` → `mtproto/details/` (`PATH_FILES`): `mtproto_path_rules.h` (правила без Qt: разбор `pluma_probe`, кодек пробы, исходы, оценка, память, выбор), `mtproto_path_select.{h,cpp}` (селектор и `PathProber`), `rules_test.cpp` (тест правил, в приложение не входит). `PATH_EDITS`: `mtproto/connection_tcp.{h,cpp}` — режим пробы (`setPathProbe`, `sendPathProbe` с точной `message_data_length`, без `extendedNotSecurePadding` апстрима, `connection_abstract.h:172-208`; `req_pq_multi` в `socketConnected`, колбэк чтения в `socketRead`, пакеты в `socketPacket`); `mtproto/session_private.{h,cpp}` — `onSentSome`/`onReceivedSome`, приоритеты тестовых соединений `PathPriority` в `appendTestConnection`, `PathProber` в `connectionChosen`, правки D-106 (`directFroze` → `PathFroze`, `EdgeTakeOver` только без проб); `mtproto/mtp_instance.cpp:335-338` — `PathSwitches` → `restart`; `main/main_app_config.cpp` — `pluma_probe` → `PathApplyAppConfig`, `PathNetworkChanges` → `refresh`; `core/application.cpp` (`updateNonIdle`) — `PathUserActive`.
- **Апстрим без правки.** Гонка тестовых соединений, ожидание лучшего 2 с (`session_private.cpp:2384-2393`), `pingTime` — без краёв и при прокси как есть.
- **Как проверяется.** `verify_paths`: файлы совпадают с `path-selection/` байт в байт, каждая правка ровно раз, без краёв — ни одной. `ci/path_rules_test.py` собирает и запускает `rules_test.cpp` (кодек с векторами контракта, исходы, оценка, гистерезис, память). `ci/patch_test.py` — якоря, DAMAGE, откат и дубль правок.
- **Проверено** (2026-11-18, Mac): `python3 -I ci/patch_test.py` с `./upstream` — 140 тестов, OK (после `f5513e0`). Сборка приложения и стенд с «замерзателем» — нет.
- **Не проверено.** Сборка CMake/Qt (macOS, Windows, Linux), вход с прямым путём за `tools/freezeproxy`, различимость сетей по `QNetworkInterface`, Gcore.
- **Решения к подтверждению.** Пробы идут на отдельных соединениях главной сессии, а не на тестовом соединении, которое станет рабочим (бриф, раздел 3): так подключение не ждёт пробу. Пауза после «не поддерживается» — `failed_ttl_s` (контракт, «Пределы шлюза»).

### D-108. Серые звонков с синевой Telegram — серые Tinted (задача 118)
- **Статус.** Ветка `task/118-desktop-colors-l10n` pluma-desktop от `origin/main` (`deb13f9`), коммит `bc4025b`; не влито, не выпущено (2026-11-21). Апстрим v7.4.1, `157f5cfc`.
- **Что и зачем.** Жалоба владельца 2026-11-21 на цвета Telegram в меню звонка. Синих ключей и литералов в `calls/` нет с D-101, но три серых Telegram с синевой оставались во всех шести темах: `callStatusFg` #aaabac (`colors.palette:560`), `groupCallMemberInactiveIcon` #84888f (:581), `groupCallMemberNotJoinedStatus` #91979e (:584). Через них меню звонка рисует отключённые пункты, шорткаты и стрелку подменю (`calls.style:641-660`, `groupCallMenu`), а также неактивные иконки, плейсхолдеры, кнопку меню ссылки (:1872-1874), календарь и статус личного звонка — около 90 мест `calls.style`. Теперь — серые Tinted из `brand/palette-night.txt`: #a6aea6, #8c978c, #9aa29a.
- **Где.** `ci/patch.py`: три строки `CALL_COLORS` (:5877); `is_neutral` (:6149) больше не считает серым цвет, у которого синий канал больше красного и зелёного.
- **Как проверяется.** `verify_call_colors` теперь не пропускает такие серые; тесты патча.
- **Проверено / не проверено.** См. D-110.

### D-109. Базы тем чатов и превью обоев в палитрах Pluma (задача 118)
- **Статус.** Та же ветка, коммит `da0f1af`; не влито, не выпущено (2026-11-21).
- **Что и зачем.** Темы чатов с сервера и превью обоев грузят `day-custom-base`/`night-custom-base` с колоризатором от акцента схемы (`window_themes_embedded.cpp:453-479`, `ColorizerFrom` :228-231). После D-023/D-024 акцент Classic и Tinted — шалфей (126°, 124°), а базы оставались синими (#40a7e3, #5288c1): порог 15° (`lib_ui style_palette_colorizer.cpp:27-28`) не пускал синие ключи (43 дневных, 164 ночных) к акценту темы, а зелёные (`historyOutIconFg`, `dialogsSentIconFg`, `callArrowFg` и др.) сдвигались ошибочно. Видно в чатах с темой (`window_session_controller.cpp:3951`, `window_themes_chat.cpp:287`) и в превью обоев при переключении день/ночь (`background_preview_box.cpp:248`).
  - `BASE_TABLES` и `base_rows()`: каждый ключ базы, который есть в `brand/palette-day.txt`/`palette-night.txt`, берёт значение таблицы; собственные синие ночной базы — значения Tinted (`msgOutDateFgSelected` → #ffffff, `msgFileThumbLinkInFg` → `lightButtonFg`). Исходные базы защищены SHA-256 в `TELEGRAM_THEMES`.
- **Где.** `ci/patch.py`: `BASE_TABLES` (:1896), `base_rows` (:2060), `verify_brand` (:2318) теперь проверяет синий и в базах; правки `brand/palette-day.txt`, `brand/palette-night.txt`.
- **Апстрим без правки (решение владельца).** Встроенные темы «Day» и «Night» в «Настройках чатов» и синие акценты в палитре выбора (C3 аудита) — оставлены намеренно, раздел «Что осталось как в апстриме намеренно»; в Android все пять тем шалфейные. Решение владельца 2026-11-21 — перекрасить: D-111.
- **Проверено / не проверено.** См. D-110.

### D-110. Остатки палитры и английского: обои по умолчанию, пин места, Cocoon, экспорт, WEB-прокси, ключи вместо `Lang::Hard` и ошибок звонков (задача 118)
- **Статус.** Та же ветка, коммит `cf1d29b`; не влито, не выпущено (2026-11-21).
- **Что и зачем.**
  - Обои по умолчанию Classic (`data_wall_paper.cpp:695-706`) — градиент Web K W-030 (d5ddd3, 8fa992, c9d4c5, a3b8a4); сохранённые обои по умолчанию с цветами Telegram получают цвета Pluma с прежними интенсивностью и размытием (`window_theme.cpp:772-776`); плитка Classic `9bd494` → `a3b8a4`.
  - Пин выбора места (задача 112): `fill="#3FB1CE"` → `style="fill: var(--td-window-bg-active)"`, в `ComputeStyles` добавлен `window-bg-active` (`location_picker.cpp:78-83,134`). Что `var()` не действует в атрибуте представления SVG — по памяти, не проверено; через `style` работает в любом случае.
  - Громкость в видеоредакторе (`editor_audio_menu.cpp:162-168`) — цвета громкости участника звонка (B97A55, A86B4C, 7FA082, 9DBB9F).
  - HTML-экспорт (`style.css`, `export_rich/css/rich_message.css`, `EXPORT_COLORS`): светлые из palette-day, тёмная тема экспорта — из `CALL_COLORS`. Страница WEB-прокси (`web_proxy_transport.cpp:1617-1618`) — цвета Pluma.
  - Меню панели перевода больше не называет Cocoon (`history_view_translate_bar.cpp:487-514`); окно `AboutCocoonBox` достижимо только из мест, которые сервер не обслуживает (`summary_header.cpp:71`) или D-091 закрыл; счётчики — `UI_POLISH_GUARDS`.
  - Встроенный английский `t.me/` → `pluma.chat/`: `lng_group_about3`, `lng_premium_double_limits_about_links#one/#other`, `lng_factcheck_links` (закрывает открытый вопрос D-082). Пакет сервера переписывает те же ключи tdesktop во всех языках (`pkg/langpack/rebrand.go`, `linkRules`, задача 118).
  - Ключи вместо английского: весь `Lang::Hard` (`lang_hardcoded.h`, 15 функций: ошибки сервера в 2FA и почте восстановления, несовместимый собеседник, «Favorite stickers», автозапуск, прокси, Passport); ошибки групповых звонков и конференций (`calls_group_call.cpp`, `calls_group_common.cpp:493-525`, код ошибки — в лог), сообщения в чате звонка (`calls_group_messages_ui.cpp:676`), «Window N» (`desktop_capture_choose_source.cpp:466`), сырая ошибка личного звонка (`calls_call.cpp:1663-1670`, код — в лог); «Unknown error.» записи (`history_widget.cpp:1425`, `history_view_compose_controls.cpp:4543`); «Could not initialize WebView.» → ключ апстрима `lng_bot_webview_failed`; окно после сбоя OpenGL (`application.cpp:537-546`, «Enable» → `lng_sure_enable`). 23 новых ключа `lng_pluma_*` (`UI_POLISH_STRINGS`) с английским апстрима; переводы — пакет сервера (`own.json`, 42 языка, `patchkeys.json`).
  - Баг апстрима: «{user}» в `calls_panel.cpp:878` показывался буквально — теперь подставляется имя.
- **Где.** `ci/patch.py`: `UI_POLISH_STRINGS` (:9099), `LANG_HARD` (:9134), `EXPORT_COLORS` (:9164), `UI_POLISH_EDITS` (:9177), `UI_POLISH_GUARDS` (:9375), `ui_polish` (:9405), `verify_ui_polish` (:9414).
- **Апстрим без правки.** Градиент Premium (C9) — решение владельца 2026-11-21, D-112; Lottie-иллюстрации (C10) — рисунки, перекраска вручную; около 70–100 тостов с сырым `error.type()` по приложению — решение владельца 2026-11-21, D-113; «Copy ID» и тестовый экспорт темы — экспериментальные пути; текст macOS «can't start from here» — до загрузки Qt и пакета; пример чата в превью темы и текст HTML-экспорта — по-английски, решение владельца. `InfoPlist.strings` и `Name[ru]` Linux `.desktop` (T5): переводов этих четырёх системных текстов на 34 языка в Telegram нет, непроверенные не писались.
- **Как проверяется.** `verify_ui_polish`: все правки на месте; `Lang::Hard` — только ключи; громкость Telegram вне `calls/` запрещена; убранные тексты и цвета не возвращаются; каждый `tr::lng_pluma_*` в исходниках есть во встроенном английском и каждый такой ключ используется. Тесты `test_chat_theme_bases`, `test_ui_polish`, `test_ui_polish_is_verified` (откат любой правки или возврат текста/цвета роняет патч).
- **Проверено** (2026-11-21, Mac): `python3 -I ci/patch_test.py` с `./upstream` (разреженная выборка `157f5cfc`) — 147 тестов, OK. Сборка CMake/Qt и вид — нет.
- **Не проверено.** Сборка; темы чатов и превью обоев на глаз; пин места; экспорт.

### D-111. Темы Day и Night в палитрах Pluma (задача 118, решение владельца 2026-11-21)
- **Статус.** Ветка `task/118b-desktop-owner-decisions` pluma-desktop от `691cd79` (вершина влитой 118), коммит `1d6dbf5`; не влито, не выпущено. Апстрим v7.4.1, `157f5cfc`.
- **Что и зачем.** Day (`day-blue`) и Night (`night-green`) оставались синими Telegram. Теперь каждый ключ, который тема задаёт и который есть в `palette-day.txt` (Day) или `palette-night.txt` (Night), берёт значение таблицы (`DAY_NIGHT_TABLES`, как `BASE_TABLES` тем чатов D-109). Свои строки Day — что таблицы оставляют от акцента Telegram: `msgServiceBg`/`msgServiceBgSelected` — значения Classic, `msgFileThumbLinkInFg` → `lightButtonFg`, `mediaOutFg(Selected)` → `msgOutDateFg(Selected)`, нечитаемые апстримом `historySystemBg` → `msgServiceBg`, `msgFileOutBgOver` → `msgFileOutBg`. Night: `historyUnreadBarFg` (бирюзовый) → `windowActiveTextFg`. Значок «подтверждён» — как у Classic/Tinted.
  - Фоны 1×1 (`DAY_NIGHT_BACKGROUNDS`): Day `#74b4e0` → `#8fa992` (цвет обоев по умолчанию D-110), Night `#18191d` → `#0f110f` (фон Tinted).
  - Плитки и стартовые акценты (`window_themes_embedded.cpp:364-386`): Day `7ec4ea/d7f0ff` → `8fa992/e3eae2`, акцент `40a7e3` → `5b7a5e`; Night `485761/6b808d/75bfb5` → `3a423a/5f685f/7fa082` (как D-024), акцент `3fc1b0` → `9dbb9f`; пары `keepContrast` Night (`:257-261`) — как у Tinted (D-025).
  - Миграция (`window_theme.cpp:458`, `InitializeFromSaved`, `SAVED_BUILT_IN_THEME`): сохранённая в tdata встроенная тема `:/gui/…`, файл которой отличается от файла сборки, читается из сборки заново, кэш сбрасывается, выбранный акцент применяется как прежде; иначе выбравшие Day/Night раньше остались бы с цветами Telegram.
- **Где.** `ci/patch.py`: `DAY_NIGHT_TABLES` (:2026), `DAY_NIGHT_BACKGROUNDS` (:2039), `SAVED_BUILT_IN_THEME` (:1907), `verify_day_night` (:2475); `verify_brand` (:2497) и `verify_verified_badge` охватывают Day и Night.
- **Как проверяется.** `verify_day_night`, `verify_brand` (синий Telegram в Day/Night останавливает патч); `test_day_night_themes` падает без таблиц («day-blue … windowBgActive is Telegram's blue»).
- **Проверено** (2026-11-21, Mac): `python3 -I ci/patch_test.py` с `./upstream` — 154 теста OK (повторно при интеграции). **Не проверено:** сборка CMake/Qt, вид тем, миграция на живом профиле.

### D-112. Палитра Premium в шалфее (задача 118, решение владельца 2026-11-21)
- **Статус.** Та же ветка, коммит `1d6dbf5`.
- **Что и зачем.** Все градиенты Premium tdesktop строятся из 8 ключей палитры (`colors.palette:257-258,662-669`; стопы — `premium_graphics.cpp:660-701`), ни одна тема их не задаёт. Новые строки `brand/palette-day.txt` (значения из существующих таблиц; по тону, как на остальных клиентах — холодное мягкое, тёплое глубокое):

  | Ключ | Telegram | Pluma |
  |---|---|---|
  | `premiumButtonBg1` | `#55a5ff` | `#7fa082` |
  | `premiumButtonBg2` | `#a767ff` | `#5b7a5e` |
  | `premiumButtonBg3` | `#db5c9d` | `#4f6e52` |
  | `premiumIconBg1` | `#f38926` | `#4d6850` |
  | `premiumIconBg2` | `#e44456` | `#557258` |
  | `premiumIconBg3` | `#4acd43` | `#9dbb9f` |
  | `stickerPanPremium1` | `#5a99ff` | `#5b7a5e` |
  | `stickerPanPremium2` | `#45b9f3` | `#7fa082` |

  Шалфей попадает в 15° выбора акцента, поэтому `kColorizeIgnoredKeys` (`window_themes_embedded.cpp:95-99`, `PREMIUM_IGNORED`) пополнен `premiumIconBg3`, `stickerPanPremium1/2`. Светлый оттенок 3D-звезды `premium_top_bar.cpp:248` `QColor(0xE3,0xEC,0xFA)` → `#e3eae2` (`PREMIUM_STAR`).
- **Где.** `brand/palette-day.txt` (строки Premium), `ci/patch.py`: `PREMIUM_IGNORED` (:1879), `PREMIUM_STAR` (:1895), `TELEGRAM_PREMIUM` (:1900); `KEPT_BLUE` больше не оставляет ключи Premium.
- **Как проверяется.** `verify_brand` отвергает цвета Premium Telegram в любой теме; `test_premium_palette` (каждая тема отвечает строками таблицы, все цвета — из таблиц, выбор акцента их не трогает, звезда шалфейная) падает без строк Premium.
- **Не проверено.** Вид экранов Premium.

### D-113. Тексты пакета вместо кодов ошибок сервера (задача 118, решение владельца 2026-11-21)
- **Статус.** Та же ветка, коммит `70562aa`.
- **Что и зачем.** 131 место в 58 файлах апстрима показывали код ошибки сервера (`error.type()`, «Error: »/«Failed: » и код) в тосте или окне: правка чатов и участников, стикеры, подарки, боты, бизнес, статистика, ссылки, вход, Passport, платежи; плюс экран кода входа D-076. Каждое пропускает код через новый `Lang::ErrorText` (`lang/lang_keys.h:51`, определение в `lang_keys.cpp` после `WeekdayFull`, `:277`): строка из `A–Z0–9_` — код: он пишется в лог (`Server Error: …, shown as a text.`), возвращается текст пакета; любой другой текст возвращается как есть. `FLOOD_WAIT_*`/`FLOOD_PREMIUM_WAIT_*` → `lng_flood_error`; остальные — по `ERROR_TEXTS` (код — один ключ): текст Telegram, где апстрим уже показывает его для этого кода (27 ключей апстрима: `lng_cant_do_this` — в том числе `ERR_ENTERPRISE_IS_BLOCKED`/`METHOD_NOT_IMPL` неподдерживаемых методов, `lng_message_not_found`, `lng_edit_error`, `lng_username_invalid/occupied`, `lng_group_invite_bad_link`, `lng_group_full`, `lng_error_*`, `lng_bad_phone/code/name`, `lng_signin_*` и др.), иначе четыре ключа Pluma: `lng_pluma_error_chat_inaccessible` (`CHANNEL_PRIVATE`, `CHANNEL_INVALID`, `PEER_ID_INVALID` …), `lng_pluma_error_user_inaccessible` (`USER_ID_INVALID`, `INPUT_USER_DEACTIVATED` …), `lng_pluma_error_privacy` (`USER_PRIVACY_RESTRICTED`, `USER_IS_BLOCKED`), `lng_pluma_error_too_long` (`MESSAGE_TOO_LONG`, `CHAT_ABOUT_TOO_LONG` …); неизвестный код → `lng_pluma_error_unknown`. Коды сверены с ответами bff. `payments_checkout_process.cpp:587`: второй тост с сырым кодом после «Payment failed» убран, код — в лог; `settings_credits_graphics.cpp:331` — единственный вызов `MTP::ShowErrorFallback` заменён.
- **Переводы.** Пять новых ключей — английский во встроенном `lang.strings` (`ERROR_TEXT_STRINGS`), переводы — пакет сервера (`own.json` tdesktop, 42 языка, `patchkeys.json`; задача 118b).
- **Где.** `ci/patch.py`: `ERROR_TEXT_STRINGS` (:9671), `ERROR_TEXTS` (:9685), `ERROR_TEXT_CALLS` (:9780), `ERROR_TEXT_EDITS` (:9848), `ERROR_TEXT_KEPT` (:9890, только `mtproto_response.h`), `error_texts` (:9911), `verify_error_texts` (:9923).
- **Как проверяется.** `verify_error_texts`: ключи и английский на месте, у кода один ключ, функция совпадает с `ERROR_TEXTS`, каждое место обёрнуто; сканер всех исходников находит любой вызов тоста/окна (`showToast`, `Toast::Show`, `showError`, `showPhoneError`, `showCodeError`, `showCriticalError`, `MakeInformBox`) с сырым кодом и любой новый `MTP::ShowErrorFallback`. `test_error_texts` падает без `error_texts()`.
- **Не проверено.** Сборка: `Lang::ErrorText` (`std::array` структур с `tr::phrase<>`, `ranges::all_of` по `QString`) не компилировался; тексты на экране.

### D-114. Упоминание всех: @all в группах (задача 119, ADR 0076)
- **Статус.** Ветка `task/119-desktop-mention-all` pluma-desktop от `e5c7b58`, коммиты `dab9d5b`, `3632a03`; не влито, не выпущено. Апстрим v7.4.1, `157f5cfc`.
- **Что и зачем.**
  - Схема: в `chatBannedRights#9f120418` (`api.tl:1306`) поля Pluma `mention_all_known:flags.30?true mention_all:flags.31?true` (как `tools/tllayergen/schema/pluma.tl` сервера). Флаги `?true` не входят в id конструктора (`generate_tl.py` lib_tl), байты для старых сборок те же.
  - `ChatRestriction::MentionAll = int(1U << 31)` (`data_chat_participant_status.h:76`), чтение в `ChatBannedRightsFlags` (`.cpp:89`). `RestrictionsToMTP` (`.cpp:173`) — единственное место сборки `chatBannedRights` — пишет бит 31 и всегда маркер бита 30. Разблокировка участника (`api_chat_participants.cpp:806`) идёт через неё же, а не сырым `MTP_chatBannedRights(0,0)`.
  - Подсказка: первая строка «Упомянуть всех» (`lng_pluma_mention_all`), аватар группы, `@all` (`field_autocomplete.cpp:500`; `MentionRow`/`MentionChosen` без пользователя). Вставляет «@all » (`insertTag` добавляет пробел). Показывается по `Data::CanMentionAll` (`data_chat_participant_status.cpp`, перед `AllSendRestrictions`): обычная группа или мегагруппа, не монофорум, не тред комментариев к посту (вершина треда `isDiscussionPost()`); создатель и админы всегда, остальные без запрета по умолчанию и своего (`PeerData::amRestricted`, `data_peer.cpp:1748-1800`); в мегагруппе не больше `pluma_mention_all_max_members` (по умолчанию 10 000). Полностью набранное `@all` строку прячет, как точное имя пользователя (`field_autocomplete.cpp:524-530`): иначе Enter вставлял бы, а не отправлял. Вершина треда — `_topicRootId` поля ввода (`compose_controls.cpp:3355`), `_replyTo.topicRootId` окна файлов (`send_files_box.cpp:2390`), `replyToTop()` окна правки подписи (`edit_caption_box.cpp:645`).
  - Нажатие на `@all` ничего не делает (`click_handler_types.cpp:745`, раньше `showPeerByLink("all")`).
  - Право «Упоминание всех (@all)» (`lng_pluma_mention_all_right`) после «Закрепление сообщений» в общем списке прав группы и исключений участника (`edit_peer_permissions_box.cpp:101`, `NegateRestrictions :361`). Счётчик «N/M» учитывает его через `ListOfRestrictions`. Строка в журнале действий (`history_admin_log_item.cpp:360`).
  - Отказ `CHAT_SEND_MENTION_ALL_FORBIDDEN` — текст `lng_pluma_mention_all_forbidden`: отправка (`apiwrap.cpp:602`, `sendMessageFail`) и правка (`history_widget.cpp:5730`, `history_view_chat_section.cpp:2814`, `history_view_scheduled_section.cpp:887`, `edit_caption_box.cpp:1353`).
  - Три ключа — английский во встроенном `lang.strings` после `lng_rights_group_pin`, переводы — пакет сервера (`own.json`, 42 языка, `patchkeys.json`).
- **Где.** `ci/patch.py`: `MENTION_ALL_STRINGS` (:9496), `MENTION_ALL_TL` (:9505), `MENTION_ALL_EDITS` (:9519), `MENTION_ALL_ERROR_PLACES` (:9849), `mention_all` (:9861), `verify_mention_all` (:9867).
- **Как проверяется.** `verify_mention_all`: правки и ключи на месте; одна строка `chatBannedRights` с полями Pluma; в `ChatRestriction` бит 31 только у `MentionAll`; `MTP_chatBannedRights(` строится только в `RestrictionsToMTP`; отказ разбирается ровно в пяти местах. Тесты `test_mention_all` (в том числе пересчёт CRC id конструктора) и `test_mention_all_is_verified`; 6 строк `DAMAGE` (среди них слой, занявший бит 30).
- **Проверено** (2026-11-22, Mac): `python3 -I -m unittest discover -s ci -p '*_test.py'` с `./upstream` (`157f5cfc`) — 189 тестов OK; `test_mention_all` падает без `mention_all()`.
- **Не проверено.** Сборка CMake/Qt (C++ правок не компилировался); вид строки подсказки и права; поведение с сервером задачи 119 (сервер тоже не собран).
- **После проверки кода (2026-12-04):** полностью набранное `@all` оставляет строку подсказки рядом с участниками с таким именем (Алла, Allan).

### D-115. Переход на tdesktop 7.5.0 и 7.5.2 (слои 236 и 237, задача 121)

Ветка `task/121-desktop-upstream`, PR sckraaa/pluma-desktop#26. Сначала 7.5.0 (`d9e3a015`, слой 236), затем 7.5.2 (`1044202c`, слой 237, 2026-12-09).

Изменились (перепривязаны к новому коду, действие то же, если не сказано иное): D-012, D-013, D-014, D-030 (в окне выхода нет «Contact Support»), D-055, D-057, D-061–D-065, D-074–D-078, D-088, D-091, D-093, D-095, D-096–D-100, D-104–D-107, D-113.
Закрыты: D-053, D-054.

Новые записи:
- Новости и распознавание речи (`NEWS_AND_SPEECH_EDITS`): лента News остаётся в приложении и видна только при `news_feed` = "enabled" или "premium" в конфиге сервера, без ключа скрыта; голосовые по умолчанию распознаются на устройстве у всех, облако — выбор в настройках; из текста о диктовке убрана фраза про AI.
- Помощник HTML-виджетов ботов (`HELPER_BESIDE`, `HELPER_CMAKE`, `ci/package.sh`, `ci/sign-macos.sh`, `ci/macos-widget-helper.entitlements`): входит в пакеты трёх систем, идентификатор подписи — Pluma; на Linux лежит рядом с приложением и закреплён по SHA-256.
- Охрана `AI_OPENERS`: патч останавливается, если в исходниках появляется новый вход в AI-редактор; убраны AI-стили продиктованного текста и кнопка AI в описании бота.
- Движок групповых звонков (`GROUP_CALL_ENGINE` в `GROUP_CALLS_E2E_EDITS`): по умолчанию `GroupInstanceCustomImpl`, потому что новый движок апстрима шлёт H264, а наш SFU пересылает только VP8; переключается ключом `tdesktop_voip_legacy_calls`.
- `release/update-format`: v2 вместо v1. Приложения старше 7.4.1 надо один раз переустановить с сайта.

Проверка: 198 тестов патча и `ci/lint.sh` зелёные; сборка Linux в конфигурациях dev и server прошла, пакет dev собран, приложение запускается. Windows и macOS не собирались; с сервером клиент не запускался.

7.5.2 (2026-12-09):
- Qt 6.12.1, как в `qt_version.py` апстрима (`QT_VERSION` в `upstream.env`).
- Меню громкости стало общим для звука в редакторе видео и звонка один на один (`ui/controls/menu_volume_item.cpp`): цвета участника звонка переехали туда (`MENU_VOLUME_ITEM`, раньше `editor_audio_menu.cpp`).
- Строка версии `tg://version` (`history_view_version_preview.cpp`) называет Pluma и отправляет в чат «Pluma 7.5.2 …» (`CODE_NAMES`).
- Новый тост с кодом ошибки при смене обложки набора стикеров (`sticker_set_cover.cpp`) — в `ERROR_TEXT_CALLS` (D-113).
- Из `lang.strings` ушла `lng_premium_stories_about_mobile` — убрана из `brand/strings.txt`.
- Проверка: 198 тестов патча на `1044202c`. Сборки трёх систем — CI.

## Язык записанного сообщения (задача 127)

- **D-116. Сначала языки человека, русский первым.** `SPEECH_LANGUAGE_EDITS` в `ci/patch.py`: без вердикта определителя сообщение читается по-русски, другой язык требует порога живой диктовки, русская модель загружается заранее (ADR 0077). Отступление от руководства апстрима: при обновлении сверить выбор языка записанных сообщений. Проверка: `verify_speech_language`, порча в `DAMAGE`. PR: https://github.com/sckraaa/pluma-desktop/pull/28.
