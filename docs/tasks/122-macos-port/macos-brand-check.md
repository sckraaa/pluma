# Check of `macos-brand.md` (name, links and texts)

Checked against `~/pluma-work/reference-236/macos` (telegram-macos `098396da`), the core at
`~/pluma-work/reference-236/macos-core` (Telegram-iOS `4334a025`), the iOS/Desktop patches and registries, and the
server repo `~/pluma-work/wt-121`. Nothing was built or edited. Every count below is `str.count(old)` on the real file,
taken with `python3 -I` scripts (UTF-16 `.strings` decoded first); scratch scripts are not kept.

## 1. Anchors

76 anchors of the spec were counted (all N-, T-, L-, H-, E- edits, the kept QR placeholder and the copyright lines).
73 occur exactly the stated number of times. Three have a wrong path (the text itself is right, count 1 each):

| spec | path in the spec (does not exist) | real path |
|---|---|---|
| N-12 `viewerFileName` | `packages/ChatExportUI/Sources/ChatExportUI/ExportArchive/EncryptedWebExport.swift` | `packages/ChatExportUI/Sources/ExportArchive/EncryptedWebExport.swift` |
| N-12 `namePrefix` | same | same |
| N-12 `page.title \|\| "Telegram Export"` | `packages/ChatExportUI/Sources/ChatExportUI/ExportArchive/ExportViewerPage.swift` | `packages/ChatExportUI/Sources/ExportArchive/ExportViewerPage.swift` |

(`ExportArchive` is its own target beside `ChatExportUI`, not a subfolder of it.)

Also re-counted and confirmed: T-1 `STRINGS_RENAMED` = 832 entries / 907 occurrences (13 812 entries), 827 / 901 with the
five O-5 keys kept; T-2 table (de/es/it/nl/pt-BR 15/15, ru/uk 13/13); T-3 (de 1, es 1, it 1, nl 2, pt-BR 2); C-1 encodings
(`MainMenu.strings` de/es/it UTF-16 LE with BOM, nl/pt-BR/ru/uk UTF-8); the menu keys `5kV-Vb-QxS.title` etc. exist in
the English catalog; B-1/B-3/B-7/B-8 SHA-256 values; `INFOPLIST_FILE` DocumentService ×6, MediaDecodeService ×4; the
SITE_PATHS list equals Desktop `ci/patch.py:1539-1541` and iOS `PLUMA_SITE_PATHS` (`patch.py:646-648`).

## 2. Replacements that would not compile or would break the build

**W-1 (N-7, compile error).** `packages/WalletUI/Sources/WalletUI/WalletUIEnvironment.swift` imports only `Cocoa`,
`TGUIKit`, `TelegramCore`, `Postbox`, `SwiftSignalKit`, `Localization` (lines 1-6). `appName` is a top-level
declaration of `TelegramUtils` and needs a per-file import (U-6 of the spec is answered: the import is absent; the
target does depend on `TelegramUtils`, `packages/WalletUI/Package.swift`, and `WalletSendLoomLibrary.swift` imports it
and uses `appName` at :1321). Add, before N-7:
- old `'import Localization\n'` (counted 1) new `'import Localization\nimport TelegramUtils\n'`.

**W-2 (B-7, B-8, build failure).** Both animations are pinned by SHA-256 and size in
`packages/LocalAnimations/Sources/LocalAnimations/Resources/remote_animations.json` (`PlaneLogoPlain` messageId 8,
`486cbe56…`, 2101 bytes; `login_airplane` messageId 85, `ec166687…`, 2182 bytes). The build phase "Strip Remote
Animations" (`Telegram.xcodeproj/project.pbxproj:4850-4858`) runs `tools/remote-animations/manifest.py strip`, which,
when the manifest has a channel, calls `problems()` and exits 1 with "`<name>` changed; rerun manifest.py and upload it
again" for any bundled `.tgs` whose hash differs (`manifest.py:188-216, 238-244`). Replacing either file therefore stops
the build unless the manifest is changed too. The clean fix is M-1 below (it skips that check entirely); otherwise the
patch must also rewrite the two entries' `sha256` and `size`.

## 3. Wrong or inaccurate claims

1. §2.1 "`TelegramShare/{de,es,it,nl,pt-BR}.lproj/Localizable.strings`: one key". Each file has 7 entries
   (`ShareExtension.Share`, `.Cancel`, `.Search`, `.Passcode.Placeholder`, `.Passcode.Next`, `.Unauthorized.OK`,
   `.Unauthorized.Description`); only `ShareExtension.Unauthorized.Description` names Telegram. T-3 itself is right.
2. S-3 "`own.json` (pack `macos`, 42 languages)". `pkg/langpack/own.json` has sections `android`, `ios`, `tdesktop`,
   `webk` only, and `patchkeys.json` the same four. The server work is to create a new `macos` section in both (42
   languages per key, like the others), not to add keys to an existing one.
3. O-3 "iOS keeps its Contact Support … Neither …": Desktop removes it — `clients/patches/desktop.md:1207` (7.5 rebase):
   "D-030 (в окне выхода нет «Contact Support»)". The recommendation stands and now has a precedent.
4. §2.1 line refs drift slightly (`Rebrand` is `rebrand.go:265-291`, not 263-283); harmless.
5. §5 "On macOS only these sites exist" (raw server errors) is wrong: see M-4. The spec's search looked for
   `errorDescription` and `case let .x(text)` named `serverError`; the core's `.serverProvided(...)` cases carry
   `error.errorDescription` verbatim for 406 answers (`TelegramCore/Sources/TelegramEngine/Peers/ChannelCreation.swift:43-44`,
   `State/CallSessionManager.swift:1726-1727`, `TelegramEngine/Payments/Stars.swift:1701-1702`,
   `TelegramEngine/Payments/StarGifts.swift:4329-4330`, `Peers/Communities.swift:340, 439`), and the app shows them raw
   in 15 places.

Everything else checked holds: C-2/`_NSLocalizedString` Plugins branch (`LocalizableExtension.swift:553-561`: bundled
`Plugins.*` translations win over the server pack, so T-2 is required), `ApiEnvironment.language` = `"macos"`
(`Config.swift:64-66`), `langPack: ""` in the core (`Localizations.swift:23, 57, 77`), server `pack()` fallback
(`core.go:45-55`), `whitelisted_domains` `["pluma.chat"]` and the absence of `me_url_prefix` in `app_config.json`, the
single reader of `me_url_prefix` (`AccountContext.swift:456`), `normalizeURLScheme` order (L-12: the `plm` check before
the lowercase guard is correct; `String + Substring` is the same expression upstream uses), `L.error.anError`
(`Strings+Telegram.swift:190`), `Logger.shared.log(_:_:)` (`TelegramCore/Sources/Utils/Log.swift:284`), `Error.AnError`
and `TwoStepAuth.FloodError` English values, `itunesAppLink` callers, the FAQ/support entry points 1-6, the
`//` comments in `.loom` bodies (`channel.inactive.loom:64`, `passkeys.frozenaccount.loom:37`).

## 4. Missed places (edit specs in the spec's format)

### M-1. Remote animations come from Telegram's channel `@macostgs` (also fixes W-2)

`remote_animations.json` names `"channelId": 4377936605` and `"username": "macostgs"`. With a channel set, the build
strips the 250 `remote: true` files (2 566 894 bytes: animations such as `premium_*`, `monkey_*`, the Premium `.scn`
scenes and the text-recognition model `Resources/data/ocr_nn.bin`, `manifest.py:20-34`) from the bundle, and at run time
`RemoteAnimations` resolves `@macostgs` and downloads them by message id (`RemoteAnimations.swift:168-176, 292-303,
499-523`). Pluma's server has no such channel (and could not have that channel id), so a Pluma build would lack all 250
resources. All 332 manifest files are present in the checkout (checked), and `LocalBundleResources` reads the bundle
first (`TelegramMediaResources/.../LocalBundleResources.swift:23-41`).

`packages/LocalAnimations/Sources/LocalAnimations/Resources/remote_animations.json`, each counted 1:
- old `' "channelId": 4377936605,\n'` new `' "channelId": 0,\n'`
- old `' "username": "macostgs",\n'` new `' "username": "",\n'`
- Why: `strip` then prints "manifest not filled, keeping every animation bundled" and returns before `problems()`
  (`manifest.py:236-238`), so every resource ships in the app and B-7/B-8 can replace files freely;
  `schema_problems` accepts `channelId` 0 and an empty username (`manifest.py:86-89`); `channelPeerId` becomes `nil`
  (`RemoteAnimations.swift:123-128`), `entries` stays empty, `attach` returns at once (`:292-295`), and the emoji
  ordering post (`#emojiordering`, `:340-348`) is not fetched — the bundled order applies. No Telegram username is
  resolved. Cost: about 2.5 MB more in the bundle.
- Not in any of the three 2026-12-09 specs (grep of `macostgs`, `remote_animations`, `RemoteAnimations`: none). It
  touches identity/features too; listed here because it blocks B-7/B-8.

### M-2. N-7 import — see W-1.

### M-3. Encrypted HTML export viewer still says Telegram (complements N-12)

`packages/ChatExportUI/Sources/ExportArchive/ExportViewerPage.swift`, each counted 1:
- old `'<title>Telegram Export</title>'` new `'<title>Pluma Export</title>'` (line 22)
- old `'<h1>Telegram Export</h1>'` new `'<h1>Pluma Export</h1>'` (line 126)
- old `'Enter the password Telegram showed when it was created.'` new `'Enter the password Pluma showed when it was created.'` (line 127)
- Why: the page the recipient of an encrypted export opens; N-12 renamed only the frame title at :734. Same rule as
  N-12 (Desktop D-013, English kept per D-110).
- Optional, owner's call: `packages/ChatExportUI/Sources/ChatExportUI/ChatExportManager.swift:2013`
  `'        return "Telegram_Export_" + formatter.string(from: Date())\n'` (counted 1) is the export folder name the user
  sees in Finder; Desktop keeps its export folder naming (`desktop.md:205`, `export_output_abstract.cpp` in
  `CODE_TELEGRAM`). `partialPrefix = ".Telegram Export."` is a hidden temp name: keep.
- Note: `packages/ChatExportUI/Tests/ExportArchiveTests/ExportArchiveTests.swift:302, 504, 520, 610, 764` assert
  "Telegram Export"; pluma-macos CI does not run package tests (`ci/build.sh`, `.github/workflows/macos.yml`), so no
  edit is needed unless that changes.

### M-4. Raw 406 server texts (`serverProvided`) — extend E-1 to them

Each counted 1. Files marked (+import) do not import `Localization`; add `import Localization` to them (all depend on
it through their package or the app target).

| file | old | new |
|---|---|---|
| `packages/ComposeUI/Sources/ComposeUI/ComposeActions.swift` (create group/supergroup) | `'                case let .serverProvided(error):\n                    text = error\n'` | `'                case let .serverProvided(error):\n                    text = plumaErrorText(error)\n'` |
| `packages/ComposeUI/Sources/ComposeUI/CreateChannelLoomLibrary.swift` | `'                case let .serverProvided(text):\n                    reply(nil, text, false)\n'` | `'…reply(nil, plumaErrorText(text), false)\n'` |
| `packages/CallsUI/Sources/CallsUI/CallScreenController.swift` (`callErrorText`) | `'    case let .serverProvided(text):\n        return text\n'` | `'    case let .serverProvided(text):\n        return plumaErrorText(text)\n'` |
| `packages/CommunityUI/Sources/CommunityUI/CommunityAddLoomLibrary.swift` (+import) | `'                        call.send("addChatResult", [.string("serverProvided"), .string(text)])\n'` | `….string(plumaErrorText(text))])\n` |
| `Telegram-Mac/packages-integration/hooks/StarsHooksInstall.swift` (+import) | `'        case let .serverProvided(text):\n            return .custom(text)\n'`; `'                    showGiftTransferError(window: window, info: text, analyticsContext: analyticsContext)\n'`; `'        alert(for: window, info: text, onDeinit: { presentation.end() })\n'` | `text` → `plumaErrorText(text)` in each |
| `packages/SelectColorUI/Sources/SelectColorUI/SelectColorLoomLibrary.swift` | `'                    case let .serverProvided(value): text = value\n'` | `… text = plumaErrorText(value)\n` |
| `packages/StarsUI/Sources/StarsUI/StarGiftNftLoomLibrary.swift` | `'                            case let .serverProvided(value):\n                                errorText = value\n'` | `… errorText = plumaErrorText(value)\n` |
| `packages/StarsUI/Sources/StarsUI/StarPurchaseLoomLibrary.swift` (+import) | `'                case let .serverProvided(message): fail("", message)\n'` | `… fail("", plumaErrorText(message))\n` |
| `packages/StarsUI/Sources/StarsUI/Star_AuctionBidLoomLibrary.swift` | `'        case let .serverProvided(text): return [.null, .string(text)]\n'` | `….string(plumaErrorText(text))]\n` |
| `packages/StarsUI/Sources/StarsUI/PreviewStarGiftLoomLibrary.swift` | `'                        call.send(event, [.string("serverProvided"), .string(value)])\n'` | `….string(plumaErrorText(value))])\n` |
| `packages/PaymentsUI/Sources/PaymentsUI/PaymentsCheckoutLoomLibrary.swift` (+import) | `'            case let .serverProvided(text): return [.null, .string(text)]\n'` | `….string(plumaErrorText(text))]\n` |
| `Telegram-Mac/packages-integration/bridges/WalletUIIntegration.swift` | `'    case let .serverProvided(text): return text\n'` | `'    case let .serverProvided(text): return plumaErrorText(text)\n'` |

- Why: Desktop D-113 wraps every place that shows a server code (131 in 58 files), including payments, gifts, group
  creation and calls. `plumaErrorText` returns non-code text unchanged, so a real human-readable 406 text still shows.
  Today Pluma's server answers 406 rarely (grep of `406` in `app/`: comments and one `scheduled.go:980` case), so these
  are defensive; group/channel creation and calls are the reachable ones. With M-4, E-1's verify becomes "used 1 + 16
  times" and D-5 ("no new keys, only passport paths") must be reworded.
- Exclude `StarsHooksInstall.swift:92` (`.serverProvided(text: L.wallet.settingsControllerWalletChangedInfo)`: already a
  string key) and `LocalAgent` (scripting).

### M-5. Loom actions `navigate.faq` / `navigate.support` stay callable (complements H-1..H-5)

After H-1..H-5 the two actions in `Telegram-Mac/packages-integration/hooks/LoomUIInstall.swift:412-424` remain exposed to
Loom screens, plugins and the scripting surface (`LoomTelegram/.../TelegramLibraries.swift:317-318` documents them as
user-access actions) and to Passport's "More Info". Desktop removed every opener (`HELP_OPENERS_KEPT`, D-030). Proposed,
counted 1 each:
- old `'    libraries.implementAction("navigate.faq") { _, call in\n        guard let context = account(call) else { return }\n        openFaq(context: context)\n    }\n'`
  new `'    // pluma: no Telegram FAQ (help.getSupport and telegram.org/faq are Telegram\'s).\n    libraries.implementAction("navigate.faq") { _, _ in }\n'`
- `navigate.support`: replace the body from `'    libraries.implementAction("navigate.support") { _, call in\n        guard let context = account(call) else { return }\n        _ = showModalProgress(signal: context.engine.peers.supportPeerId(), for: context.window).start(next: { peerId in\n'`
  through its closing `'    }\n'` (implement with `replace_lines`, must contain `supportPeerId()`) by
  `'    libraries.implementAction("navigate.support") { _, _ in }\n'`.
- Keeping the names registered avoids "unknown action" in existing screens (passport, plugins). Owner may prefer the
  spec's narrower approach; then list these two as kept in verify.

### M-6. `plm` in documents' link filter (complements L-12)

`packages/DocumentXPC/Sources/DocumentXPC/DocumentSanitizedText.swift`, counted 1:
- old `'              ["http", "https", "tg"].contains(scheme) else { return nil }\n        if scheme != "tg", url.host?.isEmpty != false { return nil }\n'`
- new `'              ["http", "https", "plm", "tg"].contains(scheme) else { return nil }\n        if scheme != "tg", scheme != "plm", url.host?.isEmpty != false { return nil }\n'`
- Why: links inside opened documents keep `tg://` but drop `plm://`; same reason as the ObjcUtils/TextRecognizing edits.
  Low priority.

### M-7. Plugin notices name Telegram (only if Loom plugins stay, identity Q5)

`packages/LoomPlugins/Sources/LoomPlugins/PluginRegistry.swift:98-100`, each counted 1, user-visible English notices
("Telegram crashed while this plugin was running…", "Turned off: Telegram crashed twice…", "Disabled after Telegram
stopped…"); also `Telegram-Mac/packages-integration/hooks/LoomPluginsInstall.swift:81, 86, 100, 303`. If plugins stay,
they need string keys (I-136 rule) with Pluma's name; if plugins are dropped, nothing.

### M-8. English literals of the chat export (complements §2.4)

User-visible through `showModalText` (`ChatExportController.swift:180-181`) and the progress screen
(`export.account.progress.loom:74, 98`): `ChatExportManager.swift` `"Could not create export folder"` (×3, :266, :273,
:1342), `"Could not load message history"` (×2), `"Could not write export files: \(error.localizedDescription)"` (×3),
`"Message history pagination did not advance"`, `chatExportUnverifiedText = "Could not check this chat"` (:96), and
`ChatMessageMenuItems.swift:1667` `"Copied"`. Upstream key `ChatExport.Failed` ("Export failed") exists. Same class as
iOS I-136; the spec's grep missed `emit(.failed("…"))`. Owner/scope decision whether to key them now.

### M-9. Other uses of the replaced images

- `login_airplane` is also the logo state of the invite-link QR screen:
  `packages/InviteLinksUI/Sources/InviteLinksUI/Loom/invite.qr.loom:13` `state logo = "lottie:login_airplane"` (counted 1).
  B-8/A-1's replacement covers it; add it to V-7.
- `Icon_loginQRCap` is also requested by the share extension (`TelegramShare/ShareThemeImages.swift:298`,
  `shareThemeFallbackImage`), which has no such set in its catalog: nothing to copy for C-4.

## 5. Owner decisions and server work added by this check

- M-1: bundle all remote animations (recommended) vs a Pluma channel with its own id and re-uploaded files.
- M-3: rename the export folder `Telegram_Export_…`?
- M-5: neutralise the Loom FAQ/support actions or keep them reachable from plugins/passport.
- M-8: key the chat export's English error texts now or later.
- S-3 corrected: create `macos` sections in `own.json` and `patchkeys.json`.

## 6. Not verified

Nothing compiled. M-4's `+import` files were checked for their `import` lines only, not for name clashes. M-1's run-time
effect (all animations from the bundle, no emoji-order update) is read from code, not run. Whether Pluma's server ever
returns 406 on the M-4 paths was checked only by grep.
