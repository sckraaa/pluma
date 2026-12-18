# Pluma patch of the native macOS app: identity, network, distribution (design)

Scope: identity (bundle IDs, groups, keychain, entitlements, URL schemes, api_id), the app side of the network
(engine, seeds, keys, app version, Lean sync core), every outbound path to Telegram-owned or third-party hosts
that is not a UI link, the updaters (Sparkle, Loom updates, Dictator), analytics and crash reporting, and the
signed release build. Design only: nothing was edited or built.

Sources read (all paths are absolute on this Mac):

- App: `~/pluma-work/reference-236/macos` (telegram-macos `098396da`). Below, file paths are relative to this root;
  core files are written `submodules/telegram-ios/...` and were read in `~/pluma-work/reference-236/macos-core`
  (Telegram-iOS `4334a025`, which is the iOS 13.5 release, `UPSTREAM_REF` of pluma-ios).
- Pluma iOS patch `~/pluma-work/wt-pluma-ios-236/ci/patch.py` and registry `~/pluma-work/wt-121/clients/patches/ios.md`.
- Pluma Desktop `~/pluma-work/wt-pluma-desktop-236/ci/*` and `~/pluma-work/wt-121/clients/patches/desktop.md`.
- Server repo `~/pluma-work/wt-121` (ADR 0035, 0064; `app/bff/configuration/internal/core/help.getAppUpdate_handler.go`,
  `help.getConfig_handler.go`, `app/bff/authorization/internal/dao/api.go`, `app/service/releases/internal/server/handler.go`).
- Current repo `~/pluma-work/pluma-macos` (`ci/patch.py`, `ci/build.sh`, `ci/fetch-upstream.sh`, `.github/workflows/macos.yml`).

Every count below was taken on the real files with a Python `str.count` script (the scratch script
`count.py`), not estimated. Strings are written as Python literals, as `ci/patch.py` takes them (`\t` and `\n` are
real tabs and newlines in the file). `TEAM`, `BUNDLE`, `APP_NAME`, `SCHEME`, `API_ID`, `API_HASH`, `ED_PUBLIC`, `SITE` (`https://pluma.chat`),
`SITE_HOST` (`pluma.chat`), `BUILD` are values from the configuration described in section 0.

---

## 0. Configuration (not edits)

Mirror iOS (`config/app.env` + `PLUMA_TEAM_ID` repository variable, `ci/patch.py` Config, lines 1455-1539) and
Desktop (`config/app.env`, D-047). Proposed `pluma-macos/config/app.env`:

```
PLUMA_APP_NAME=Pluma            # owner decision Q2 (coexistence with Pluma Desktop's Pluma.app)
PLUMA_BUNDLE_ID=chat.pluma.mac  # owner decision Q1
PLUMA_URL_SCHEME=plm            # the same in every Pluma client (ios config/app.env, desktop D-015)
PLUMA_API_ID=10005              # proposal; 10001 Android, 10002 iOS, 10003 Desktop, 10004 Web
PLUMA_API_HASH=<32 lowercase hex, generated once: openssl rand -hex 16; not a secret>
PLUMA_RELEASES_URL=https://pluma.chat   # the site of the releases service (ADR 0035)
```

- `config/update_ed25519.pub`: the public half of Pluma's own Sparkle EdDSA key (base64 of 32 bytes), committed.
  The private half lives only in `~/pluma-secrets/macos/` and the `release` environment secret (name proposal
  `PLUMA_SPARKLE_ED_KEY`). It can be generated with upstream's own tool,
  `xcrun swift buildbox/ed25519-sign.swift generate <file>` (usage line, `buildbox/ed25519-sign.swift:43`).
- `PLUMA_TEAM_ID`: the existing repository variable of pluma-ios (`ci/configure.sh:27`); the Mac app uses the same
  Apple team (unverified that Desktop's Developer ID certificate belongs to this same team; see U-6).
- `BUILD`: the run number of the workflow, as Desktop's `PlumaBuild` (D-077).
- Server address, port, IPv6, RSA key and edges are consumed by the core patch (section 2), not by app edits.

`ci/patch.py` gains arguments `--app config/app.env --team-id --ed-public config/update_ed25519.pub --build N`
and a `Config` check like iOS: bundle ID reverse-DNS and not `ru.keepcoder.`/`org.telegram.`; scheme not `tg`,
`telegram`, `ton`, `tc`; api_id > 0 and not 9; api_hash 32 hex and not `3975f648bb682ee889f35483bc618d1c`;
team ID `[A-Z0-9]{10}` and not `6N38VWS5BX`; EdDSA key 32 bytes and not Telegram's
`1kFPVqhl5OcffO9FgaRP375S+5Lqr6T0mIcXla57QGA=`.

---

## 1. Identity

### 1.1 Bundle identifiers

Targets and their identifiers (`Telegram.xcodeproj/project.pbxproj`, PBXNativeTarget section and the
`PRODUCT_BUNDLE_IDENTIFIER` lines 5512-6889):

| target | product | bundle ID upstream | Pluma |
|---|---|---|---|
| Telegram | Telegram.app | `ru.keepcoder.Telegram` (5512, 5753) | `BUNDLE` |
| TelegramShare | TelegramShare.appex (share extension) | `ru.keepcoder.Telegram.TelegramShare` (5566, 5623) | `BUNDLE.TelegramShare` |
| 16 XPC services | `*.xpc` in `Contents/XPCServices` | `ru.keepcoder.Telegram.{ModelPreviewService, LoomAssetService, LoomCMSVerifier, AudioDecodeService, LottieRender, LiveCaptions, LoomCompile, ImageDecode, CodeHighlight, MediaDecode, MediaDecodeStandby, WidgetService, Document, DocumentFast, DocumentRecognition}`, `org.telegram.calls.RemoteVideo` (CallsMediaHelper) | unchanged (decision D-1) |
| TelegramUpdateDelta | tool, "Embed Update Helper" phase (pbxproj 648, 941) | `ru.keepcoder.Telegram.UpdateDelta` | unchanged |

There is no notification service extension, no widget extension, no Siri/intents extension and no Loom
extension on macOS: `WidgetService` is an XPC service, and Loom has three XPC services (Asset, CMSVerifier,
Compile). The macOS app registers for no remote push: no `registerForRemoteNotifications`,
`aps-environment` or device-token code anywhere in `Telegram-Mac`, `packages`, `TelegramShare` (grep, 0 hits).

**E-1.1** `Telegram.xcodeproj/project.pbxproj`, counted 2:
- old `'PRODUCT_BUNDLE_IDENTIFIER = ru.keepcoder.Telegram;\n'`
- new `f'PRODUCT_BUNDLE_IDENTIFIER = {BUNDLE};\n'`
- Why: the app must be a different app to macOS than Telegram for macOS (data, defaults, TCC permissions,
  LaunchServices, Sparkle caches keyed by bundle ID, `AppUpdateViewController.swift:1940-1941`). Mirrors iOS
  (bundle ID from configuration, I-065) and Desktop D-045. Info.plist takes it through `$(PRODUCT_BUNDLE_IDENTIFIER)`
  (`Telegram-Mac/Info.plist:15-16`). The build is `CODE_SIGNING_ALLOWED=NO` (current `ci/build.sh`), so a command-line
  override would hit every target; the edit is per target.

**E-1.2** same file, counted 2:
- old `'PRODUCT_BUNDLE_IDENTIFIER = ru.keepcoder.Telegram.TelegramShare;\n'`
- new `f'PRODUCT_BUNDLE_IDENTIFIER = {BUNDLE}.TelegramShare;\n'`
- Why: an app extension is registered system-wide by PlugInKit under its own identifier; two installed apps with
  extensions of the same ID would collide. The extension must also be prefixed by its host's ID.

**E-1.3** `packages/ApiCredentials/Sources/ApiCredentials/Config.swift`, counted 1 each:
- old `'        return "ru.keepcoder.Telegram"\n'` (line 12) new `f'        return "{BUNDLE}"\n'`
- old `'        return "6N38VWS5BX"\n'` (line 15) new `f'        return "{TEAM}"\n'`
- Why: `ApiEnvironment.group = teamId + "." + bundleId` (`Config.swift:55-57`) is the App Group whose container
  holds all data (`containerURL`, `Config.swift:20-28`; used by `AppDelegate.swift:371, 403`, the share extension
  `TelegramShare/ShareViewController.swift:38`, notifications `Telegram-Mac/utils/UNUserNotifications.swift:355`,
  the crash marker `Telegram-Mac/app/main.swift:42-43`), the passcode's keychain group
  (`AppDelegate.swift:413`: `privateAccessGroup: { ApiEnvironment.group }`, and the database device key,
  `Telegram-Mac/account/AccountManagerSetup.swift:259-264`), and `appData` sent to the server
  (`Config.swift:59-63`). It must equal the signed `com.apple.security.application-groups` (E-1.6).

### 1.2 App name

**E-1.4** `Telegram-Mac/Info.plist`, counted 1:
- old `'\t<key>CFBundleName</key>\n\t<string>$(PRODUCT_NAME)</string>\n'`
- new `f'\t<key>CFBundleName</key>\n\t<string>{APP_NAME}</string>\n\t<key>CFBundleDisplayName</key>\n\t<string>{APP_NAME}</string>\n'`
- Why: the menu bar, Dock and Finder name. `PRODUCT_NAME` stays `$(TARGET_NAME)` = `Telegram`, so the executable
  and the built bundle keep upstream's names, which `buildbox/verify-build.sh:30-37`, `buildbox/build-mac.sh:83-86`
  and the updater's archive names (`AppUpdateViewController.swift:366-367`) rely on. The bundle is renamed
  `APP_NAME.app` when packaged, exactly as Desktop does (D-046, D-063: "inside the executable is still Telegram").
  The updater does not need the folder name: it takes the single `.app` of the archive whose bundle ID matches
  (`AppUpdateViewController.swift:1175-1185`).

**E-1.5** `TelegramShare/Info.plist`, counted 1:
- old `'\t<key>CFBundleDisplayName</key>\n\t<string>Telegram</string>\n'`
- new `f'\t<key>CFBundleDisplayName</key>\n\t<string>{APP_NAME}</string>\n'`
- Why: the name in the system Share menu (iOS does the same for its share extension, I-032).

Left to the branding area (listed, not designed here): `NSHumanReadableCopyright` "Copyright © 2024 Telegram"
(`Telegram-Mac/Info.plist`), the usage descriptions that name Telegram (`NSAudioCaptureUsageDescription`),
`Telegram-Mac/WidgetService/Info.plist` `CFBundleDisplayName` "Telegram Widgets", the icon.

### 1.3 App groups, keychain, entitlements

Upstream has two main-app entitlement files (`Telegram-Mac/*.entitlements`, read in full):
- `Telegram-Mac.entitlements` (Debug configuration, pbxproj 5696): no sandbox; groups
  `6N38VWS5BX.ru.keepcoder.Telegram`, `6N38VWS5BX.ru.keepcoder.Telegram.TelegramShare`; audio-input, camera, location.
- `Telegram-Sandbox.entitlements` (Release configuration, pbxproj 5455): sandbox, the same groups,
  `keychain-access-groups` `6N38VWS5BX.ru.keepcoder.Telegram`, `6N38VWS5BX.ru.keepcoder.TelegramShare`, network
  client/server, Downloads and user-selected files, and two restricted entitlements:
  `com.apple.developer.associated-domains` = `webcredentials:telegram.org` and `com.apple.developer.maps`.

Telegram signs its Stable direct build in a private deploy script (`buildbox/internal.sh:85`, `deploy-$tag.sh`, not
in the repository), so how it signs the downloadable app is not visible (U-1).

**Decision D-2 (to confirm): sign the main app non-sandboxed, with a Pluma copy of `Telegram-Mac.entitlements`.**
- Restricted entitlements (`associated-domains`, `maps`, `keychain-access-groups`) need a provisioning profile in
  the bundle; Pluma Desktop ships without one (D-064, D-065). `webcredentials:telegram.org` is Telegram's domain
  anyway.
- The non-sandboxed variant is what every upstream Debug build runs, so the app is known to work in it.
- Sparkle in a non-sandboxed app needs no installer XPC; upstream's Sparkle 2.9.6 is packaged without XPC services
  (`buildbox/embed-sparkle2.sh:10-17`).
- Consequence: without `keychain-access-groups` the database device key falls back from the data-protection
  keychain to the file keychain (`AccountManagerSetup.swift:200-230`: `dataProtectionEntitled(accessGroup)`, else
  `fileQuery`). See D-3 for the alternative with a profile.

**E-1.6** `Telegram-Mac/Telegram-Mac.entitlements`, counted 1:
- old `'\t\t<string>6N38VWS5BX.ru.keepcoder.Telegram</string>\n\t\t<string>6N38VWS5BX.ru.keepcoder.Telegram.TelegramShare</string>\n'`
- new `f'\t\t<string>{TEAM}.{BUNDLE}</string>\n\t\t<string>{TEAM}.{BUNDLE}.TelegramShare</string>\n'`

**E-1.7** `TelegramShare/TelegramShare.entitlements`, counted 1:
- old `'\t\t<string>6N38VWS5BX.ru.keepcoder.Telegram.TelegramShare</string>\n\t\t<string>6N38VWS5BX.ru.keepcoder.Telegram</string>\n'`
- new `f'\t\t<string>{TEAM}.{BUNDLE}.TelegramShare</string>\n\t\t<string>{TEAM}.{BUNDLE}</string>\n'`
- Why (both): the group must be the one `ApiEnvironment.group` names (E-1.3); the extension reads the main app's
  container (`ShareViewController.swift:38, 68`). Team-prefixed groups are what macOS grants without a profile
  (U-2). The sign step signs with these patched files (section 6), so the project and the signature agree.
  Desktop keeps a byte-checked copy instead (D-065); here the patched upstream file is the source, and `verify()`
  checks the whole file equals the expected text, so a new upstream entitlement stops the build.

`Telegram-Sandbox.entitlements` is left untouched and unused (the Release archive is built unsigned). `verify()`
asserts the signing step never names it.

**No edit, by decision D-1: the XPC service identifiers stay upstream's.** They are private to the bundle
(launchd looks them up inside the app's own `Contents/XPCServices`), and code names some of them literally:
`packages/LoomPlugins/Sources/LoomPlugins/PluginDeveloperVerifier.swift:7` (`ru.keepcoder.Telegram.LoomCMSVerifier`),
`packages/LoomCompilerXPC/Sources/LoomCompilerXPC/LoomCompilerXPCProtocol.swift:17` (`ru.keepcoder.Telegram.LoomCompile`),
`Telegram-Mac/packages-integration/hooks/WidgetEngineInstall.swift:5` (`ru.keepcoder.Telegram.WidgetService`),
`packages/CallsMediaIsolation/include/CallsRemoteVideo.hpp:26` and `packages/CallsMediaIsolation/audio/XpcTransport.mm:70`
(`org.telegram.calls.RemoteVideo`). Renaming would be 16 pbxproj pairs plus 5 code edits for no user-visible effect.
That embedded XPC names are per-app is from Apple's documentation as remembered, not re-read (U-3).

Other `6N38VWS5BX` literals, left as they are, with the reason:
- `submodules/BuildConfig/Sources/BuildConfig.m:112, 118` (`bundleSeedId`): only used by
  `getApplicationSecretKey`/`removeApplicationSecretKey`, whose access-group lines are commented out (`:139`, `:185`);
  no caller outside the file (grep).
- `packages/LocalAgent/Sources/LocalAgent/LocalAgentClient.swift:139` (`appGroup`),
  `packages/LocalAgent/Sources/LocalAgent/DictatorInstall.swift:50` (`teamIdentifier`),
  `Telegram-Mac/packages-integration/hooks/LocalAgentHooksInstall.swift:76` (`serverRequirement`): Dictator, Telegram's
  separate assistant app, which `ci/fetch-upstream.sh` already does not fetch (`tools/agent-harness update none`).
  Its fate is owner question Q5; if it stayed, these three must become Pluma's team and group.

**Decision D-3 (owner, Q3): a Developer ID provisioning profile, or none.** With a profile for `BUNDLE`
(application-identifier, team-identifier, `keychain-access-groups` `TEAM.BUNDLE`), the database device key and the
Loom override key go to the data-protection keychain under Pluma's own group (`AccountManagerSetup.swift:200-230`,
`Telegram-Mac/packages-integration/hooks/LoomUIInstall.swift:95`), as on Telegram's sandboxed build. Without one
they live in the login (file) keychain under service names shared with Telegram (`AccountManagerSetup.swift:60`
`org.telegram.database.device-key.v1`, account `profile.stable`; `LoomUIInstall.swift:95`
`org.telegram.loom.override-key.v1`). A Telegram build on the same Mac that also uses the file keychain would own
items with the same service and account; Pluma would then meet the other app's ACL (a system prompt) instead of
its own key. Telegram's Release configuration is sandboxed with keychain groups, so it should use the
data-protection keychain and not collide; unverified (U-1). Recommendation: start without a profile (Desktop's
model), and if the owner wants the stronger separation, add the profile (memory: profiles can be made through the
App Store Connect API) together with E-1.8.

**E-1.8 (only if D-3 = no profile, recommended with it)** `Telegram-Mac/account/AccountManagerSetup.swift`, counted 1:
- old `'let databaseDeviceKeyService = "org.telegram.database.device-key.v1"\n'`
- new `f'// pluma: its own service, so Telegram for macOS on the same Mac never owns this item.\nlet databaseDeviceKeyService = "{BUNDLE}.database.device-key.v1"\n'`
- Why: mirrors Desktop's rule "differs from Telegram Desktop's in every place the two could collide on one computer"
  (desktop `config/app.env` header; D-035, D-038). A fresh install has no older item to migrate.
  `LoomUIInstall.swift:95` (`org.telegram.loom.override-key.v1`, counted 1) would take the same treatment.

### 1.4 URL schemes

Registration: `Telegram-Mac/Info.plist:24-50` registers `tg`, `telegram`, `ton` (`.ton`) and `tc` (`.tonconnect`);
and at every launch the app makes itself the default handler of `tg`:
`Telegram-Mac/app/AppDelegate.swift:467-470` (`LSSetDefaultHandlerForURLScheme("tg" ...)`). Incoming URLs arrive only
through the Apple event handler (`AppDelegate.swift:209`, `handleURLEvent` `:1903-1906`, `processURL` `:1912-1983`),
and the parser recognises `tg://` only (`packages/TelegramLinks/Sources/TelegramLinks/LinkParsing.swift:45, 747`,
`URLHelpers.swift:44`).

**E-1.9** `Telegram-Mac/Info.plist`, counted 1:
- old
  `'\t\t\t<array>\n\t\t\t\t<string>tg</string>\n\t\t\t\t<string>telegram</string>\n\t\t\t</array>\n\t\t</dict>\n\t\t<dict>\n\t\t\t<key>CFBundleURLName</key>\n\t\t\t<string>$(PRODUCT_BUNDLE_IDENTIFIER).ton</string>\n\t\t\t<key>CFBundleURLSchemes</key>\n\t\t\t<array>\n\t\t\t\t<string>ton</string>\n\t\t\t</array>\n\t\t</dict>\n\t\t<dict>\n\t\t\t<key>CFBundleURLName</key>\n\t\t\t<string>$(PRODUCT_BUNDLE_IDENTIFIER).tonconnect</string>\n\t\t\t<key>CFBundleURLSchemes</key>\n\t\t\t<array>\n\t\t\t\t<string>tc</string>\n\t\t\t</array>\n\t\t</dict>\n'`
- new `f'\t\t\t<array>\n\t\t\t\t<string>{SCHEME}</string>\n\t\t\t</array>\n\t\t</dict>\n'`
- Why: mirrors iOS I-037/I-038 (only `plm`; `tg`, `telegram`, `ton`, `tc` not registered, so they keep opening
  Telegram and wallets) and Desktop D-015/D-016.

**E-1.10** `Telegram-Mac/app/AppDelegate.swift`, counted 1:
- old `'            LSSetDefaultHandlerForURLScheme("tg" as CFString, bundleId as CFString)\n'`
- new `f"            // pluma: Pluma's own scheme; tg:// stays Telegram's.\n            LSSetDefaultHandlerForURLScheme(\"{SCHEME}\" as CFString, bundleId as CFString)\n"`
- Why: upstream would take `tg://` away from an installed Telegram at every launch.

**E-1.11** `Telegram-Mac/app/AppDelegate.swift`, counted 1:
- old `'        let url = event.paramDescriptor(forKeyword: keyDirectObject)?.stringValue\n        processURL(url)\n'`
- new
  ```
  '        var url = event.paramDescriptor(forKeyword: keyDirectObject)?.stringValue\n'
  '        // pluma: a link of the app\'s own scheme opens as Telegram\'s tg:// does inside the app.\n'
  f'        if let value = url, value.lowercased().hasPrefix("{SCHEME}:") {{\n'
  f'            url = "tg:" + value.dropFirst("{SCHEME}:".count)\n'
  '        }\n'
  '        processURL(url)\n'
  ```
- Why: the one entry point of external URLs; everything after it (`inApp(for:)`, proxy settings at the login screen
  `:1965-1977`, the passport check `:1971`) parses `tg:`. Mirrors iOS I-040 (the app reads `plm://` as `tg://`) at the
  single place macOS needs it. `tg://` inside chats and from bots still works.

**E-1.12** links the app generates that other Pluma clients scan or open (mirror of iOS I-039):
- `packages/AuthUI/Sources/AuthUI/AuthTokenLoomLibrary.swift`, counted 1: old `'            inputs.url = "tg://login?token=\\(tokenString)"\n'`
  new `f'            inputs.url = "{SCHEME}://login?token=\\(tokenString)"\n'`. The QR of "log in by QR" on the
  Mac's login screen: Pluma iOS's scanner takes only `plm://` (I-039, `QrCodeScanScreen.swift`).
- `packages/ProxyUtils/Sources/ProxyUtils/ProxyExtensions.swift`, counted 1: old
  `'            link = "tg://\\(prefix)?server=\\(self.host)&port=\\(self.port)"\n'` new the same with `{SCHEME}://`.
  The proxy link and its QR (iOS I-039 `QrCodeScreen.swift`, `tg://proxy`/`tg://socks`).
- The remaining `tg://` literals (`Telegram-Mac/utils/InAppLinks.swift:2663` internal `tg://oauth`,
  `LinkParsing.swift`, `ContactTokenLink.swift:15`, `BotInviteLink.swift:10`, Loom plugins, LocalAgent) are parsing
  or internal and belong to the links area, with the `t.me` → `pluma.chat` work (iOS I-103..I-107). Counts per file
  are in the appendix.

Coexistence note: Pluma Desktop for Mac also registers `plm` (D-015); with both installed, E-1.10 makes the native
app the handler each time it starts. Owner question Q2.

### 1.5 api_id and api_hash

`packages/ApiCredentials/Sources/ApiCredentials/Config.swift:4-9` hard-codes Telegram for macOS's `9` and its hash; the
values reach `NetworkInitializationArguments` in the app (`AppDelegate.swift:1224`), the share extension
(`ShareViewController.swift:285`) and the login (`packages/AuthUI/Sources/AuthUI/AuthLoomLibrary.swift:956, 1268, 1331`).

**E-1.13** same file, counted 1 each:
- old `'        return 9\n'` new `f'        return {API_ID}\n'`
- old `'        return "3975f648bb682ee889f35483bc618d1c"\n'` new `f'        return "{API_HASH}"\n'`
- Why: the server tells platforms apart by `api_id` (ADR 0035 §4; `help.getAppUpdate_handler.go:33-36, 75-98`).
  Proposal `10005` (10001-10004 are taken: Android, iOS, Desktop, Web). Server work S-1.

`ApiEnvironment.language` returns `"macos"` (`Config.swift:64-66`, counted 1): kept; the server already holds a
`macos` language pack (research of 2026-12-04).

---

## 2. Network: what the app passes to the core

The core is patched by pluma-ios's `ci/patch.py --core` (`patch_core`, line 1748; `CORE_DIRS` line 1401):
one datacenter = Pluma's server for production and test (I-001), DC 1 on a fresh install (I-002), no backup
addresses (I-004..I-006), the server's RSA key in place of Telegram's production, test and backup-record keys
(I-008, I-009), MtProtoKit as the default engine (I-113, `NETWORK_ENGINE_DEFAULT`), edges, paths, CDN.
The app side was searched for anything that bypasses that (grep for `149.154.`, `91.108.`, `95.161.`,
`MTDatacenterAddress(`, `BEGIN RSA`, `seedAddress`, `apiId:` in `Telegram-Mac`, `packages`, `TelegramShare`):

- Seeds, keys, environment: none in the app. The test backend is chosen by `beginNewAuth(testingEnvironment:)`
  (Cmd-click "Add account", `packages/SettingsUI/Sources/SettingsUI/SettingsRootActions.swift:221-230`;
  `Telegram-Mac/account/SharedAccountContext.swift:646-648`); the core patch points the test backend at Pluma too
  (I-001), so it reaches only Pluma. `OfflineAccountSeed.swift` and `LoomParityLab.swift` are `#if DEBUG` (line 1 of each).
- `submodules/BuildConfig` of the macOS repo holds no network values (read `BuildConfig.m:1-240`).

### 2.1 Network engine: no app edit, a pin

`AppDelegate.swift:1224` passes `networkEngineFactory: RustNetworkEngineFactory()`. The core picks the engine from the
stored setting or, without one, `NetworkEngineSettings.defaultSettings`
(`submodules/telegram-ios/submodules/TelegramCore/Sources/Network/Network.swift:476-499`), which the core patch turns
to `.mtProtoKit` (`SyncCore/SyncCore_NetworkEngineSettings.swift:8-10` upstream `.rust`). On macOS the live
switching wrapper exists only while Rust is in play (`Network.swift:741-756`). The only app writer of `.rust` outside
DEBUG labs is Developer settings (`packages/SettingsUI/Sources/SettingsUI/DeveloperLoomLibrary.swift:185-205`), the
counterpart of iOS Debug Settings, which iOS leaves as upstream (patch.py lines 105-109). The share extension passes
no factory (`ShareViewController.swift:285`), so it is MtProtoKit always.

**P-2.1** `expect` in `Telegram-Mac/app/AppDelegate.swift`, counted 1:
`'isICloudEnabled: false, networkEngineFactory: RustNetworkEngineFactory())\n'`.
Why: if upstream ever passes a factory with its own default or a forced setting, the build stops and the choice is
made again. Plus a `verify()` check that the core's `SyncCore_NetworkEngineSettings.swift` contains
`NetworkEngineSettings(engine: .mtProtoKit)` (the core patch ran before the app patch).

### 2.2 Lean sync core

`AppDelegate.swift:645` calls `applyLeanSyncCoreDefault` once per install, which stores the override
`LeanSyncCoreSettings(useLeanSyncCore: true)` (`:1856-1863`). The core's rule: the override wins in every build;
without it the server key `ios_lean_sync_core` decides and is off when absent
(`submodules/telegram-ios/submodules/TelegramCore/Sources/State/LeanSyncCoreSwitch.swift:6-13, 55-72`). The iOS patch
has no edit for it (grep of `patch.py` for "lean": none), so on iOS it follows the server, off on Pluma.

**E-2.2** `Telegram-Mac/app/AppDelegate.swift`, counted 1 (the name occurs twice: this call and the definition):
- old `'                self.applyLeanSyncCoreDefault(accountManager: accountManager)\n'`
- new `'                // pluma: the Lean sync core follows the server (ios_lean_sync_core), as on iOS; untested against Pluma.\n'`
- Why: same behaviour as Pluma iOS; the new path is untested on Pluma's server (research of 2026-12-04, "MISSED").
  The private method stays, uncalled; Swift does not warn about it. Developer settings can still turn it on.

### 2.3 App version, device model, language pack

- `app_version` of `initConnection` is built by MtProtoKit, not by the app:
  `"<CFBundleShortVersionString> (<CFBundleVersion>) <SOURCE>"`, `SOURCE` from Info.plist on macOS
  (`submodules/telegram-ios/submodules/MtProtoKit/Sources/MTApiEnvironment.m:396-406`). With `Release.xcconfig`
  `SOURCE = STABLE` this is e.g. `13.4.0 (283641.12) STABLE`. `ApiEnvironment.version` ("13.4.0 STABLE",
  `Config.swift:107-113`) only feeds the engine-state and telemetry records (`Network.swift:734, 761`).
  The iOS core patch's `adhoc` suffix is inside `#if TARGET_OS_IPHONE` (patch.py lines 2915-2926), so it does not
  apply on macOS.
- Device model: `deviceModelPretty()` or the user's custom one (`AppDelegate.swift:1221-1224`,
  `packages/ApiCredentials/Sources/ApiCredentials/DeviceModel.swift`); kept as upstream.
- Language pack `macos` (`MTApiEnvironment.m:409-410`, `Config.swift:65`).
- Version scheme (decision D-4): keep `CFBundleShortVersionString` = upstream (`MARKETING_VERSION = 13.4.0`, pbxproj,
  counted 4) like Desktop keeps `AppVersion` (D-077), and make `CFBundleVersion` `"<upstream build>.<BUILD>"`.
  Sparkle compares `CFBundleVersion` (`AppUpdateViewController.swift:1119-1123, 1622-1625`,
  `SUStandardVersionComparator`), so successive Pluma builds of one upstream and the next upstream both order
  correctly. Upstream reads only the integer before the first dot (`Telegram-Mac/account/AccountManagerSetup.swift:561-576`,
  `parseBuildNumber`, used for the older-copies guard `AppDelegate.swift:505-509`), so `283641.12` stays above
  `legacyGuardFirstBuild = 283507`; a plain run number would not.

**E-2.3** `Telegram-Mac/Info.plist` and `TelegramShare/Info.plist`, counted 1 each:
- old `'\t<key>CFBundleVersion</key>\n\t<string>283641</string>\n'`
- new `f'\t<key>CFBundleVersion</key>\n\t<string>283641.{BUILD}</string>\n'`
- Why: D-4; the extension must carry the app's build (`buildbox/verify-build.sh:25-29`). The upstream number is part
  of the anchor on purpose: an upstream bump stops the patch and the base is updated with it.

---

## 3. Updates

### 3.1 Sparkle

How it works at this pin:
- `SUFeedURL` = `${SFEED_URL}` and `SUPublicEDKey` = Telegram's key in `Telegram-Mac/Info.plist:103-108`;
  `SFEED_URL` from `Telegram-Mac/Release.xcconfig:3` (`mac-updates.telegram.org/updates/versions.xml`) and
  `Debug.xcconfig:8` (`.../beta/versions.xml`). Telegram's CI replaces `Release.xcconfig` with
  `configurations/<channel>.xcconfig` (`buildbox/build-mac.sh:39-41`), whose Stable variant names `osx.telegram.org`
  and AppCenter (`configurations/Stable.xcconfig`); Pluma's build never runs that step.
- The feed is fetched by HTTPS (`ExternalUpdateDriver.checkForUpdates`, `AppUpdateViewController.swift:1575-1597`),
  must end with a Sparkle signature trailer verified with `SUPublicEDKey`
  (`SignedUpdateFeed.content`, `:263-277`), and the archive (`.zip` or `.tar.xz`, `:696-706`) must carry
  `sparkle:edSignature` for the same key (`:852-857`), contain exactly one `.app` with the installed bundle ID
  (`:1175-1185`), be newer (`:1119-1123`) and satisfy the installed app's designated requirement (`:1187-1238`).
- STABLE builds prefer the internal driver: the feed from the channel `macos_stable_updates_xml` and archives from
  channel messages, both through the logged-in account (`:1341-1346`, `:1389-1434`; `AppDelegate.swift:1617-1621,
  1691-1699, 1791-1797`). `TelegramDisableUpdateChannel = true` in Info.plist turns that off everywhere: only the
  external driver is made (`:1898-1911`) and the server's `autoupdate_url_prefix` is ignored (`:1815-1826`).
  Telegram's own tooling sets exactly this key for separate channels (`buildbox/configure-update-feed.py:13-15`).
- Checks every 20 minutes (`:1996-2020`), not in DEBUG unless `TG_DEBUG_UPDATES=1` (`:2045-2049`).

Decision: keep Sparkle, pointed at Pluma's releases service with Pluma's own EdDSA key (mirrors Desktop, whose
updater was kept with Pluma's own keys, D-074, D-075; ADR 0035 §5). Turning it off would leave the Mac app without
updates.

**E-3.1** `Telegram-Mac/Info.plist`, counted 1:
- old `'\t<key>SUFeedURL</key>\n\t<string>${SFEED_URL}</string>\n\t<key>SUPublicDSAKeyFile</key>\n\t<string>${DSA_PEM_FILE}</string>\n\t<key>SUPublicEDKey</key>\n\t<string>1kFPVqhl5OcffO9FgaRP375S+5Lqr6T0mIcXla57QGA=</string>\n'`
- new `f'\t<key>SUFeedURL</key>\n\t<string>${{SFEED_URL}}</string>\n\t<key>SUPublicEDKey</key>\n\t<string>{ED_PUBLIC}</string>\n\t<key>TelegramDisableUpdateChannel</key>\n\t<true/>\n'`
- Why: Pluma's key; no Telegram DSA key file; no update through channels (anyone can create a channel with that
  username on Pluma's server; the feed would still need Pluma's signature, but nothing should depend on it).

**E-3.2** `Telegram-Mac/Release.xcconfig`, counted 1:
- old `'DSA_PEM_FILE = dsa_pub_prod.pem\nSFEED_URL = https:$(SIMPLE_SLASH)/mac-updates.telegram.org/updates/versions.xml\n'`
- new `f'SFEED_URL = https:$(SIMPLE_SLASH)/{SITE_HOST}/dl/macos/versions.xml\n'`

**E-3.3** `Telegram-Mac/Debug.xcconfig`, counted 1:
- old `'DSA_PEM_FILE = dsa_pub.pem\nSFEED_URL = https:$(SIMPLE_SLASH)/mac-updates.telegram.org/beta/versions.xml\n'`
- new `'SFEED_URL = https:$(SIMPLE_SLASH)/127.0.0.1/dl/macos/versions.xml\n'`
- Why: Desktop's dev prefix is `https://127.0.0.1/dl/desktop` (D-075); no Telegram host in any build.
  (`//` starts a comment in xcconfig, hence upstream's `$(SIMPLE_SLASH)`.)

**E-3.4** `Telegram-Mac/updater/AppUpdateViewController.swift`, counted 1:
- old `'    static let productionPublicKey = "1kFPVqhl5OcffO9FgaRP375S+5Lqr6T0mIcXla57QGA="\n'`
- new `f'    static let productionPublicKey = "{ED_PUBLIC}"\n'`
- Why: the fallback when Info.plist lacks a key (`:254-261`, `:1517`); no Telegram key left in the client
  (iOS I-009 principle).

**E-3.5** `Telegram.xcodeproj/project.pbxproj`, counted 1 each (Resources phase):
- old `'\t\t\t\tC232EA3D1E1C06EF00C4D38C /* dsa_pub.pem in Resources */,\n'` new `''`
- old `'\t\t\t\tC21074241E77F5DF006EE5EF /* dsa_pub_prod.pem in Resources */,\n'` new `''`
- Why: Telegram's legacy DSA public keys; with `SUPublicDSAKeyFile` gone nothing reads them (grep for
  `dsa_pub`/`SUPublicDSAKey` in code: none). The orphan PBXBuildFile entries are harmless to Xcode.

**P-3.6** pins: `expect` `'    return Bundle.main.object(forInfoDictionaryKey: "TelegramDisableUpdateChannel") as? Bool != true\n'`
(counted 1) in `AppUpdateViewController.swift`, so E-3.1 keeps meaning what it means today.

Feed and archive format Pluma's CI must produce (from the code above and upstream's own generator
`buildbox/teleharness-appcast.py:9-41`): an RSS appcast with one `<item>`, `<enclosure url=… length=…
sparkle:version="<CFBundleVersion>" sparkle:shortVersionString=… sparkle:edSignature=… type=…/>` and
`<sparkle:minimumSystemVersion>`, signed with `buildbox/ed25519-sign.swift sign-feed` (appends the
`<!-- sparkle-signatures:` trailer `SignedUpdateFeed.content` expects) and the archive signed with
`ed25519-sign.swift sign`. Archive: `.zip` made by `ditto -c -k --keepParent` of the signed, notarized, stapled
`Pluma.app` (the DMG is for first installs). No `sparkle:dsaSignature`, no `internalUrl`/`environment`/`fileName`
attributes (they matter only with a channel domain, `:1631-1637`). `critical="true"` is honoured
(`SUAppcastItem.isCritical`, `:64-66`) if mandatory releases are ever wanted (Q7).

### 3.2 Loom remote updates: off

The app downloads new Loom screen bundles from the channel `loom_macos` through the account
(`Telegram-Mac/packages-integration/hooks/LoomUpdatesInstall.swift:12-78`), verified with `SUPublicEDKey`
(`:94-102`), but only if Info.plist carries `TGLoomFlavour` and `TGLoomABI` (`:104-131`); otherwise no store is
installed (`:144-150`) and baseline sources are not fetched (`:134-142`). Those keys are written only by
`buildbox/loom-publish.py stamp` (`loom-publish.py:175-176`), called from `buildbox/build-mac.sh:26-28`; Telegram's own
log says a build without the stamp "takes no Loom updates" (`loom-publish.py:602`). Pluma's build does not call it.
Decision: off, by the upstream mechanism, pinned:

**P-3.7** `verify()`: `Telegram-Mac/Info.plist` contains no `TGLoom` (counted 0 at the pin), and `ci/build.sh` never
invokes `loom-publish.py`; plus a check on the built app (section 6: `PlistBuddy -c 'Print :TGLoomABI'` must fail).
`expect` `'private let loomUpdatesChannel = "loom_macos"\n'` (counted 1) so a change of the mechanism is seen.
Why not an edit: an edit would disable a code path that is already dead without the stamp; with E-3.1 the
signature key is Pluma's anyway, so an archive Telegram signed would be rejected even if the stamp appeared.

Loom plugins: the repository URL and publisher key come from `LOOM_PLUGIN_REPOSITORY_URL`/`LOOM_PLUGIN_PUBLISHER_KEY`
build settings (`Telegram-Mac/Info.plist:99-102`), defined nowhere in the project (grep), so the repository is nil
(`Telegram-Mac/packages-integration/hooks/LoomPluginsInstall.swift:501-508`): no outbound connection. Pin with
`verify()` that no xcconfig or pbxproj defines `LOOM_PLUGIN_REPOSITORY_URL`.

### 3.3 Dictator updates

`DictatorInstaller.updatesSource = "dictator_release"` (`LocalAgentHooksInstall.swift:74`, counted 1) reads a Sparkle
feed and archives from a channel (`packages/LocalAgent/Sources/LocalAgent/DictatorInstaller.swift:320, 331-334`;
`LocalAgentHooksInstall.swift:1649-1669`); installs require Telegram's team signature
(`DictatorInstall.swift:49-50, 98`). Part of the AI assistant the research recommends leaving out (Q5); not designed
here. Server work S-3 reserves the username in any case.

---

## 4. Analytics, crash reporting, other outbound paths

### 4.1 AppAnalytics: already off; pin

`Analytics.shared.isEnabled = false` at `applicationWillFinishLaunching` (`AppDelegate.swift:286`, counted 1; the only
assignment in the app), the policy defaults to `enabled = false`
(`packages/AppAnalytics/Sources/AppAnalytics/AnalyticsScope.swift:107`) and refuses every event while off (`:151`,
`:184`). When on, events would go to `help.saveAppLog` of the account's server
(`Analytics.swift:44-55`; core `ManagedSynchronizeAppLogEventsOperations.swift:86`), i.e. to Pluma, not Telegram.
**P-4.1** `expect` `'        Analytics.shared.isEnabled = false\n'` (1) and `verify()` that `Analytics.shared.isEnabled`
occurs once in the file. Direct `addAppLogEvent` calls of Premium and the image editor
(`packages/PremiumUI/.../PremiumBoardingValues.swift:270-279`, `PreviewSenderLoomLibrary.swift:2399, 2436`) also go to
Pluma's server; left to the Premium area.

### 4.2 AppCenter: not linked; pin

`submodules/AppCenter/*.framework` is vendored (not a submodule, `.gitmodules`) and referenced only as files in a
group (pbxproj 1575-1576, 1720, 1740, 3584-3593) and a framework search path; no PBXBuildFile links or embeds it
(`'AppCenter.framework in '` counted 0) and no code imports it (grep). `APPCENTER_SECRET` exists only in
`configurations/*.xcconfig` and `Telegram-Mac/Beta.xcconfig`, which Pluma's build does not use.
**P-4.2** `verify()`: `'AppCenter.framework in '` and `'AppCenterCrashes.framework in '` count 0 in the pbxproj.

### 4.3 Crash reports: to a chat the user picks

The chat list shows a "quit unexpectedly" card for new `.ips` reports
(`packages/CrashReports/Sources/CrashReports/CrashReportStore.swift`); its action resolves the username
`macos_stable_updater_bot` (`CrashReportStore.swift:4`) and sends the reports there through the account
(`Telegram-Mac/packages-integration/hooks/ChatListUIHooksInstall.swift:55-68`). On Pluma's server that username is
anybody's. iOS's decision for the same case: the log goes to a chat the user picks ("the username of Telegram's
crash bot is anybody's here", iOS patch.py lines 3826-3832, `CRASH_REPORT_PROMPT`).

**E-4.3a** `Telegram-Mac/packages-integration/hooks/ChatListUIHooksInstall.swift`, counted 1:
- old `'import PreviewSenderUI\n'` new `'import PreviewSenderUI\nimport ShareUI\n'`
  (`ShareModalController` is `packages/ShareUI/Sources/ShareUI/ShareModalController.swift:9`, imported the same way by
  `AppActionsInstall.swift:75`).

**E-4.3b** same file, counted 1:
- old
  ```
  '    _ = (context.engine.peers.resolvePeerByName(name: crashReportsBotUsername, referrer: nil) |> filter { $0 != .progress } |> take(1) |> deliverOnMainQueue).start(next: { result in\n'
  '        guard let peer = result.result else {\n'
  '            showModalText(for: context.window, text: L.crashReport.couldNotOpenBot(crashReportsBotUsername))\n'
  '            return\n'
  '        }\n'
  '        navigateToChat(navigation: context.bindings.rootNavigation(), context: context, chatLocation: .peer(peer.id), callback: { controller in\n'
  '            if let preview = PreviewSenderController(urls: reports.map { $0.url }, chatInteraction: controller.chatInteraction, asMedia: false, attributedString: NSAttributedString(string: caption)) {\n'
  '                showModal(with: preview, for: context.window)\n'
  '            }\n'
  '        })\n'
  '    })\n'
  ```
- new
  ```
  '    // pluma: to a chat the user picks; the username of Telegram\'s crash bot is anybody\'s on Pluma\'s server.\n'
  '    let pick = ShareCallbackObject(context, callback: { peerIds in\n'
  '        guard let peerId = peerIds.first else {\n'
  '            return .complete()\n'
  '        }\n'
  '        DispatchQueue.main.async {\n'
  '            navigateToChat(navigation: context.bindings.rootNavigation(), context: context, chatLocation: .peer(peerId), callback: { controller in\n'
  '                if let preview = PreviewSenderController(urls: reports.map { $0.url }, chatInteraction: controller.chatInteraction, asMedia: false, attributedString: NSAttributedString(string: caption)) {\n'
  '                    showModal(with: preview, for: context.window)\n'
  '                }\n'
  '            })\n'
  '        }\n'
  '        return .complete()\n'
  '    })\n'
  '    if let modal = ShareModalController(pick) {\n'
  '        showModal(with: modal, for: context.window)\n'
  '    }\n'
  ```
- Why: mirrors iOS (`CRASH_REPORT_PROMPT`); the user still sees the files and the caption before sending
  (`PreviewSenderController`). `ShareCallbackObject` and its use are upstream's
  (`packages/ShareUI/Sources/ShareUI/ShareObjects.swift:269-279`, `AppActionsInstall.swift:1091-1098`).
  `crashReportsBotUsername` then occurs 0 times in the file (2 today); `verify()` checks that.
  Not compiled (U-7). The card title text names Telegram ("Telegram quit unexpectedly", docs/CRASH_REPORTS.md):
  strings area.

**E-4.4** `packages/CrashRecoveryUI/Sources/CrashRecoveryUI/CrashRecovery.swift`, counted 1:
- old `'private let websiteURL = URL(string: "https://macos.telegram.org")!\n'`
- new `f'// pluma: the site says how to get the current build.\nprivate let websiteURL = URL(string: "{SITE}/")!\n'`
- Why: the crash-recovery window's "download from the website" button (`:206`, `:328-337`); iOS sends the
  equivalent to `https://pluma.chat/` (patch.py `APP_DELEGATE` edit in "app update"). The visible link text
  `L.crashRecovery.websiteLink` is a string key (strings area).

### 4.5 GoogleService-Info.plist

`Resources/config/GoogleService-Info.plist` (Telegram's Firebase configuration; its contents were not opened, it
holds a key) is copied into the app (pbxproj 115, 4565) and read by nothing: `FirebaseApp.configure()` is commented
out (`AppDelegate.swift:452`); only Telegram's symbol-preserving script touches it
(`buildbox/preserve-symbols.sh:23-25`).

**E-4.5** `Telegram.xcodeproj/project.pbxproj`, counted 1:
- old `'\t\t\t\t274DF1DB2DC0BE0400188E7A /* GoogleService-Info.plist in Resources */,\n'` new `''`
- Why: no Telegram identifier or key shipped in Pluma's bundle (iOS principle of I-012). Checked on the built app
  (section 6).

### 4.6 Other outbound connections found (grep of `https?://` literals in code, labs, benches and mocks excluded)

| host | where | when | decision |
|---|---|---|---|
| `mac-updates.telegram.org`, `osx.telegram.org`, `api.appcenter.ms` | xcconfigs | updater | E-3.2/E-3.3; configurations/* unused |
| `itunes.apple.com/lookup` | `packages/ChatListUI/Sources/ChatListUI/AppStoreUpdateCheck.swift:7` | only `#if APP_STORE` (`Telegram-Mac/app/MainViewController.swift:31-39`) | none (not built) |
| `translate.googleapis.com` (split literal) | `packages/Translate/Sources/Translate/Translate.swift:321-336` | when the server's translation config is `alternative`, or the server answers `tryAlternative` (`packages/TranslateUI/Sources/TranslateUI/TranslateLoomLibrary.swift:215-240`) | server must never do either (S-5; ADR 0064 already keeps config `enabled`) |
| `voxel-clash-production.up.railway.app` | `packages/HTMLBubbles/Sources/HTMLBubbles/HTMLMultiplayerDemoClient.swift:17`, `AppDelegate.swift:1924-1928` | only with app config `dev == 1` | server never sends `dev` (S-4) |
| `ss3.4sqi.net` | `packages/LocationUI/Sources/LocationUI/LocationPickerLoomLibrary.swift:456` | venue icons in the location picker | location area (ADR 0063) |
| `tgb.smart-glocal.com` | `packages/PaymentsUI/Sources/PaymentsUI/PaymentsCardLoomLibrary.swift:185-186` | card payments | payments not offered |
| `tonviewer.com` (fallback of `ton_blockchain_explorer_url`) | `packages/StarsUI/.../StarGiftNftLoomLibrary.swift:2382` | gift NFT link | UI link, gifts area |
| `youtube.googleapis.com` | `packages/InAppVideoServices/Sources/youtube/XCDYouTubeVideoOperation.m:270` | embedded YouTube | as upstream |
| `telegram.org/*`, `t.me`, `fragment.com`, `maps.google.com`, `apps.apple.com` | many UI literals (appendix) | user taps | links area |

No automatic connection to a Telegram host remains after E-3.x, E-4.3, E-4.4 (the internal update driver, Loom
updates, crash bot and Dictator all go through Pluma's server via the account; the feed host is Pluma's).

---

## 5. Things verified to need no edit (pins for `verify()`)

- Push: none on macOS (section 1.1). Notifications are local (`UNUserNotifications.swift`).
- iCloud: `isICloudEnabled: false` (`AppDelegate.swift:1224`).
- App Store-only code (`#if APP_STORE`) is not compiled: the build passes `STABLE`, not `APP_STORE`.
- `autoupdate_url_prefix` from Pluma's `help.getConfig` (`help.getConfig_handler.go:63-65`, `/dl/desktop`) reaches
  `setAppUpdaterBaseDomain` (`AppDelegate.swift:1604-1617`) and is ignored with E-3.1 (`AppUpdateViewController.swift:1815-1819`).
- The share extension uses the same `ApiEnvironment` (api_id, group, language) and no engine factory
  (`ShareViewController.swift:270-285`).

---

## 6. The signed release build

Current `ci/build.sh` builds only Debug, unsigned, arm64, `MACOSX_DEPLOYMENT_TARGET=12.0`. A release needs (mirroring
Desktop `ci/macos.sh`, `ci/package.sh`, `ci/sign-macos.sh`, `ci/make-dmg.sh`, `ci/publish.sh`, `staple-macos.yml`, and
upstream `buildbox/archive-release.sh`, `buildbox/verify-build.sh`, `buildbox/xpc-services.py`):

1. **Patch order.** `ci/fetch-upstream.sh` as today; then pluma-ios's `ci/patch.py --core --source
   upstream/submodules/telegram-ios --tgcalls upstream/submodules/tgcalls --upstream <pluma-ios>/upstream.env --app
   <pluma-ios>/config/app.env --server-ipv4 … --rsa-public-key … --team-id … --edge-ws-urls …`, from a pluma-ios commit
   pinned in `upstream.env` (`PLUMA_IOS_REF`), whose `UPSTREAM_REF` must equal `CORE_REF` (both `4334a025` today; the
   check belongs in `fetch-upstream.sh`); then pluma-macos's own `ci/patch.py` (sections 1-4 plus today's
   `CORE_EDITS`/`APP_EDITS`). Note: core mode skips iOS's `verify()` (patch.py 13646-13649), so pluma-macos's
   `verify()` should run the "no Telegram address or key in the network code" scan itself over
   `submodules/telegram-ios/submodules/{MtProtoKit,TelegramCore/Sources,TelegramVoip/Sources}` (U-5).
2. **`build.sh release`.** `xcodebuild archive -workspace Telegram-Mac.xcworkspace -scheme Release -configuration Release
   -xcconfig buildbox/swift-optimization.xcconfig "SWIFT_ACTIVE_COMPILATION_CONDITIONS=\$(inherited) STABLE"
   CODE_SIGNING_ALLOWED=NO COMPILER_INDEX_STORE_ENABLE=NO` for `arm64 x86_64`, best through upstream's
   `buildbox/archive-release.sh` (it adds the SharedCore export-list relink and `sharedcore-check.sh`; it forwards
   extra settings to xcodebuild, `archive-release.sh:31-42`). Do **not** run `configure-update-feed.py`,
   `loom-publish.py`, or copy `configurations/*.xcconfig` (`build-mac.sh:25-41`). Then
   `python3 -I buildbox/loom-strip-sources.py Telegram.app` as `build-mac.sh:87` does, and
   `buildbox/verify-build.sh` (labs absent, x86_64 loading, share version = app version). Deployment target: the
   project says 10.13 (pbxproj), `build.sh app` forces 12.0; the release must use one value and the appcast's
   `minimumSystemVersion` the same (research: a launch crash on macOS 12 is reported upstream; U-8).
3. **Pluma checks of the built app** (before signing): `CFBundleIdentifier` = `BUNDLE`, share = `BUNDLE.TelegramShare`,
   `CFBundleURLSchemes` = `[plm]` only, `SUFeedURL` on `SITE`, `SUPublicEDKey` = `ED_PUBLIC`,
   `TelegramDisableUpdateChannel` true, no `SUPublicDSAKeyFile`, no `TGLoomABI`/`TGLoomFlavour`, `SOURCE` = `STABLE`,
   no `GoogleService-Info.plist`/`dsa_pub*.pem` in `Contents/Resources`, `CFBundleVersion` = `283641.BUILD` in both.
4. **Package.** Rename `Telegram.app` → `APP_NAME.app` (Desktop D-063); `.sha256` next to each file.
5. **Sign (`ci/sign-macos.sh sign`, release environment, GitHub runner only).** Temporary keychain from
   `PLUMA_DEVELOPER_ID_P12`/`PLUMA_DEVELOPER_ID_PASSWORD` as Desktop. Never `--deep` with the app's entitlements
   (that would give every XPC service the app's entitlements). Order, inside out, all with
   `--force --timestamp --options runtime`:
   1. nested code: `Contents/Frameworks/*.framework` and dylibs, including `Sparkle.framework/Versions/B/Autoupdate`
      and `Updater.app` (upstream's re-sign in `buildbox/embed-sparkle2.sh:21-23` used the build identity, absent
      here), and `SharedCore.framework`; the update helper `TelegramUpdateDelta` (pbxproj "Embed Update Helper");
   2. the XPC services with their own entitlements: `python3 -I buildbox/xpc-services.py sign-appstore <app>
      <source> --identity <id> --keychain <kc>` (it signs nested frameworks of app, appex and services and then each
      service with `Telegram-Mac/<Service>/<Service>.entitlements`, requiring the sandbox/Enhanced Security set,
      `xpc-services.py:9-17, 58-72`; the mode name is upstream's, it is not App Store specific in what it does);
      this covers `CallsMediaHelper.xpc` (embedded, pbxproj 705-711, 902) with its sandbox-only file;
   3. `Contents/PlugIns/TelegramShare.appex` with `TelegramShare/TelegramShare.entitlements` (patched, E-1.7);
   4. the app with `Telegram-Mac/Telegram-Mac.entitlements` (patched, E-1.6) and, if D-3 says so, the embedded
      Developer ID provisioning profile and the keychain entitlements;
   5. `codesign --verify --deep --strict`, `xpc-services.py verify`.
6. **DMG and notarization.** Desktop's `ci/make-dmg.sh` (dmgbuild, pinned requirements, `brand/dmg` background) and
   the two-step `notarytool submit` / `wait 30m` / `staple-macos.yml` flow of `ci/sign-macos.sh` unchanged in shape;
   secrets by the same names (`PLUMA_NOTARY_KEY`, `PLUMA_NOTARY_KEY_ID`, `PLUMA_NOTARY_ISSUER_ID`). Notarize the DMG
   (it covers the app inside); staple both the app (for the update `.zip`, made after stapling) and the DMG.
7. **Update archive and feed (`ci/publish.sh macos`).** `ditto -c -k --keepParent APP_NAME.app` → `.zip`;
   `xcrun swift buildbox/ed25519-sign.swift sign <zip> <key>` → `sparkle:edSignature`; write the appcast (shape of
   `buildbox/teleharness-appcast.py`, without DSA/internal attributes, `url` = `SITE/dl/macos/<version>/<zip>`);
   `ed25519-sign.swift sign-feed versions.xml <key>`; upload DMG, zip, `versions.xml` to `POST /dl/upload` with
   `RELEASES_UPLOAD_TOKEN`. Before signing, check the key against `config/update_ed25519.pub` as upstream does
   (`buildbox/check-update-signing.py:27-41`, `ed25519-sign.swift public`).
8. **Workflow.** Add jobs to `.github/workflows/macos.yml` as Desktop's `desktop.yml` does: build for the server's
   repository variables, encrypt the unsigned zip for the owner (`ci/encrypt.sh`, age) when not signing, `sign-macos`
   in environment `release` (owner approval), `staple-macos.yml`, then publish. Runner `macos-26`, Xcode 26.6
   (`upstream.env`). x86_64 needs the libraries built for both architectures (`build.sh libraries`; U-9).

---

## Decisions taken here (to confirm)

- D-1. XPC service and update-helper bundle IDs stay upstream's (private to the bundle; 5 code references).
- D-2. Main app signed non-sandboxed with the patched `Telegram-Mac.entitlements` (no restricted entitlements);
  `Telegram-Sandbox.entitlements` unused.
- D-3. No provisioning profile at first (file keychain), with E-1.8 for coexistence; a profile is the stronger option.
- D-4. Version: `CFBundleShortVersionString` upstream's, `CFBundleVersion` `<upstream build>.<BUILD>`.
- D-5. Sparkle kept, Pluma feed and EdDSA key, channel driver off; 20-minute check interval kept as upstream.
- D-6. Loom updates off by the upstream "no stamp" mechanism, pinned, not by an edit.
- D-7. Lean sync core follows the server, as on iOS (E-2.2); network engine default MtProtoKit from the core patch,
  the Developer settings switch kept as upstream (as iOS Debug Settings).
- D-8. Crash reports go to a chat the user picks (as iOS); analytics stay off as upstream.

## Owner questions

- Q1. Bundle ID `chat.pluma.mac` (Desktop is `chat.pluma.desktop`, iOS `chat.pluma.app`). It cannot change after
  the first release without losing data (new group container).
- Q2. Name and coexistence with Pluma Desktop on the same Mac: two `Pluma.app` cannot share `/Applications`, and both
  claim `plm://` (the native app takes it at each launch, E-1.10). Options: a distinct name for the native app until
  it replaces Desktop on Mac (for example "Pluma Beta"), or retire Desktop's Mac build first.
- Q3. Developer ID provisioning profile for `BUNDLE` (data-protection keychain under Pluma's group; needed later for
  passkeys with `webcredentials:pluma.chat`), or none for now.
- Q4. api_id `10005` and a new api_hash.
- Q5. Dictator / AI assistant, Loom plugins: out of the first version? (Affects `dictator_release`, LocalAgent's
  Telegram team and group literals.)
- Q6. A new Sparkle EdDSA key pair for the Mac app (generated on the owner's machine into `~/pluma-secrets/macos`),
  separate from Desktop's update keys.
- Q7. Mandatory Mac updates: Sparkle supports `critical`; ADR 0035 says desktop platforms have none. Keep none?

## Server work

- S-1. api_id `10005`: document it in ADR 0035's table and `help.getAppUpdate_handler.go` (constant and an explicit
  `help.noAppUpdate` for it, as for Desktop: Sparkle updates the Mac app). Note: the server checks no api_id or
  api_hash at all (`app/bff/authorization/internal/dao/api.go:15-24` is upstream's TODO stub); pre-existing gap.
- S-2. Releases service: a `macos` platform in `appreleases` (`Known`, `ValidVersion`, files: the DMG, the update
  `.zip`, the signed `versions.xml`); `GET /dl/macos/latest` → the DMG; `GET /dl/macos/versions.xml` → the feed of the
  current (non-withdrawn) release, `Cache-Control: no-cache`. The feed is signed by CI per release, so the server
  never holds the EdDSA key; withdrawing a release serves the previous release's feed, and Sparkle never offers an
  older build, so clients already on the withdrawn build stay there (document in `docs/ops/releases.md`). The
  site's download button for Mac (`releases.json`). Optionally exclude `/dl/macos` from the `autoupdate_url_prefix`
  logic (harmless today).
- S-3. Reserve usernames that Telegram's macOS code resolves: `loom_macos`, `macos_stable_updates_xml`,
  `macos_beta_updates_xml`, `dictator_release`, `macos_stable_updater_bot` (defence in depth; after this patch none
  is used by a Pluma build except possibly Dictator's).
- S-4. App config: never send `dev` (= 1 opens the railway.app demo), `ios_lean_sync_core` stays absent. Consider
  `mtproto_engine_rust_disabled` as a server-side guarantee of MtProtoKit for iOS and Mac (its exact semantics were
  not read; `Network.swift:461` `networkEngineRustDisabledReason`; U-4).
- S-5. Translation: never answer `TRANSLATIONS_DISABLED_ALT`/`tryAlternative` and never set `alternative`: the Mac app
  then sends the text to Google (`TranslateLoomLibrary.swift:215-240`). ADR 0064 already keeps the config
  `enabled`/`disabled`; check the error mapping too.
- S-6. Language pack `macos`: the new strings of 13.4 (and of the edits that change texts) must exist there; strings area.

## Not verified

- U-1. How Telegram signs its downloadable Stable build (sandboxed with `Telegram-Sandbox.entitlements` or not):
  the deploy script is private. D-2/D-3 reason from the pbxproj only.
- U-2. That a non-sandboxed Developer ID app and its sandboxed extension get the team-prefixed App Group container
  without a provisioning profile on current macOS (from memory of Apple's rules, not read). First signed build must
  show data in `~/Library/Group Containers/TEAM.BUNDLE/stable`.
- U-3. That embedded XPC service names are per-app in launchd, so upstream's IDs inside Pluma cannot collide with an
  installed Telegram (memory, not read).
- U-4. `mtproto_engine_rust_disabled` semantics and whether a stored `.rust` choice survives it (not read).
- U-5. That nothing in the macOS app's own sources adds network addresses at runtime beyond what grep found
  (grep-based; Rust crate sources are outside the sparse core checkout).
- U-6. That Desktop's Developer ID certificate and pluma-ios's `PLUMA_TEAM_ID` are the same Apple team (secrets not
  read). The group prefix must be the team that signs.
- U-7. Nothing was compiled: E-1.11 (`String + Substring`), E-4.3b (types of `ShareCallbackObject`'s callback and
  `ShareModalController`) are written from the signatures read, not built.
- U-8. Hardened runtime on the main app: upstream sets `ENABLE_HARDENED_RUNTIME = NO` for the app target; whether
  anything in-process (JavaScriptCore for widgets, Loom, WebRTC, the Rust engine) needs `cs.allow-jit` or
  `cs.disable-library-validation` under it is unknown; test calls, widgets, mini apps, Loom screens on the
  notarized build. Also the minimum macOS (12 vs 10.13 vs upstream crash reports on 12).
- U-9. Sparkle 2.9.6 from the `macosswift/sparkle` submodule (empty in this checkout): whether it still requires
  `SUPublicDSAKeyFile` when present, and whether its `Autoupdate` installs over a non-sandboxed app at a renamed path
  (`Pluma.app`) cleanly. Universal build time and size on the free runner.
- U-10. Keychain coexistence with a Telegram build on the file keychain (D-3) was reasoned from code, not tried;
  `WebAppSecureStorage` uses the fixed service `TMASecureStorage` in the file keychain
  (`packages/WebAppUI/Sources/WebAppUI/WebAppSecureStorage.swift:34-48`), shared by name with Telegram; accounts carry a
  per-install UUID, so items should not collide, only be listed (`countKeys`).

## Appendix: `tg://` literals for the links area (files, occurrences of `"tg://`, `"tg:`, `scheme == "tg"`, `"telegram:`, `"tg"`)

`packages/DocumentXPC/.../DocumentInlineMarkdownParser.swift` 8, `packages/LocalAgent/.../AIAssistantMarkdown.swift` 7,
`packages/LocalAgent/.../LocalAgentEngineActions.swift` 6, `packages/TelegramLinks/.../LinkParsing.swift` 4,
`packages/ChatUI/.../RichTextEditorMessageConversion.swift` 4, `packages/WebAppUI/.../WebpageModalLoomLibrary.swift` 3,
`packages/LoomPlugins/.../PluginRuntime.swift` 3, `Telegram-Mac/app/AppDelegate.swift` 3, `packages/Translate/.../Translate.swift` 2,
`AIAssistantMarkdownImport.swift` 2, `DocumentSanitizedText.swift` 2, `InstantPageV2View.swift` 2, `ChatRichTextEditorLink.swift` 2,
`ChatLoomDrawnRichText.swift` 2, `LoomPluginsInstall.swift` 2, `DevInspectorInstall.swift` 2, and one each in
`TranslateLoomLibrary.swift`, `TextRecognizing.swift`, `URLHelpers.swift`, `ContactTokenLink.swift`, `BotInviteLink.swift`,
`ProxyExtensions.swift` (E-1.12), `ObjcUtils.m`, `PluginReview.swift`, `telegram-tools.json`, `QRCodeActions.swift`,
`LookupActions.swift`, `CustomEmojiSendActions.swift`, `InstantPageTextItem.swift`, `InstantPageLoomLibrary.swift`,
`ChatCompactTextItem.swift`, `ChatExportHtmlWriter.swift`, `AuthTokenLoomLibrary.swift` (E-1.12), `StudioStage.swift`,
`StudioCapabilities.swift`, `Telegram-Mac/utils/InAppLinks.swift`, `AppActionsInstall.swift`, `Telegram-Mac/app/ApplicationContext.swift`.
UI links to `telegram.org` (FAQ `packages/SettingsUI/Sources/SettingsUI/OpenFaq.swift:18-20`, privacy
`Telegram-Mac/utils/InAppLinks.swift:2108`, ToS in Premium/Stars/Wallet `.loom` files, login screen
`packages/AuthUI/Sources/AuthUI/Loom/auth.root.loom:119`), `fragment.com`, `apps.apple.com`
(`packages/TelegramUtils/Sources/TelegramUtils/AppConstants.swift:11`) belong to the links and support areas.
