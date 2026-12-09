# Check of `macos-identity.md` (identity, network, distribution)

Checked against `~/pluma-work/reference-236/macos` (098396da), `~/pluma-work/reference-236/macos-core` (4334a025, unpatched),
`~/pluma-work/wt-pluma-ios-236/ci/patch.py`, `~/pluma-work/wt-pluma-desktop-236/ci/*`, `~/pluma-work/wt-121` (server) and
`~/pluma-work/pluma-macos`. Every count below was taken with `python3 -I` and `str.count` on the real file.
Nothing was edited or built.

## 1. Anchors

All 39 anchors, pins and "counted 0" checks of the spec were re-counted. **All match the stated count.**

| edit | file | stated | counted |
|---|---|---|---|
| E-1.1 | `Telegram.xcodeproj/project.pbxproj` `PRODUCT_BUNDLE_IDENTIFIER = ru.keepcoder.Telegram;\n` | 2 | 2 |
| E-1.2 | same, `...Telegram.TelegramShare;\n` | 2 | 2 |
| E-1.3 | `Config.swift` `return "ru.keepcoder.Telegram"` / `return "6N38VWS5BX"` | 1/1 | 1/1 |
| E-1.4 | `Telegram-Mac/Info.plist` CFBundleName block | 1 | 1 |
| E-1.5 | `TelegramShare/Info.plist` CFBundleDisplayName block | 1 | 1 |
| E-1.6 | `Telegram-Mac.entitlements` two group lines | 1 | 1 |
| E-1.7 | `TelegramShare.entitlements` two group lines | 1 | 1 |
| E-1.8 | `AccountManagerSetup.swift` `let databaseDeviceKeyService = ...` | 1 | 1 |
| E-1.8 note | `LoomUIInstall.swift` `org.telegram.loom.override-key.v1` | 1 | 1 |
| E-1.9 | `Telegram-Mac/Info.plist` URL types block | 1 | 1 |
| E-1.10 | `AppDelegate.swift` `LSSetDefaultHandlerForURLScheme("tg" ...` | 1 | 1 |
| E-1.11 | `AppDelegate.swift` `let url = event.paramDescriptor...` + `processURL(url)` | 1 | 1 |
| E-1.12 | `AuthTokenLoomLibrary.swift` / `ProxyExtensions.swift` | 1/1 | 1/1 |
| E-1.13 | `Config.swift` `return 9` / api_hash line | 1/1 | 1/1 |
| `"macos"` | `Config.swift` | 1 | 1 |
| P-2.1 | `AppDelegate.swift` `isICloudEnabled: false, networkEngineFactory: RustNetworkEngineFactory())\n` | 1 | 1 |
| E-2.2 | `AppDelegate.swift` `self.applyLeanSyncCoreDefault(accountManager: accountManager)\n` | 1 | 1 |
| E-2.3 | both Info.plist `CFBundleVersion` `283641` | 1/1 | 1/1 |
| D-4 | pbxproj `MARKETING_VERSION = 13.4.0` | 4 | 4 |
| E-3.1 | `Telegram-Mac/Info.plist` SUFeedURL..SUPublicEDKey block | 1 | 1 |
| E-3.2 / E-3.3 | `Release.xcconfig` / `Debug.xcconfig` DSA + SFEED_URL lines | 1/1 | 1/1 |
| E-3.4 | `AppUpdateViewController.swift` `productionPublicKey` | 1 | 1 (line 249) |
| E-3.5 | pbxproj `dsa_pub.pem in Resources */,` / `dsa_pub_prod.pem in Resources */,` (phase lines) | 1/1 | 1/1 |
| P-3.6 | `TelegramDisableUpdateChannel` return line | 1 | 1 |
| P-3.7 | `TGLoom` in `Telegram-Mac/Info.plist` / `loomUpdatesChannel` | 0/1 | 0/1 |
| P-4.1 | `Analytics.shared.isEnabled = false` | 1 | 1 (only assignment in app and packages) |
| P-4.2 | `AppCenter.framework in ` / `AppCenterCrashes.framework in ` | 0/0 | 0/0 |
| E-4.3a | `ChatListUIHooksInstall.swift` `import PreviewSenderUI\n` | 1 | 1 |
| E-4.3b | same file, the 11-line `resolvePeerByName` block | 1 | 1; `crashReportsBotUsername` in file: 2 |
| E-4.4 | `CrashRecovery.swift` `websiteURL` | 1 | 1 |
| E-4.5 | pbxproj `GoogleService-Info.plist in Resources */,` | 1 | 1 |
| §3.3 | `LocalAgentHooksInstall.swift` `dictator_release` | 1 | 1 |

### Replacements: are they valid in context

- E-1.4, E-1.5, E-1.9, E-2.3, E-3.1: well-formed plist after the replacement. In E-3.1 the f-string
  `${{SFEED_URL}}` gives `${SFEED_URL}`.
- E-1.11: `var url: String?`; `"tg:" + value.dropFirst(n)` is `String + Substring`, which the
  `RangeReplaceableCollection.+(lhs:rhs: Other) where Other: Sequence` overload accepts and returns `String`. Valid.
  `AppDelegate.eventProcessed` (`:1913`) and the cold-start replay (`:1628-1630`) take the already rewritten URL.
- E-2.2: `applyLeanSyncCoreDefault` has exactly one caller (`:645`). The `private` method left uncalled does not
  trigger a warning in Swift. Valid.
- E-4.3a/b: every symbol exists and is reachable from `ChatListUIHooksInstall.swift` once `ShareUI` is imported.
  `ShareCallbackObject.init(_ context: any AccountContextProtocol, callback: @escaping ([PeerId]) -> Signal<Never, NoError>)`
  is at `packages/ShareUI/Sources/ShareUI/ShareObjects.swift:269-279`. `ShareModalController(_ share: ShareObject, ...) -> ModalViewController?`
  is a public free function (`ShareModalController.swift:9-17`). `navigateToChat(navigation:context:chatLocation:...callback:)`
  is at `Telegram-Mac/app/ApplicationContext.swift:61`. `context` here is `AccountContext` (`sendCrashReports`, `:55`),
  which satisfies `any AccountContextProtocol`. `AppActionsInstall.swift:75` imports `ShareUI` the same way
  (`:1092-1098` use it). Two details:
  1. `ShareCallbackObject` allows several chats to be picked (it does not override `multipleSelection`), and the edit uses
     only `peerIds.first`. The upstream `ShareCallbackPeerTypesObject` (`ShareObjects.swift:281-300`) is single-select
     but needs `peerTypes`. Taking the first chat is acceptable. An alternative is to send to every chat picked.
  2. `L.crashReport.couldNotOpenBot` becomes unused (strings area; harmless).
  Not compiled, as the spec says (U-7).
- E-1.8: `PasscodeKeychainScope.service(databaseDeviceKeyService, ...)` (`AccountManagerSetup.swift:264`) wraps the
  constant, and `keychainScope` is nil outside DEBUG (`Config.swift:79-82`). A fresh service name is valid.

## 2. Claims

### Wrong or imprecise (none changes an edit)

1. **S-2 is wrong: the releases service already has a `macos` platform, and it is Pluma Desktop's Mac build.**
   `pkg/appreleases/appreleases.go:36-45` (`MacOS = "macos"` among `Platforms`), `:300-303` (`ValidVersion` for `MacOS`
   is the 4-part desktop version regex `^\d{1,4}(\.\d{1,9}){3}$`, `:292`), `:387-389` (`tmacupd`/`tarmacupd` updater keys
   → `MacOS`). `app/service/releases/internal/server/handler.go:106-110` serves `GET /dl/{platform}/latest` and
   `GET /dl/{platform}/{version}/{name}`, so `/dl/macos/latest` already returns Pluma Desktop's DMG.
   `handler_integration_test.go:265-292` uploads `platform=macos`, `Pluma-7.0.9.00007-macos-universal.zip`.
   Consequences:
   - The proposed `SFEED_URL .../dl/macos/versions.xml` (E-3.2) and the archive URL `SITE/dl/macos/<version>/<zip>`
     (§6.7) would share a namespace with Desktop's releases.
   - The native version `13.4.0` fails `ValidVersion("macos", ...)`.
   - `/dl/macos/versions.xml` (two segments after `/dl/`) matches no route today.
   S-2 needs a new platform id with its own version rule and its own feed route. The E-3.2 replacement then takes that
   id in place of `macos` (see M-1). Which Mac app the site's Mac button offers is part of owner question Q2.
2. Line citations that are off (the content is right):
   - `buildbox/build-mac.sh`:
     - `loom-strip-sources.py` is at `:82`, not `:87`;
     - the `Telegram.app` names are at `:78-81`, not `:83-86`;
     - the copy of `configurations/<channel>.xcconfig` is at `:38-40`, not `:39-41`.
   - `Telegram-Mac/Info.plist`: `CFBundleURLTypes` is at `:25-52`, not `:24-50`.
3. The §2.3 claim that `ApiEnvironment.version` "only feeds the engine-state and telemetry records" is right for
   `Network.swift:734, 761`. It also reaches `AccountTaskManager` (`State/AccountTaskManager.swift:41, 378`), for the same
   engine-state purpose. This is not an `initConnection` field, so the conclusion stands.
4. D-4 has a user-visible side effect the spec does not mention. About shows
   `"\(CFBundleShortVersionString).\(CFBundleVersion)"` (`packages/SettingsUI/Sources/SettingsUI/AboutLoomLibrary.swift:8`),
   so a Pluma build reads `13.4.0.283641.12`. This is acceptable, but it should be listed.
5. P-4.2 is incomplete. The pbxproj also references `AppCenterAnalytics.framework` (`:1739`, `:3585`). Add
   `'AppCenterAnalytics.framework in '` (counted 0) to the pin.

### Confirmed (spot list)

- Config.swift structure and `group = teamId + "." + bundleId` (`:55-57`), `appData` (`:59-63`).
- Callers:
  - `AppDelegate.swift:371, 403, 413` (the `privateAccessGroup` closure);
  - `ShareViewController.swift:38, 68, 285` (no engine factory);
  - `UNUserNotifications.swift:355`;
  - `main.swift:42-43`.
- Keychain: `readDatabaseDeviceKey` falls back to the file keychain when not entitled
  (`AccountManagerSetup.swift:200-250`), and `databaseDeviceKeyDataProtectionEntitled` (`:90-98`) needs
  `keychain-access-groups`, or an application-identifier together with the group. `sharedAccessGroup()` returns the
  configured `appGroupIdentifier` (PasscodeCore `Passcode.swift:72-77`, read in `~/pluma-work/reference-236/ios` at
  4334a025: PasscodeCore is not in the sparse macos-core checkout).
- Entitlements: Debug → `Telegram-Mac.entitlements` (pbxproj 5696), Release → `Telegram-Sandbox.entitlements` (5455).
  No XPC entitlement file holds a group or keychain group.
  `CallsMediaHelper.entitlements` holds only `app-sandbox`, which `xpc-services.py require_entitlements` accepts.
- XPC IDs: 15 `ru.keepcoder.Telegram.*` plus `org.telegram.calls.RemoteVideo`, each ×2 in the pbxproj. The code
  references are as cited. `TelegramUpdateDelta` is embedded at `$(CONTENTS_FOLDER_PATH)/Helpers`
  (pbxproj 935-945; the spec does not give the path, so §6.5.1 should sign `Contents/Helpers/TelegramUpdateDelta`).
- Network engine:
  - `resolveNetworkEngine` (`Network.swift:476-499`);
  - the core default is `.rust` (`SyncCore_NetworkEngineSettings.swift:8-10`), and iOS `NETWORK_ENGINE_DEFAULT`
    turns it to `.mtProtoKit` (iOS patch.py 111-113, applied in `patch_network`, 1742);
  - the only release-build writer is `DeveloperLoomLibrary.swift:185-205`;
  - `NetworkLab.swift:106` and `LoomParityLab.swift:2114` run only in DEBUG (AppDelegate `#if DEBUG` 1555-1598;
    `LoomParityLab.swift` line 1 is `#if DEBUG`).
- Lean sync core: `LeanSyncCoreSwitch.swift:6-75` as described. The iOS patch has no lean-sync edit (grep).
- `patch_core` uses from `Config` only `ipv*`, `port`, `layer`, `rsa_pem`, `app_name`, `dev_cdn_http` and `edge_urls`
  (checked by script), so iOS's `config/app.env` passes no iOS identity into the core. The core mode also requires
  `--server-port` (iOS patch.py 13631), which §6.1 elides with "…".
- `MTApiEnvironment.m:396-406` builds `"%@ (%@) %@"` with `SOURCE` on macOS; `_langPack = @"macos"`.
- Sparkle:
  - `updateChannelEnabled`, `makeUpdateDriver` and `setAppUpdaterBaseDomain` are as described (`:1815-1826`, `:1894-1911`);
  - the archive must be a single `.app` whose bundle ID matches (`:1175-1185`), newer by `SUStandardVersionComparator`
    (`:1119-1123`), with an `edSignature` check (`:852-857`) and the designated requirement (`:1187-1238`);
  - the 20-minute check is at `:2016`;
  - DEBUG builds skip the check unless `TG_DEBUG_UPDATES` is set (`:2047-2051`);
  - `configure-update-feed.py:13-15` sets `TelegramDisableUpdateChannel`.
- Loom updates: `LoomUpdatesInstall.swift` (`:104-150`) and `loom-publish.py:175-176, 602` are as described.
- Translate: the split Google literal is at `Translate.swift:321-336`. Its only callers are
  `TranslateLoomLibrary.swift:231` (`tryAlternative`) and `:237` (`.alternative`).
- railway.app: gated by `dev == 1` at all three entry points (`AppDelegate.swift:1926`, `ChatListController.swift:1245`,
  and `HTMLDemoChatContents.swift:55`, reached only from the other two).
- Analytics: `help.saveAppLog` sink (`Analytics.swift:44-55`).
- App version on the server: `appName` comes from `lang_pack`, and `macos` is already mapped to "Pluma macOS"
  (`app/service/authsession/internal/dao/authorization_settings.go:143-161`). So the sessions list already names the
  native app correctly.
- api_id: the server knows only `10001`/`10002` by constant (`help.getAppUpdate_handler.go:33-37`); any other api_id
  gets `help.noAppUpdate`. `10005` is free.

## 3. Missed places

### M-1 (correction of E-3.2/E-3.3 and S-2, needs the server decision): the feed path

The `macos` platform id is taken (claim 1). Write the native app's feed under a new platform id `MAC_PLATFORM`, an
owner/server choice to be made together with Q2 (proposal: `macapp`).
- E-3.2 new: `f'SFEED_URL = https:$(SIMPLE_SLASH)/{SITE_HOST}/dl/{MAC_PLATFORM}/versions.xml\n'`
- E-3.3 new: `f'SFEED_URL = https:$(SIMPLE_SLASH)/127.0.0.1/dl/{MAC_PLATFORM}/versions.xml\n'`
- §6.7 archive `url` = `SITE/dl/{MAC_PLATFORM}/<version>/<zip>`.

The old anchors and their counts are unchanged.

Server work S-2 (rewritten):
- add the platform to `appreleases.Platforms` with its own `ValidVersion` rule (for `13.4.0` plus the build);
- add `GET /dl/{MAC_PLATFORM}/versions.xml` before the generic routes;
- decide what `releases.json` and the site's Mac button offer while both Mac apps exist;
- `CanBeMandatory` stays false for it.

### M-2 (optional, coexistence; with E-1.8): the keychain ACL description

`Telegram-Mac/account/AccountManagerSetup.swift`:
- old `'    guard SecAccessCreate("Telegram" as CFString, applications as CFArray, &access) == errSecSuccess, let access else {\n'`
- counted 1 (python, `str.count`)
- new `f'    guard SecAccessCreate("{APP_NAME}" as CFString, applications as CFArray, &access) == errSecSuccess, let access else {{\n'`
- Why: the file-keychain item's access descriptor (`:84`), used only on the D-3 = no-profile path. The ACL prompt and
  Keychain Access would otherwise name the item Telegram's. It mirrors Desktop's "differs from Telegram in every place
  they could collide" (desktop `config/app.env` header). If the branding area prefers, it can own this edit instead.

### M-3 (to record, no edit proposed): fixed Application Support folders shared with any non-sandboxed Telegram build

D-2 makes the main app non-sandboxed, so `FileManager.urls(for: .applicationSupportDirectory)` is `~/Library/Application Support`,
not a container. Folders with fixed names:
- `Telegram Loom Customizations/<flavour>` in release builds, flavour `app` without the stamp
  (`Telegram-Mac/packages-integration/hooks/LoomUIInstall.swift:68-75`; signed overrides, key at `:95`);
- `Telegram/OpusDredWeights` (`packages/TelegramCallsCore/Sources/TelegramCallsCore/OpusDredWeightsLoader.swift:219-220`;
  SHA-256-checked weights, harmless);
- `Telegram Loom Updates` / `Telegram Loom Sources` (`LoomUpdatesInstall.swift:111-112`; dead without the stamp).

Bundle-ID-keyed ones (`ModelPreviewFailurePolicy.swift:16-18`, `DocumentFailurePolicy.swift:198-201`) are already separate.
A sandboxed Telegram (its Release config) uses its own container, so the overlap exists only with non-sandboxed Telegram
builds (unverified which builds Telegram ships that way, U-1).

Proposal: add to U-10. An edit is warranted only for `Telegram Loom Customizations`. With D-3 the override key differs
between the apps, so foreign files there would fail verification rather than load. That makes an edit low priority.

### M-4 (to record, mirrors iOS, no edit): call feedback goes to a fixed user id

`packages/CallsUI/Sources/CallsUI/CallRatingLoomLibrary.swift:38` sends the rating comment and, with `includeLogs`, the
call log file to `PeerId(CloudUser, 4244000)` (Telegram's feedback account) through the account. iOS has the same code
(`submodules/TelegramCallsUI/Sources/CallRatingController.swift:14` at 4334a025), and the iOS patch leaves it
(`grep 4244000 patch.py`: none). Behaviour is the same as Pluma iOS. Without that peer in the local store the send cannot
resolve. Calls area / server: decide whether id 4244000 must never be a real Pluma user.

### M-5 (S-3 extension): usernames the macOS code resolves by name, besides those listed

- `foursquare` (`packages/LocationUI/Sources/LocationUI/LocationPickerLoomLibrary.swift:57`, venues);
- `izweatherbot` (`Telegram-Mac/packages-integration/hooks/StoriesHooksInstall.swift:263`, story weather);
- `spambot` (`ChatUIHooksInstall.swift:167`).

These belong to their own areas (location ADR 0063, stories), but the "reserve names that are anybody's" rule of S-3
applies to them too.

### M-6 (pin): AppCenter

Add `'AppCenterAnalytics.framework in '` (counted 0 in `Telegram.xcodeproj/project.pbxproj`) to P-4.2.

### M-7 (§6 build detail)

- The nested-code list of §6.5.1 should name `Contents/Helpers/TelegramUpdateDelta` (pbxproj 938). The updater runs it
  as the delta helper (`AppUpdateViewController.swift:~1100`).
- §6.1 should list `--server-port` among the core-mode arguments.
- `xpc-services.py` derives each service's entitlements path as `Telegram-Mac/<xpc stem>/<stem>.entitlements` (`:42-43`).
  That works for upstream's names only, and is one more reason to keep D-1 (no XPC renames).

## 4. Not verified here (in addition to the spec's U-list)

- The TON wallet engine (`packages/WalletEngine`, `ProviderConfig.toncenterBaseUrl`, WalletEngineFFI.swift:7365-7452)
  takes its provider URL from somewhere outside the app sources read: no `ProviderConfig(` call outside tests and FFI.
  Whether the wallet opens connections to a Toncenter-compatible host is open (wallet area).
- `LocalAgent`, the Dictator assistant (Q5): `AIAssistantService.swift:509` (OpenRouter key page) and
  `LocalWebWidget.swift:5` (`cdnjs.cloudflare.com`, `cdn.jsdelivr.net`, `unpkg.com`) are further outbound hosts if the
  assistant stays.
- Whether `TelegramAppcastFactory` (the Sparkle fork, empty submodule) needs attributes beyond the
  `teleharness-appcast.py` shape for the per-architecture logic (`UpdateArchitecture.items`, `:594-618`). The universal
  fallback path suggests not, but this is unread.
