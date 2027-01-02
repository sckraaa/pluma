# Pluma patch of the native macOS app: colours and calls (design spec)

Area: the palette "graphite and sage", default wallpaper, people's identity colours, verified badge, Premium gradient, Telegram's blue outside the themes, call screens (variant A "sage"), call quality from the server (app side), end-to-end group calls (app side, engine choice, PlumaE2EStatus), RTMP and stream removal, screen sharing, completeness of the core patch's tgcalls edits for the macOS call paths.

Sources read (all paths relative to the macOS checkout `~/pluma-work/reference-236/macos` at 098396da unless prefixed):

- `core:` = `~/pluma-work/reference-236/macos-core` (Telegram-iOS 4334a025 sparse; in the build tree it is `submodules/telegram-ios/`).
- `tgcalls:` = `~/pluma-work/reference-236/macos-tgcalls` (b676377; in the build tree it is `submodules/tgcalls/`).
- iOS patch `~/pluma-work/wt-pluma-ios-236/ci/patch.py` (sections `palette "graphite and sage"` 3527, `people's identity colours` 4557, `the verified badge` 4762, `call quality from the server` 5659, `group calls end to end` 6123, `call colours` 7559, `Telegram's colours outside the themes and the call screens` 7715, `Premium's gradient` 8045; core mode `CORE_DIRS`/`CoreTree` 1398-1436, `patch_core` 1748-1763).
- Desktop patch `~/pluma-work/wt-pluma-desktop-236/ci/patch.py` and `brand/palette-day.txt`, `brand/palette-night.txt`.
- Owner decision on call backgrounds: memory note `project-call-background.md` (variant A, 2026-11-12) and iOS `call colours` (buttons keep red/green, 2026-11-13).

Every count below was taken with Python `str.count` on the real file (scripts kept in the session scratchpad, not in any repository); "count in block" means the count inside the named palette literal only.

## 0. Findings that change the plan

1. **The core patch breaks the build of `TelegramCallsCore` unless the app cooperates.** iOS `group_call_edits()` adds three requirements to `public protocol ConferenceCallE2EContextState` (core `submodules/TelegramCore/Sources/State/ConferenceCallE2EContext.swift:4-19`; iOS patch.py 7262-7269: `plumaTakeStatus()`, `plumaHeight()`, `plumaDecryptionStalled(window:)`). The macOS app has its own conformer, `private final class ConferenceCallE2EContextStateImpl` in `packages/TelegramCallsCore/Sources/TelegramCallsCore/PresentationGroupCall.swift:69-121`, which the core patch does not touch (it is not under `CORE_DIRS`). Edit J3 below is mandatory, not optional.
2. **Three core edits of task 094 are dead on macOS.** The macOS build never compiles `core:submodules/TgVoipWebrtc` (no `Package.swift` or `project.pbxproj` refers to it; `packages/TelegramCallsCore/Package.swift:38` and `core:submodules/TelegramVoip/Package.swift` take `TgVoipWebrtc` from `../../submodules/tgcalls`), and `core:submodules/TelegramVoip/Package.swift` excludes `GroupCallContext.swift` and `OngoingCallContext.swift` and compiles `Sources/macOS/GroupCallContext.swift` instead. So iOS edits on `GROUP_CALL_CONTEXT` (`TelegramVoip/Sources/GroupCallContext.swift`), `CALL_CONTEXT_HEADER` and `CALL_CONTEXT` (`TgVoipWebrtc/PublicHeaders|Sources/OngoingCallThreadLocalContext.*`) apply cleanly but change nothing that runs. The macOS twins are `core:submodules/TelegramVoip/Sources/macOS/GroupCallContext.swift` and `tgcalls:macos/PublicHeaders/TgVoipWebrtc/OngoingCallThreadLocalContext.h`, `tgcalls:macos/Sources/OngoingCallThreadLocalContext.mm`: edits J7-J9. Without them the PlumaE2EStatus report never reaches the SFU from a Mac.
3. **macOS upstream ignores a failure of the end-to-end state.** iOS upstream leaves the call (iOS patch `_FAILED_OLD`, 6376-6383) and the iOS patch turns that into a rejoin. The macOS `PresentationGroupCallImpl` never subscribes to `GroupCallParticipantsContext.isFailedEvent` (core `GroupCalls.swift:1775-1777, 1988-1998`; no `isFailed` in `PresentationGroupCall.swift`), so the self-healing rule of ADR 0060 §5 needs a new subscription (J6), not a changed one.
4. **macOS picks the reference group-call engine by default.** `GroupCallEngineSelection.resolve` returns `usesReferenceEngine: !appConfigCustomEngine` (`packages/TelegramCallsCore/Sources/TelegramCallsCore/GroupCallEngineSelection.swift:8-13`), i.e. the reference engine unless the server sends `ios_calls_group_custom_impl`. The engine Pluma's SFU was built on is the custom one: J5 forces it, as iOS `GROUP_CALL_ENGINE` does.
5. **Every themed colour of the app comes from one file.** The Loom UI has no theme of its own: `LoomTheme.telegram(_:)` maps every token from `ColorPalette` (`Telegram-Mac/packages-integration/hooks/LoomUIContextExtensions.swift:99-125`), the group call screens take `darkAppearance()`, which is `nightAccentPalette` in a light theme (`packages/StoriesUI/Sources/StoriesUI/StoryViewerLoomLibrary.swift:48-56`, used by `GroupCallTheme`, `packages/TelegramCallsCore/Sources/TelegramCallsCore/GroupCallAppearance.swift:49-80`). So the palette edits (group A) recolour Loom screens and group calls too. Hex literals inside `.loom` screens and a few Swift files are what is left (groups F, G, H).
6. **Loom screens are compiled from the edited sources** (`packages/LoomTelegram/Plugins/LoomScreensPlugin/plugin.swift`: every file of a target's `Loom/` folder is an input of `loom-screens`), so editing a `.loom` file is an ordinary source edit. But signed Loom overrides from the update channel replace bundled screens (`LoomUIEnvironment(overrides: loomScreenOverrides, signer:, requireSignatures:, overrideTrust:)`, `LoomUIInstall.swift:635-643`). The edits of `.loom` files below hold only if the Loom update channel is switched off or redirected (another area of the port; listed under decisions).

## 1. Conventions for `ci/patch.py` of pluma-macos

The current `ci/patch.py` has `Tree.replace(rel, old, new, count)`. The spec needs two more helpers, in the style of the iOS patch:

- `replace_in_block(rel, head, tail, edits)`: finds `head` exactly once, the first `tail` after it, and applies `(old, new, count)` edits only inside that span, each count checked inside the span (iOS `PALETTE_LINE_EDITS`, `replace_block`). Used for the four palette literals, whose field names repeat across palettes.
- `recolor(rel, mapping, expected)`: replaces every literal of a colour that is in `mapping` (hex, case kept) and checks the per-colour counts, as iOS `patch_premium_colors` (8186-8208). Used for the Premium perk lists.

Paths: app files are relative to the macOS checkout; core files are `submodules/telegram-ios/...`; tgcalls files are `submodules/tgcalls/...` (the app's own tgcalls submodule). Symlinks: `packages/TelegramTheme/Sources/TelegramThemeShare/*.swift` are symlinks to `../TelegramTheme/*.swift`; edit the target once (Python `Path.read_text`/`write_bytes` follow the link; do not edit both names).

Comments in replacements follow the project rule: `// pluma: <why> (task NNN)`, English, no other attribution.

## 2. Group A: the palette "graphite and sage"

Mirrors iOS `palette "graphite and sage"` (PALETTE_EDITS 3570-3762, PALETTE_LINE_EDITS 3764-3790) and Desktop `brand/palette-day.txt` / `palette-night.txt` (task 017 of the server: accent #5B7A5E light / #9DBB9F dark, links #4F6E52 / #B2CEB4, incoming #F1F2F0 / #232623, outgoing #E3EAE2→#D5E1D4 / #2C3A2D, outgoing text #1F2E20 / #E8ECE8, outgoing time and checks #5B7A5E / #B2CEB4, background #FFFFFF / #131513).

Where the app defines it (all read):

- `packages/ColorPalette/Sources/ColorPalette/ColorPalette.swift`: `whitePalette` (Day, 1980), `nightAccentPalette` (Tinted night, 2128), `dayClassicPalette` (Day Classic, 2263), `darkPalette` (Night, 2399), `monochromePalette`/`monochromeDarkPalette` (2578, 2707), `systemPalette` (3013, the macOS system accent through `MojavePalette`).
- Fresh install: `ThemePaletteSettings.defaultTheme` = `dayClassicPalette`, default dark `nightAccent`, wallpaper `.builtin` (`packages/ThemeSettings/Sources/ThemeSettings/ThemeSettings.swift:1203-1207`; `AutoNightThemePreferences.swift:49`).
- Choosing an accent: `withUpdatedAccentColor` keeps the bare palette when `color.accent == clearPalette.basicAccent && color.messages?.isEmpty != false` (ThemeSettings.swift:1110-1112), else `withAccentColor` derives the rest (ColorPalette.swift:1620-1700; for a `tinted` palette it re-tints backgrounds by the accent's hue, 1644-1656). So in each patched palette `accentList[0]` must equal `basicAccent` and, for Day Classic, carry no message colours: picking the first swatch then gives exactly the palette below.
- Text on the accent: `underSelectedColor` = `onFillColor(accent)` (869-874, 897-903), white or black by APCA contrast. On #5B7A5E that is white; on #9DBB9F it is black (edit A5 makes it the palette's #131513).
- Loom tokens: `LoomUIContextExtensions.swift:99-125` (`accent`, `accentText`=`underSelectedColor`, `link`, `blue`=`accent`, `premiumAccent`=`premiumGradient[1]`…). No palette of its own; the design table in `packages/LoomTelegram/Sources/LoomTelegram/Resources/design.md:204-222` is documentation (#2481cc/#2ea6ff), not code.

Scope decision (mirrors iOS: the two default themes fully, the other built-in accents of Telegram stay selectable): Day Classic and Tinted night are recoloured field by field (A1, A2); Day and Night get the accent family and identity colours only (A3, A4); monochrome palettes have no blue and stay; `systemPalette` follows the macOS system accent by design and stays (decision D4).

Header comment to insert once before `public let whitePalette` (count of `\npublic let whitePalette = ColorPalette(`: 1):
`// pluma: the palette "graphite and sage" of task 017 in the built-in themes; Day Classic and the tinted night (the defaults) in full, Day and Night by their accent.`

#### A1. Day Classic (`dayClassicPalette`, the default light palette)

Block: from `\npublic let dayClassicPalette = ColorPalette(` to the first `\n)\n` after it (head counted: 1).

| # | upstream text (in the block) | replacement | count in block |
|---|---|---|---|
| 1 | `accentList: [PaletteAccentColor(NSColor(0x2481cc), [NSColor(0xdcf8c6), NSColor(0xdcf8c6)]),` | `accentList: [PaletteAccentColor(NSColor(0x5b7a5e)),` | 1 |
| 2 | `basicAccent: NSColor(0x2481cc)` | `basicAccent: NSColor(0x5b7a5e)` | 1 |
| 3 | `link: NSColor(0x2481cc)` | `link: NSColor(0x4f6e52)` | 1 |
| 4 | `accent: NSColor(0x2481cc)` | `accent: NSColor(0x5b7a5e)` | 1 |
| 5 | `accentSelect: NSColor(0x4c91c7)` | `accentSelect: NSColor(0x5b7a5e)` | 1 |
| 6 | `accentIcon: NSColor(0x2481cc)` | `accentIcon: NSColor(0x5b7a5e)` | 1 |
| 7 | `badge: NSColor(0x4ba3e2)` | `badge: NSColor(0x5b7a5e)` | 1 |
| 8 | `selectTextBubble_incoming: NSColor(0xCCDDEA)` | `selectTextBubble_incoming: NSColor(0xd5e1d4)` | 1 |
| 9 | `selectTextBubble_outgoing: NSColor(0xCCDDEA)` | `selectTextBubble_outgoing: NSColor(0xc5d4c4)` | 1 |
| 10 | `bubbleBackground_incoming: NSColor(0xffffff)` | `bubbleBackground_incoming: NSColor(0xf1f2f0)` | 1 |
| 11 | `bubbleBackground_outgoing: [NSColor(0xEEFFDE)],` | `bubbleBackground_outgoing: [NSColor(0xe3eae2), NSColor(0xd5e1d4)],` | 1 |
| 12 | `bubbleBorder_incoming: NSColor(0x86A9C9,0.5)` | `bubbleBorder_incoming: NSColor(0x9aa29a,0.5)` | 1 |
| 13 | `bubbleBorder_outgoing: NSColor(0x86A9C9,0.5)` | `bubbleBorder_outgoing: NSColor(0x9aa29a,0.5)` | 1 |
| 14 | `grayTextBubble_outgoing: NSColor(0x008c09,0.8)` | `grayTextBubble_outgoing: NSColor(0x5b7a5e)` | 1 |
| 15 | `grayIconBubble_outgoing: NSColor(0x008c09,0.8)` | `grayIconBubble_outgoing: NSColor(0x5b7a5e)` | 1 |
| 16 | `accentIconBubble_outgoing: NSColor(0x008c09,0.8)` | `accentIconBubble_outgoing: NSColor(0x5b7a5e)` | 1 |
| 17 | `linkBubble_incoming: NSColor(0x2481cc)` | `linkBubble_incoming: NSColor(0x4f6e52)` | 1 |
| 18 | `linkBubble_outgoing: NSColor(0x004bad)` | `linkBubble_outgoing: NSColor(0x4f6e52)` | 1 |
| 19 | `textBubble_outgoing: NSColor(0x000000)` | `textBubble_outgoing: NSColor(0x1f2e20)` | 1 |
| 20 | `selectMessageBubble: NSColor(0xEDF4F9)` | `selectMessageBubble: NSColor(0xe3eae2)` | 1 |
| 21 | `fileActivityBackground: NSColor(0x4ba3e2)` | `fileActivityBackground: NSColor(0x5b7a5e)` | 1 |
| 22 | `fileActivityBackgroundBubble_incoming: NSColor(0x3ca7fe)` | `fileActivityBackgroundBubble_incoming: NSColor(0x5b7a5e)` | 1 |
| 23 | `fileActivityBackgroundBubble_outgoing: NSColor(0x00a700)` | `fileActivityBackgroundBubble_outgoing: NSColor(0x5b7a5e)` | 1 |
| 24 | `waveformForeground: NSColor(0x4ba3e2)` | `waveformForeground: NSColor(0x5b7a5e)` | 1 |
| 25 | `waveformBackgroundBubble_incoming: NSColor(0x3ca7fe,0.6)` | `waveformBackgroundBubble_incoming: NSColor(0xb5c7b4)` | 1 |
| 26 | `waveformBackgroundBubble_outgoing: NSColor(0x00a700,0.6)` | `waveformBackgroundBubble_outgoing: NSColor(0xb5c7b4)` | 1 |
| 27 | `waveformForegroundBubble_incoming: NSColor(0x3ca7fe)` | `waveformForegroundBubble_incoming: NSColor(0x5b7a5e)` | 1 |
| 28 | `waveformForegroundBubble_outgoing: NSColor(0x00a700)` | `waveformForegroundBubble_outgoing: NSColor(0x5b7a5e)` | 1 |
| 29 | `webPreviewActivity: NSColor(0x2481cc)` | `webPreviewActivity: NSColor(0x5b7a5e)` | 1 |
| 30 | `webPreviewActivityBubble_incoming: NSColor(0x2481cc)` | `webPreviewActivityBubble_incoming: NSColor(0x5b7a5e)` | 1 |
| 31 | `webPreviewActivityBubble_outgoing: NSColor(0x00a700)` | `webPreviewActivityBubble_outgoing: NSColor(0x5b7a5e)` | 1 |
| 32 | `chatReplyTitle: NSColor(0x2481cc)` | `chatReplyTitle: NSColor(0x4f6e52)` | 1 |
| 33 | `chatReplyTitleBubble_incoming: NSColor(0x2481cc)` | `chatReplyTitleBubble_incoming: NSColor(0x4f6e52)` | 1 |
| 34 | `chatReplyTitleBubble_outgoing: NSColor(0x00a700)` | `chatReplyTitleBubble_outgoing: NSColor(0x4f6e52)` | 1 |
| 35 | `chatReplyTextDisabledBubble_outgoing: NSColor(0x008c09,0.8)` | `chatReplyTextDisabledBubble_outgoing: NSColor(0x5b7a5e)` | 1 |
| 36 | `groupPeerNameCyan: NSColor(0x00c1a6)` | `groupPeerNameCyan: NSColor(0x1f8a80)` | 1 |
| 37 | `groupPeerNameLightBlue: NSColor(0x3ca5ec)` | `groupPeerNameLightBlue: NSColor(0x4f6e52)` | 1 |
| 38 | `groupPeerNameBlue: NSColor(0x3d72ed)` | `groupPeerNameBlue: NSColor(0x3f5e42)` | 1 |
| 39 | `peerAvatarCyanTop: NSColor(0x53edd6)` | `peerAvatarCyanTop: NSColor(0x5bcbc4)` | 1 |
| 40 | `peerAvatarCyanBottom: NSColor(0x28c9b7)` | `peerAvatarCyanBottom: NSColor(0x2c9c98)` | 1 |
| 41 | `peerAvatarBlueTop: NSColor(0x72d5fd)` | `peerAvatarBlueTop: NSColor(0x7fa082)` | 1 |
| 42 | `peerAvatarBlueBottom: NSColor(0x2a9ef1)` | `peerAvatarBlueBottom: NSColor(0x5b7a5e)` | 1 |
| 43 | `bubbleBackgroundHighlight_incoming: NSColor(0xd9f4ff)` | `bubbleBackgroundHighlight_incoming: NSColor(0xe3eae2)` | 1 |
| 44 | `bubbleBackgroundHighlight_outgoing: NSColor(0xc8ffa6)` | `bubbleBackgroundHighlight_outgoing: NSColor(0xc5d4c4)` | 1 |
| 45 | `revealAction_neutral1_background: NSColor(0x4892f2)` | `revealAction_neutral1_background: NSColor(0x6f8f72)` | 1 |
| 46 | `revealAction_accent_background: NSColor(0x2481cc)` | `revealAction_accent_background: NSColor(0x5b7a5e)` | 1 |
| 47 | `focusAnimationColor: NSColor(0x68A8E2)` | `focusAnimationColor: NSColor(0x9dbb9f)` | 1 |
| 48 | `premium: NSColor(0x6B93FF)` | `premium: NSColor(0x6f8f72)` | 1 |

#### A2. Tinted night (`nightAccentPalette`, the default dark palette)

Block: from `\npublic let nightAccentPalette = ColorPalette(` to the first `\n)\n` after it (head counted: 1).

| # | upstream text (in the block) | replacement | count in block |
|---|---|---|---|
| 1 | `accentList: [PaletteAccentColor(NSColor(0x2ea6ff)),` | `accentList: [PaletteAccentColor(NSColor(0x9dbb9f)),` | 1 |
| 2 | `basicAccent: NSColor(0x2ea6ff)` | `basicAccent: NSColor(0x9dbb9f)` | 1 |
| 3 | `background: NSColor(0x18222d)` | `background: NSColor(0x131513)` | 1 |
| 4 | `text: NSColor(0xffffff)` | `text: NSColor(0xe8ece8)` | 1 |
| 5 | `grayText: NSColor(0xb1c3d5)` | `grayText: NSColor(0x9aa29a)` | 1 |
| 6 | `link: NSColor(0x62bcf9)` | `link: NSColor(0xb2ceb4)` | 1 |
| 7 | `accent: NSColor(0x2ea6ff)` | `accent: NSColor(0x9dbb9f)` | 1 |
| 8 | `grayTransparent: NSColor(0x2f313d, 0.5)` | `grayTransparent: NSColor(0x2f322f, 0.5)` | 1 |
| 9 | `grayUI: NSColor(0x18222d)` | `grayUI: NSColor(0x131513)` | 1 |
| 10 | `darkGrayText: NSColor(0xb1c3d5)` | `darkGrayText: NSColor(0x9aa29a)` | 1 |
| 11 | `accentSelect: NSColor(0x3B6BA5)` | `accentSelect: NSColor(0x7fa082)` | 1 |
| 12 | `selectText: NSColor(0x3D6EA3)` | `selectText: NSColor(0x3d5240)` | 1 |
| 13 | `border: NSColor(0x213040)` | `border: NSColor(0x222622)` | 1 |
| 14 | `grayBackground: NSColor(0x213040)` | `grayBackground: NSColor(0x252925)` | 1 |
| 15 | `grayForeground: NSColor(0x213040)` | `grayForeground: NSColor(0x252925)` | 1 |
| 16 | `grayIcon: NSColor(0xb1c3d5)` | `grayIcon: NSColor(0x9aa29a)` | 1 |
| 17 | `accentIcon: NSColor(0x2ea6ff)` | `accentIcon: NSColor(0x9dbb9f)` | 1 |
| 18 | `badgeMuted: NSColor(0xb1c3d5)` | `badgeMuted: NSColor(0x7c847c)` | 1 |
| 19 | `badge: NSColor(0x2ea6ff)` | `badge: NSColor(0x9dbb9f)` | 1 |
| 20 | `selectMessage: NSColor(0x0F161E)` | `selectMessage: NSColor(0x0f110f)` | 1 |
| 21 | `monospacedPre: NSColor(0x2ea6ff)` | `monospacedPre: NSColor(0xb2ceb4)` | 1 |
| 22 | `monospacedCode: NSColor(0x2ea6ff)` | `monospacedCode: NSColor(0xb2ceb4)` | 1 |
| 23 | `monospacedPreBubble_incoming: NSColor(0xffffff)` | `monospacedPreBubble_incoming: NSColor(0xe8ece8)` | 1 |
| 24 | `monospacedPreBubble_outgoing: NSColor(0xffffff)` | `monospacedPreBubble_outgoing: NSColor(0xe8ece8)` | 1 |
| 25 | `monospacedCodeBubble_incoming: NSColor(0xffffff)` | `monospacedCodeBubble_incoming: NSColor(0xe8ece8)` | 1 |
| 26 | `monospacedCodeBubble_outgoing: NSColor(0xffffff)` | `monospacedCodeBubble_outgoing: NSColor(0xe8ece8)` | 1 |
| 27 | `selectTextBubble_incoming: NSColor(0x3e6b9b)` | `selectTextBubble_incoming: NSColor(0x3d5240)` | 1 |
| 28 | `selectTextBubble_outgoing: NSColor(0x375D8A)` | `selectTextBubble_outgoing: NSColor(0x3d5240)` | 1 |
| 29 | `bubbleBackground_incoming: NSColor(0x1E2C3B)` | `bubbleBackground_incoming: NSColor(0x232623)` | 1 |
| 30 | `bubbleBackground_outgoing: [NSColor(0x416EAD), NSColor(0x3864A0)],` | `bubbleBackground_outgoing: [NSColor(0x2c3a2d)],` | 1 |
| 31 | `bubbleBorder_incoming: NSColor(0x293848)` | `bubbleBorder_incoming: NSColor(0x2d312d)` | 1 |
| 32 | `bubbleBorder_outgoing: NSColor(0x3B6BA5)` | `bubbleBorder_outgoing: NSColor(0x36473a)` | 1 |
| 33 | `grayTextBubble_incoming: NSColor(0xb1c3d5)` | `grayTextBubble_incoming: NSColor(0x9aa29a)` | 1 |
| 34 | `grayTextBubble_outgoing: NSColor(0xEFFAFF, 0.8)` | `grayTextBubble_outgoing: NSColor(0xb2ceb4)` | 1 |
| 35 | `grayIconBubble_incoming: NSColor(0xb1c3d5)` | `grayIconBubble_incoming: NSColor(0x9aa29a)` | 1 |
| 36 | `grayIconBubble_outgoing: NSColor(0xb1c3d5)` | `grayIconBubble_outgoing: NSColor(0xb2ceb4)` | 1 |
| 37 | `accentIconBubble_incoming: NSColor(0xb1c3d5)` | `accentIconBubble_incoming: NSColor(0x9aa29a)` | 1 |
| 38 | `accentIconBubble_outgoing: NSColor(0xEFFAFF, 0.8)` | `accentIconBubble_outgoing: NSColor(0xb2ceb4)` | 1 |
| 39 | `linkBubble_incoming: NSColor(0x62bcf9)` | `linkBubble_incoming: NSColor(0xb2ceb4)` | 1 |
| 40 | `linkBubble_outgoing: NSColor(0xffffff)` | `linkBubble_outgoing: NSColor(0xb2ceb4)` | 1 |
| 41 | `textBubble_incoming: NSColor(0xffffff)` | `textBubble_incoming: NSColor(0xe8ece8)` | 1 |
| 42 | `textBubble_outgoing: NSColor(0xffffff)` | `textBubble_outgoing: NSColor(0xe8ece8)` | 1 |
| 43 | `selectMessageBubble: NSColor(0x1E2C3B)` | `selectMessageBubble: NSColor(0x232623)` | 1 |
| 44 | `fileActivityBackground: NSColor(0x2ea6ff, 0.8)` | `fileActivityBackground: NSColor(0x9dbb9f, 0.8)` | 1 |
| 45 | `fileActivityForeground: NSColor(0xffffff)` | `fileActivityForeground: NSColor(0x131513)` | 1 |
| 46 | `fileActivityBackgroundBubble_incoming: NSColor(0xb1c3d5)` | `fileActivityBackgroundBubble_incoming: NSColor(0x9dbb9f)` | 1 |
| 47 | `fileActivityBackgroundBubble_outgoing: NSColor(0xffffff)` | `fileActivityBackgroundBubble_outgoing: NSColor(0xb2ceb4)` | 1 |
| 48 | `fileActivityForegroundBubble_incoming: NSColor(0x1E2C3B)` | `fileActivityForegroundBubble_incoming: NSColor(0x232623)` | 1 |
| 49 | `fileActivityForegroundBubble_outgoing: NSColor(0x3B6BA5)` | `fileActivityForegroundBubble_outgoing: NSColor(0x2c3a2d)` | 1 |
| 50 | `waveformBackground: NSColor(0xb1c3d5, 0.7)` | `waveformBackground: NSColor(0x9aa29a, 0.7)` | 1 |
| 51 | `waveformForeground: NSColor(0x2ea6ff, 0.8)` | `waveformForeground: NSColor(0x9dbb9f, 0.8)` | 1 |
| 52 | `waveformBackgroundBubble_incoming: NSColor(0xb1c3d5)` | `waveformBackgroundBubble_incoming: NSColor(0x3d453d)` | 1 |
| 53 | `waveformBackgroundBubble_outgoing: NSColor(0xb1c3d5)` | `waveformBackgroundBubble_outgoing: NSColor(0x5c735e)` | 1 |
| 54 | `waveformForegroundBubble_incoming: NSColor(0xffffff)` | `waveformForegroundBubble_incoming: NSColor(0x9dbb9f)` | 1 |
| 55 | `waveformForegroundBubble_outgoing: NSColor(0xffffff)` | `waveformForegroundBubble_outgoing: NSColor(0xb2ceb4)` | 1 |
| 56 | `webPreviewActivity: NSColor(0x62bcf9)` | `webPreviewActivity: NSColor(0xb2ceb4)` | 1 |
| 57 | `webPreviewActivityBubble_incoming: NSColor(0xffffff)` | `webPreviewActivityBubble_incoming: NSColor(0x9dbb9f)` | 1 |
| 58 | `webPreviewActivityBubble_outgoing: NSColor(0xffffff)` | `webPreviewActivityBubble_outgoing: NSColor(0xb2ceb4)` | 1 |
| 59 | `chatReplyTitle: NSColor(0x62bcf9)` | `chatReplyTitle: NSColor(0xb2ceb4)` | 1 |
| 60 | `chatReplyTextEnabled: NSColor(0xffffff)` | `chatReplyTextEnabled: NSColor(0xe8ece8)` | 1 |
| 61 | `chatReplyTextDisabled: NSColor(0xb1c3d5)` | `chatReplyTextDisabled: NSColor(0x9aa29a)` | 1 |
| 62 | `chatReplyTitleBubble_incoming: NSColor(0xffffff)` | `chatReplyTitleBubble_incoming: NSColor(0x9dbb9f)` | 1 |
| 63 | `chatReplyTitleBubble_outgoing: NSColor(0xffffff)` | `chatReplyTitleBubble_outgoing: NSColor(0xb2ceb4)` | 1 |
| 64 | `chatReplyTextEnabledBubble_incoming: NSColor(0xffffff)` | `chatReplyTextEnabledBubble_incoming: NSColor(0xe8ece8)` | 1 |
| 65 | `chatReplyTextEnabledBubble_outgoing: NSColor(0xffffff)` | `chatReplyTextEnabledBubble_outgoing: NSColor(0xe8ece8)` | 1 |
| 66 | `chatReplyTextDisabledBubble_incoming: NSColor(0xb1c3d5)` | `chatReplyTextDisabledBubble_incoming: NSColor(0x9aa29a)` | 1 |
| 67 | `chatReplyTextDisabledBubble_outgoing: NSColor(0xb1c3d5)` | `chatReplyTextDisabledBubble_outgoing: NSColor(0x9aa29a)` | 1 |
| 68 | `groupPeerNameCyan: NSColor(0x45e8d1)` | `groupPeerNameCyan: NSColor(0x53ccc6)` | 1 |
| 69 | `groupPeerNameLightBlue: NSColor(0x7ac9ff)` | `groupPeerNameLightBlue: NSColor(0x9dbb9f)` | 1 |
| 70 | `groupPeerNameBlue: NSColor(0x7aa2ff)` | `groupPeerNameBlue: NSColor(0xb2ceb4)` | 1 |
| 71 | `peerAvatarCyanTop: NSColor(0x8bffee)` | `peerAvatarCyanTop: NSColor(0x5bcbc4)` | 1 |
| 72 | `peerAvatarCyanBottom: NSColor(0x6af1e2)` | `peerAvatarCyanBottom: NSColor(0x2c9c98)` | 1 |
| 73 | `peerAvatarBlueTop: NSColor(0x9de3ff)` | `peerAvatarBlueTop: NSColor(0x7fa082)` | 1 |
| 74 | `peerAvatarBlueBottom: NSColor(0x6cc2ff)` | `peerAvatarBlueBottom: NSColor(0x5b7a5e)` | 1 |
| 75 | `bubbleBackgroundHighlight_incoming: NSColor(0x283848)` | `bubbleBackgroundHighlight_incoming: NSColor(0x2b302b)` | 1 |
| 76 | `bubbleBackgroundHighlight_outgoing: NSColor(0x5280AA)` | `bubbleBackgroundHighlight_outgoing: NSColor(0x36473a)` | 1 |
| 77 | `chatDateActive: NSColor(0x18222d)` | `chatDateActive: NSColor(0x131513)` | 1 |
| 78 | `chatDateText: NSColor(0xb1c3d5)` | `chatDateText: NSColor(0x9aa29a)` | 1 |
| 79 | `revealAction_neutral1_background: NSColor(0x007cd6)` | `revealAction_neutral1_background: NSColor(0x4f6e52)` | 1 |
| 80 | `revealAction_accent_background: NSColor(0x007cd6)` | `revealAction_accent_background: NSColor(0x4f6e52)` | 1 |
| 81 | `revealAction_inactive_background: NSColor(0x26384c)` | `revealAction_inactive_background: NSColor(0x2f342f)` | 1 |
| 82 | `chatBackground: NSColor(0x18222d)` | `chatBackground: NSColor(0x131513)` | 1 |
| 83 | `listBackground: NSColor(0x101820)` | `listBackground: NSColor(0x0f110f)` | 1 |
| 84 | `listGrayText: NSColor(0xb1c3d5)` | `listGrayText: NSColor(0x9aa29a)` | 1 |
| 85 | `grayHighlight: NSColor(0x18222d).darker(amount: 0.08),` | `grayHighlight: NSColor(0x131513).darker(amount: 0.08),` | 1 |
| 86 | `focusAnimationColor: NSColor(0x68A8E2)` | `focusAnimationColor: NSColor(0x9dbb9f)` | 1 |
| 87 | `premium: NSColor(0x6B93FF)` | `premium: NSColor(0x6f8f72)` | 1 |

#### A3. Day (`whitePalette`)

Block: from `\npublic let whitePalette = ColorPalette(` to the first `\n)\n` after it (head counted: 1).

| # | upstream text (in the block) | replacement | count in block |
|---|---|---|---|
| 1 | `NSColor(0x2481cc)` | `NSColor(0x5b7a5e)` | 11 |
| 2 | `NSColor(0x4ba3e2)` | `NSColor(0x5b7a5e)` | 5 |
| 3 | `NSColor(0x4c91c7)` | `NSColor(0x4f6e52)` | 2 |
| 4 | `NSColor(0xCCDDEA)` | `NSColor(0xd5e1d4)` | 1 |
| 5 | `NSColor(0x6DA8D6)` | `NSColor(0x7fa082)` | 1 |
| 6 | `[NSColor(0x5097CB), NSColor(0x4889BF)]` | `[NSColor(0x6f8f72), NSColor(0x5b7a5e)]` | 1 |
| 7 | `NSColor(0x4D93C9)` | `NSColor(0x5b7a5e)` | 1 |
| 8 | `NSColor(0xEDF4F9, 0.6)` | `NSColor(0xe3eae2, 0.6)` | 1 |
| 9 | `NSColor(0x5080B0)` | `NSColor(0x4f6e52)` | 1 |
| 10 | `NSColor(0x4892f2)` | `NSColor(0x6f8f72)` | 1 |
| 11 | `NSColor(0x68A8E2)` | `NSColor(0x9dbb9f)` | 1 |
| 12 | `NSColor(0x6B93FF)` | `NSColor(0x6f8f72)` | 1 |
| 13 | `NSColor(0x00c1a6)` | `NSColor(0x1f8a80)` | 1 |
| 14 | `NSColor(0x3ca5ec)` | `NSColor(0x4f6e52)` | 1 |
| 15 | `NSColor(0x3d72ed)` | `NSColor(0x3f5e42)` | 1 |
| 16 | `NSColor(0x53edd6)` | `NSColor(0x5bcbc4)` | 1 |
| 17 | `NSColor(0x28c9b7)` | `NSColor(0x2c9c98)` | 1 |
| 18 | `NSColor(0x72d5fd)` | `NSColor(0x7fa082)` | 1 |
| 19 | `NSColor(0x2a9ef1)` | `NSColor(0x5b7a5e)` | 1 |

#### A4. Night (`darkPalette`)

Block: from `\npublic let darkPalette = ColorPalette(` to the first `\n)\n` after it (head counted: 1).

| # | upstream text (in the block) | replacement | count in block |
|---|---|---|---|
| 1 | `NSColor(0x0088FF)` | `NSColor(0x9dbb9f)` | 13 |
| 2 | `accentSelect: NSColor(0x1A6CC0)` | `accentSelect: NSColor(0x7fa082)` | 1 |
| 3 | `bubbleBorder_outgoing: NSColor(0x1A6CC0)` | `bubbleBorder_outgoing: NSColor(0x36473a)` | 1 |
| 4 | `fileActivityForegroundBubble_outgoing: NSColor(0x1A6CC0)` | `fileActivityForegroundBubble_outgoing: NSColor(0x2c3a2d)` | 1 |
| 5 | `[NSColor(0x1A6EC2), NSColor(0x155DB0)]` | `[NSColor(0x2c3a2d)]` | 1 |
| 6 | `NSColor(0x9BBDD8)` | `NSColor(0xb2ceb4)` | 5 |
| 7 | `NSColor(0x4DA6FF)` | `NSColor(0xb2ceb4)` | 1 |
| 8 | `NSColor(0x45e8d1)` | `NSColor(0x53ccc6)` | 1 |
| 9 | `NSColor(0x7ac9ff)` | `NSColor(0x9dbb9f)` | 1 |
| 10 | `NSColor(0x7aa2ff)` | `NSColor(0xb2ceb4)` | 1 |
| 11 | `NSColor(0x53edd6)` | `NSColor(0x5bcbc4)` | 1 |
| 12 | `NSColor(0x28c9b7)` | `NSColor(0x2c9c98)` | 1 |
| 13 | `NSColor(0x72d5fd)` | `NSColor(0x7fa082)` | 1 |
| 14 | `NSColor(0x2a9ef1)` | `NSColor(0x5b7a5e)` | 1 |
| 15 | `NSColor(0x68A8E2)` | `NSColor(0x9dbb9f)` | 1 |
| 16 | `NSColor(0x6B93FF)` | `NSColor(0x6f8f72)` | 1 |

Notes on A1-A4 (why each non-obvious value):

- Day Classic `accentList[0]` loses its message colours (upstream `[0xdcf8c6, 0xdcf8c6]`), so the first swatch is the bare palette (ThemeSettings.swift:1112) instead of `withAccentColor` re-deriving bubbles.
- Outgoing bubble of Day Classic: the iOS gradient #E3EAE2→#D5E1D4 (iOS `fill: [UIColor(rgb: 0xe3eae2), UIColor(rgb: 0xd5e1d4)]`). The field is an array and upstream Day already uses two colours (`[NSColor(0x5097CB), NSColor(0x4889BF)]`), so a two-colour value is a supported shape. Night: one colour #2C3A2D, as iOS NIGHT_ONE_FILL and Desktop `msgOutBg`.
- Outgoing time, checks and secondary icons of Day Classic: #5B7A5E instead of `NSColor(0x008c09,0.8)` (iOS `secondaryTextColor: UIColor(rgb: 0x5b7a5e)`, `outgoingCheckColor`); Night: #B2CEB4 (iOS, Desktop `msgOutDateFg`, `historyOutIconFg`).
- Bluish greys of bubble borders `0x86A9C9,0.5` → `0x9aa29a,0.5` (iOS `UIColor(rgb: 0x86a9c9, alpha: 0.5)` → `0x9aa29a`).
- Tinted night greys: Telegram's blue-greys become the Desktop night palette's greys "with a trace of sage at the same lightness" (palette-night.txt header): grayText/listGrayText/grayIcon #9AA29A (`windowSubTextFg`), border #222622 (`menuSeparatorFg`), grayBackground/grayForeground #252925 (`filterInputBorderFg`, `titleBgActive`), badgeMuted #7C847C (`dialogsUnreadBgMuted`), listBackground #0F110F (`sideBarBg`), selectText #3D5240 (`msgInBgSelected`), incoming waveform track #3D453D, outgoing #5C735E (`msgWaveformIn/OutInactive`). Text #E8ECE8 (`windowFg`).
- Selected row (`accentSelect`): light #5B7A5E (Desktop `dialogsBgActive`) with white text; night #7FA082 because the text on it is `underSelectedColor`, black/#131513 once the accent is light sage (ColorPalette.swift:913-919), and Desktop's #2C3A2D would put dark text on a dark row.
- `groupPeerNameLightBlue`/`groupPeerNameBlue` (legacy seven name colours, `peerName(_:)`, `packages/ChatUI/Sources/ChatUI/TelegramChatColorsItems.swift:16-26`, used by the admin log `packages/ChannelAdminUI/Sources/ChannelAdminUI/ChannelEventLogItem.swift:344` and the mention list `packages/ChatUI/Sources/ChatUI/InputContextLoomLibrary.swift:948`, index = id % 7): this legacy table has two blues and no pink. Light blue (slot 5, where the modern table has blue) → the sage name colour; blue (slot 6) → a darker/lighter sage (#3F5E42 light, #B2CEB4 dark). Decision D3.
- `focusAnimationColor` (#68A8E2) and `premium` (#6B93FF) appear in every palette; both become the palette (sage #9DBB9F, Premium shade #6F8F72 = iOS PREMIUM_SHADES for 6b93ff).
- Day (`whitePalette`) and Night (`darkPalette`) keep their own greys (Night's purple-grey #292b36 family); only Telegram's blues move. On iOS Night is the default dark theme and got the whole palette; on macOS the default dark theme is the tinted night (A2). Decision D4.

### A5. Text and marks on Night's sage: #131513, not black

Mirrors iOS NIGHT_SAGE_TEXT (3551-3553: "the text and marks on the accent … are the palette's #131513, as in Night itself, not upstream's black for light accents").

- File: `packages/ColorPalette/Sources/ColorPalette/ColorPalette.swift`
- Upstream (count 1): `        return onWhite < 45 && onBlack > onWhite + 15 ? black : white\n`
- Replacement:
```swift
        // pluma: the palette's #131513 on Night's sage #9DBB9F, as its text, not black (task 017).
        return onWhite < 45 && onBlack > onWhite + 15 ? (fill.rgb == 0x9dbb9f ? NSColor(0x131513) : black) : white
```
- Why: `onFillColor` (897-903) gives `underSelectedColor` (869-874) and the check of the verified badge (`Appearance.swift:1311-1313`, `palette.onFillColor(palette.basicAccent)`). `NSColor.rgb` is public in `packages/Colors/Sources/Colors/Colors.swift:438`, a dependency of ColorPalette (`packages/ColorPalette/Package.swift:18,25`).

## 3. Group B: Telegram's blue in the static colours

`NSColor.accent`, `.link`, `.accentSelect`, `.blueFill` (also `.badge`, which returns `.blueFill`) are fixed Telegram blues used before a theme exists and by code that does not read the palette, e.g. the default `PresentationTheme` of LoomNative (`packages/LoomNative/Sources/LoomNative/Presentation/PresentationTheme.swift:24`, quote colours and indicator), the input's default quote colour (`packages/InputView/Sources/InputView/ChatInputTextView.swift:1987`), the instant page link fallback (`packages/ChatUI/Sources/ChatUI/InstantPageV2View.swift:1384`). Two copies: `packages/Colors/Sources/Colors/Colors.swift` and `packages/LoomNative/Sources/LoomNative/Graphics/TGColor.swift`. Mirrors iOS LEGACY_COLORS (`TGColorWithHex(0x0088ff)` → sage, the accent of the legacy screens).

For each of the two files (all counts 1 per file, counted):

| upstream | replacement |
|---|---|
| `    static var link:NSColor {\n        return .colorFromRGB(rgbValue: 0x2481cc)\n` | `    static var link:NSColor {\n        return .colorFromRGB(rgbValue: 0x4f6e52) // pluma: the palette's links (task 017)\n` |
| `    static var accent:NSColor {\n        return .colorFromRGB(rgbValue: 0x2481cc)\n` | `    static var accent:NSColor {\n        return .colorFromRGB(rgbValue: 0x5b7a5e) // pluma: sage (task 017)\n` |
| `            return colorFromRGB(rgbValue: 0x4c91c7)\n` | `            return colorFromRGB(rgbValue: 0x5b7a5e) // pluma: sage (task 017)\n` |
| `            return colorFromRGB(rgbValue: 0x4ba3e2)\n` | `            return colorFromRGB(rgbValue: 0x5b7a5e) // pluma: sage (task 017)\n` |

Citations: Colors.swift:274-279, 310-313, 352-356, 400-404 (`badge` returns `.blueFill`); TGColor.swift:192-197, 228-231, 270-273, 318-322.

## 4. Group C: the default chat background

The built-in wallpaper is the bundled pattern `builtin-wallpaper-svg` (`packages/TelegramMediaUtils/Sources/TelegramMediaUtils/WallpaperImages.swift:22-34`) over Telegram's four-point green gradient `0xdbddbb, 0x6ba587, 0xd5d88d, 0x88b884` (`TelegramPresentationTheme.defaultBackground`, `packages/TelegramTheme/Sources/TelegramTheme/TelegramPresentationTheme.swift:370-372`). Both files live in the app, not on Telegram's servers, so this is Desktop's case (tdesktop draws the same pattern and gradient), not iOS's (where the default was a file on Telegram's servers and became a plain colour). Mirror Desktop UI_POLISH_EDITS (Desktop patch.py 9560-9567): the gradient of Pluma's Web K in the same points, `(213,221,211) (143,169,146) (201,212,197) (163,184,164)` = `0xd5ddd3, 0x8fa992, 0xc9d4c5, 0xa3b8a4`. The pattern stays. Note: the wallpaper shows only in bubble mode (`hasWallpaper` is false when `!bubbled`, TelegramPresentationTheme.swift:554-569); the default `bubbled` is false (ThemeSettings.swift:1206), so a fresh install shows `chatBackground` (#FFFFFF / #131513) as iOS does.

The `.builtin` wallpaper is stored without colours (`AccountContext.swift:1324-1327`, `WallpaperConversions.swift:49-50`), so unlike Desktop no migration of a saved wallpaper is needed.

| file | upstream (count 1 each) | replacement |
|---|---|---|
| `packages/TelegramTheme/Sources/TelegramTheme/TelegramPresentationTheme.swift` | `colors: [0xdbddbb, 0x6ba587, 0xd5d88d, 0x88b884].map { .init(argb: $0) }` | `colors: [0xd5ddd3, 0x8fa992, 0xc9d4c5, 0xa3b8a4].map { .init(argb: $0) }` |
| `packages/TelegramMediaUtils/Sources/TelegramMediaUtils/WallpaperImages.swift` (thumbnail, line 58) | same text | same replacement |
| `packages/WallpaperUI/Sources/WallpaperUI/WallpaperPickerLoomLibrary.swift` (picker tile, 72-73) | `                return ["#dbddbb", "#6ba587", "#d5d88d", "#88b884"]\n` | `                return ["#d5ddd3", "#8fa992", "#c9d4c5", "#a3b8a4"] // pluma: Pluma's default wallpaper (task 118)\n` |
| `packages/StarsUI/Sources/StarsUI/Loom/stars.gift.add_message.loom` (preview of a gift's message, 62) | `    Wallpaper(colors: ["#dbddbb", "#6ba587", "#d5d88d", "#88b884"]).fillWidth().fillHeight()\n` | `    Wallpaper(colors: ["#d5ddd3", "#8fa992", "#c9d4c5", "#a3b8a4"]).fillWidth().fillHeight()\n` |

The SHARE copy `TelegramThemeShare/TelegramPresentationTheme.swift` is a symlink to the first file. `ChatUI/ChatReadingMotionLab.swift:367` has the same colours but is `#if DEBUG` (line 1); leave it. A check: no `dbddbb` left in non-test, non-DEBUG sources.

## 5. Group D: people's identity colours

Owner's rule (iOS `people's identity colours`, 4557-4612; Desktop IDENTITY_COLORS 1988): of Telegram's seven, blue (5) becomes sage and cyan (4) a teal; the other five stay. Pluma's values (iOS IDENTITY_COLOURS): teal avatar (bottom, top) `(0x2c9c98, 0x5bcbc4)`, name #1F8A80, dark name #53CCC6; sage avatar `(0x5b7a5e, 0x7fa082)`, name #4F6E52, dark name #9DBB9F.

How macOS draws them (read):

- Letter avatars: `ColorPalette.peerColors(index)` from the palette's `peerAvatar*Top/Bottom` (ColorPalette.swift:924-936), index `id % 7` (`packages/TelegramUtils/Sources/TelegramUtils/PeerAvatarImage.swift:192-195, 296-301`, `packages/AvatarUI/Sources/AvatarUI/AvatarLayer.swift:226`); slot 5 is also Saved Messages, replies and similar icons (`ChatHeaderBubblesView.swift:776-782`, `ChatHeaderTitlePartsLoom.swift:345`) and the folder tags (`packages/SidebarUI/Sources/SidebarUI/ChatListFilterLoomLibrary.swift:276, 890`). Covered by A1-A4 (`peerAvatarCyan*`, `peerAvatarBlue*` in every palette). Unlike iOS the palettes have per-theme avatar colours (Tinted night has lighter ones); Pluma uses the same teal and sage in all, as iOS.
- Name colours: `PeerNameColors.defaultSingleColors` / `defaultValue` (`packages/ColorPalette/Sources/ColorPalette/PeerNamesColor.swift:46-72`) while the server lists none; otherwise `PeerNameColors.with(availableReplyColors:…)` from TelegramCore's options (`packages/TelegramUtils/Sources/TelegramUtils/ImageUtils.swift:76-122`; `Telegram-Mac/account/AccountContext.swift:782`), whose static map for colours listed without values is core `ManagedPeerColorUpdates.swift:293-304`, already patched by the core mode (iOS PEER_COLOR_UPDATES in `patch_identity`, called from `patch_core`), including its dark colours for 4 and 5.
- **macOS never asks for the dark name colour**: `PeerColor.nameColors(_:isDark:)` calls `colors.get(value)` without `dark:` (`packages/TelegramUtils/Sources/TelegramUtils/PeerColorExtensions.swift:20-23`), so dark themes show the light colours (upstream too). Telegram's blue #368AD1 reads on #18222D; Pluma's #4F6E52 does not read on #131513. iOS solved the same with dark colours of its own (name_dark, NAME_FALLBACK).

Edits:

P1. `packages/ColorPalette/Sources/ColorPalette/PeerNamesColor.swift`, count 1:
```
            4: Colors(main: NSColor(rgb: 0x309eba)),
            5: Colors(main: NSColor(rgb: 0x368ad1)),
```
→
```
            4: Colors(main: NSColor(rgb: 0x1f8a80)), // pluma: teal
            5: Colors(main: NSColor(rgb: 0x4f6e52)), // pluma: sage
```

P2. Same file, count 1: `            colors: defaultSingleColors,\n            darkColors: [:],\n` →
```
            colors: defaultSingleColors,
            // pluma: Pluma's cyan and blue have colours of their own in dark themes.
            darkColors: [
                4: Colors(main: NSColor(rgb: 0x53ccc6)),
                5: Colors(main: NSColor(rgb: 0x9dbb9f))
            ],
```
(the iOS `name_dark()` text with NSColor).

P3. `packages/TelegramUtils/Sources/TelegramUtils/PeerColorExtensions.swift`, count 1: `        case let .preset(value):\n            return colors.get(value)\n` → `        case let .preset(value):\n            return colors.get(value, dark: isDark) // pluma: dark themes take the dark name colours (task 017)\n`.
Why: the `isDark` parameter of the enclosing function is already there (line 20, default `theme.colors.isDark`) and the `.collectible` branch uses it (25-31). With the server's dark colours for 0-6 (core static map) and P2 this gives readable names in Tinted night. Behaviour change against upstream for the server colours 7+ too (they get their dark variants, which Telegram's own iOS client shows); listed in decision D5 for the owner.

P4. `packages/TelegramTheme/Sources/TelegramTheme/CoreTypeExtensions.swift`, count 1: `            return PeerNameColors.defaultSingleColors[5]!\n` → `            // pluma: dark themes take blue's dark colour (Pluma's sage has one).\n            return dark ? (PeerNameColors.defaultValue.darkColors[5] ?? PeerNameColors.defaultSingleColors[5]!) : PeerNameColors.defaultSingleColors[5]!\n` (iOS NAME_FALLBACK, verbatim but for the type). Citation: CoreTypeExtensions.swift:22-31.

Legacy seven (`groupPeerName*`): see A1-A4 and decision D3.

## 6. Group E: the verified badge

Telegram's rosette drawn from two masks in the theme's colours: `verifyDialog` = `generateDialogVerify(background: palette.onFillColor(palette.basicAccent), foreground: palette.basicAccent, reversed: true)` and the "active" (selected row) variant from `listSelectionText`/`underSelectedColor`/`accentIcon` (`packages/TelegramTheme/Sources/TelegramTheme/Appearance.swift:580-631, 999-1000, 1311-1314`). Every place takes `theme.icons.verifyDialog`/`verify_dialog_*` (`packages/PremiumStatusUI/Sources/PremiumStatusUI/PremiumStatusControl.swift:220-221`, `packages/PeerInfoUI/Sources/PeerInfoUI/PeerInfoProfileHeader.swift:1495`, `packages/ChatListUI/Sources/ChatListUI/ChatListRowsLoomLibrary.swift:506, 858-859`, `packages/ChatUI/Sources/ChatUI/ChatHeaderTitlePartsLoom.swift:178-179`, `packages/ChatUI/Sources/ChatUI/ChatLoomDrawnRowChrome.swift:130-131`). No edit beyond A1-A5: the badge becomes sage with a white check (Day Classic, Day) and #9DBB9F with a #131513 check (Tinted night, Night), as iOS task 080. Mirror iOS's `verify_verified_badge`: a check that every `generateDialogVerify(` call in `Appearance.swift` passes `palette.basicAccent`/`onFillColor(palette.basicAccent)` or the selected-row colours (4 calls besides the two definitions, counted), so an upstream colour of its own fails the build.

## 7. Group F: Premium's gradient

Owner's decision of 2026-11-21 (iOS `Premium's gradient`, 8045-8078): every Telegram Premium colour becomes a sage shade by hue, iOS PREMIUM_SHADES:
reds/oranges/yellows → #3A4A3C; pinks/crimsons → #4F6E52; violets/purples → #5B7A5E; blues → #6F8F72; cyans/greens → #7FA082. Telegram Stars keep their gold.

F1. `packages/TelegramTheme/Sources/TelegramTheme/GradientDrawing.swift`, count 1:
`public let premiumGradient = [NSColor(rgb: 0x6B93FF), NSColor(rgb: 0x976FFF), NSColor(rgb: 0xE46ACE)]\n` → `public let premiumGradient = [NSColor(rgb: 0x6F8F72), NSColor(rgb: 0x5B7A5E), NSColor(rgb: 0x4F6E52)] // pluma: Premium in the palette (task 118)\n`.
This one constant feeds the Loom tokens `premiumAccent`, `premiumViolet`, `premiumGradientStart/End` (LoomUIContextExtensions.swift:101, 111-113) and every Swift caller of `premiumGradient`.

F2. `packages/TelegramTheme/Sources/TelegramTheme/Appearance.swift`, count 1 (boost badge, line 81):
`        let colors: [CGColor] = [NSColor(rgb: 0x9076FF).cgColor, NSColor(rgb: 0xB86DEA).cgColor]\n` → `        let colors: [CGColor] = [NSColor(rgb: 0x5B7A5E).cgColor, NSColor(rgb: 0x5B7A5E).cgColor] // pluma: the boosts in the palette (task 118)\n` (iOS `_PREMIUM_BOOST_BADGE` 9076FF/B86DEA → 5B7A5E both).

F3. Loom screens (all counted):

| file | upstream | count | replacement |
|---|---|---|---|
| `packages/PremiumUI/Sources/PremiumUI/Loom/premium.boarding.loom` | `["#6B93FF", "#976FFF", "#E46ACE"]` | 1 | `["#6F8F72", "#5B7A5E", "#4F6E52"]` |
| `packages/PremiumUI/Sources/PremiumUI/Loom/premium.limit.loom` | same | 2 | same |
| `packages/PremiumUI/Sources/PremiumUI/Loom/premium.features.loom` | same | 2 | same |
| `packages/PremiumUI/Sources/PremiumUI/Loom/premium.features.loom` | `on: "#976FFF",` (slideshow dot) | 1 | `on: "#5B7A5E",` |
| `packages/PremiumUI/Sources/PremiumUI/Loom/premium.privacy_upsell.loom` | `.background("#6B93FF")` | 1 | `.background("#6F8F72")` |
| `packages/StarsUI/Sources/StarsUI/Loom/stars.giftsabout.loom` | `["#6B93FF", "#976FFF", "#E46ACE"]` | 1 | `["#6F8F72", "#5B7A5E", "#4F6E52"]` |
| `packages/ChannelSettingsUI/Sources/ChannelSettingsUI/Loom/channel.visibility.loom` | `    let gradient = ["#6B93FF", "#976FFF", "#E46ACE"]\n` | 1 | `    let gradient = ["#6F8F72", "#5B7A5E", "#4F6E52"]\n` |
| `packages/InactiveChannelsUI/Sources/InactiveChannelsUI/Loom/channel.inactive.loom` | same | 1 | same |
| `packages/AvatarEditorUI/Sources/AvatarEditorUI/Loom/avatar.constructor.loom` | `.gradient(colors: ["#6b93ff", "#976fff", "#e46ace"], angle: 0)` | 1 | `.gradient(colors: ["#6f8f72", "#5b7a5e", "#4f6e52"], angle: 0)` |
| `packages/EntertainmentUI/Sources/EntertainmentUI/Loom/entertainment.panel.loom` | same | 1 | same |
| `packages/EntertainmentUI/Sources/EntertainmentUI/Loom/entertainment.emojies.loom` | same | 1 | same |
| `packages/EntertainmentUI/Sources/EntertainmentUI/Loom/stickers.set.loom` | same | 1 | same |
| `packages/BoostUI/Sources/BoostUI/Loom/boosts.overview.loom` | `.gradient(colors: ["#9076ff", "#bc6de8"]` | 1 | `.gradient(colors: ["#5b7a5e", "#5b7a5e"]` |

F4. Perk lists, by `recolor` with these expected counts (counted per file):

- `packages/PremiumUI/Sources/PremiumUI/PremiumBoardingValues.swift` (`gradient(_:)` 296-321, `businessGradient` 323-336): `ef6922`1 `D6593E`1 `e95a2c`1 `e74e33`1 `e54837`1 `e3433c`1 → 3A4A3C; `db374b`1 `cb3e6d`1 `bc4395`1 → 4F6E52; `ab4ac4`1 `9b4fed`1 `7861ff`1 `8958ff`1 → 5B7A5E; `676bff`1 `4e8aea`1 `5b79ff`1 `4492ff`1 `4397ea`1 `429bd5`1 `5a78ff`1 → 6F8F72; `41a6a5`1 `3eb26d`1 `3dbd4a`1 `51c736`1 `5ed429`1 → 7FA082. Colours not in the iOS table (macOS-only): D6593E, e54837, 7861ff, 4e8aea, 4397ea, 51c736, 5ed429, 5a78ff, placed by the same hue rule.
- Same file, `businessGradient`, fractions (each count 1): `NSColor(red: 0, green: 0.478, blue: 1, alpha: 1)` (#007AFF) → `NSColor(rgb: 0x6F8F72)`; `NSColor(red: 0.675, green: 0.392, blue: 0.953, alpha: 1)` (#AC64F3) → `NSColor(rgb: 0x5B7A5E)`; `0.937,0.412,0.133` (#EF6922), `0.914,0.365,0.267` (#E95D44), `0.949,0.51,0.165` (#F2822A), `0.906,0.584,0.098` (#E79519) → `NSColor(rgb: 0x3A4A3C)`; `0.404,0.42,1` (#676BFF) → `NSColor(rgb: 0x6F8F72)`.
- `packages/PremiumUI/Sources/PremiumUI/PremiumBoardingDoubleItem.swift` (`color`, 98-120): `5ba0ff`1 `798aff`1 → 6F8F72; `9377ff`1 `ac64f3`1 → 5B7A5E; `c456ae`1 `cf579a`1 `db5887`1 `db496f`1 → 4F6E52; `e95d44`1 `f2822a`1 → 3A4A3C.
- `packages/PremiumUI/Sources/PremiumUI/PremiumBoardingExtraFeatures.swift:162`, count 1: `.precomposed(NSColor(0x9A64EE))` → `.precomposed(NSColor(0x5B7A5E))`.

F5. The star's sparkles (iOS PREMIUM_EDITS on `PremiumStarComponent.swift` 368-373): macOS draws the star from `Resources/premium/star2.scn` (binary plist, `SCNKeyedArchiver`) in `packages/SceneEffects/Sources/PremiumStarSceneView.swift`; the particle colour lives in the scene. Edits in `PremiumStarSceneView.swift`:
  - count 1: `        self.sceneView.scene = scene\n        self.sceneView.delegate = self\n` → same text followed by
```swift
        // pluma: the sparkles in the palette from the first frame, not the scene's purple, and without a spread
        // of hue that would take them out of it (task 118).
        if let particleSystem = scene.rootNode.childNode(withName: "particles", recursively: false)?.particleSystems?.first {
            particleSystem.particleColor = NSColor(rgb: 0x5b7a5e)
            particleSystem.particleColorVariation = SCNVector4(0.0, 0.03, 0.035, 0.0)
        }
```
  - count 1: `            particleSystem?.particleColorVariation = SCNVector4(0.15, 0.2, 0.35, 0.3)\n` → `            particleSystem?.particleColorVariation = SCNVector4(0.0, 0.03, 0.035, 0.0) // pluma: no spread of hue (task 118)\n`.
  The node name "particles" is the one the file already uses (266-267). The star's own textures (`Resources/premium/texture.jpg`, `lighterTexture.jpg`, `darkerTexture.jpg`, `flecks.jpg`, the coin and badge images) are pictures in Telegram's colours; iOS keeps its textures too. Decision D6.

Not Premium (stay): the Stars' gold, gift colours, `revealAction` greens/reds.

## 8. Group G: Telegram's blue outside the themes

Mirrors iOS APP_COLOR_EDITS (7771-7888) and Desktop task 118. Each counted 1 unless stated.

| # | file | upstream | replacement | why / citation |
|---|---|---|---|---|
| G1 | `packages/StarsUI/Sources/StarsUI/Loom/stars.gift.add_message.loom` | `        "sendColor": "#2481cc",\n` | `        "sendColor": "#5b7a5e",\n` | default state of the gift message preview (35) |
| G2 | `packages/QrStudioUI/Sources/QrStudioUI/Loom/qr.studio.loom` | `    "panelAccent": "#2481cc",\n` | `    "panelAccent": "#5b7a5e",\n` | default state of the QR screen (26) |
| G3 | `packages/QrStudioUI/Sources/QrStudioUI/QrStudioLook.swift` | `            return QrStudioColor(rgb: 0x3E88F7).ink\n` | `            return QrStudioColor(rgb: 0x5B7A5E).ink // pluma: sage (task 118)\n` | ink of a QR theme without colours (79-83); iOS ChatQrCodeScreen default |
| G4 | `packages/CrashRecoveryUI/Sources/CrashRecoveryUI/Loom/recovery.window.loom` | `state glow = ["#2481cc33", "#2481cc00"]\n` | `state glow = ["#5b7a5e33", "#5b7a5e00"]\n` | crash-recovery window glow (1) |
| G5 | `packages/GalleryUI/Sources/GalleryUI/SaveModalLoomLibrary.swift` | `                        span["color"] = .string("#2481cc")\n` | `                        span["color"] = .string("#4f6e52") // pluma: the palette's links (task 017)\n` | link span of the save modal (26) |
| G6 | `packages/AvatarEditorUI/Sources/AvatarEditorUI/Loom/avatar.editimage.loom` | `                        .color("#2ea6ff")\n` | `                        .color("#9dbb9f")\n` | Done on the dark editor (282); iOS media editor accents |
| G7 | `packages/ImageCanvasUI/Sources/ImageCanvasUI/Loom/imagecanvas.editcontrols.loom` | `color: "#2ea6ff", width: 75, height: 40)` | `color: "#9dbb9f", width: 75, height: 40)` | Done (81) |
| G8 | `packages/ImageCanvasUI/Sources/ImageCanvasUI/Loom/media.image_canvas.loom` | `"#3e88f7"` (count **2**) | `"#9dbb9f"` | Done pill and check (385, 610) |
| G9 | `packages/StoriesUI/Sources/StoriesUI/Loom/stories.creation.loom` | `radius: 18.0, enabled: true, tint: "#0a84ff",` | `radius: 18.0, enabled: true, tint: "#9dbb9f",` | Done of adjustments (1258) |
| G10 | `packages/InstantPageUI/Sources/InstantPageUI/InstantPageTheme.swift` | `    linkColor: NSColor(rgb: 0x007ee5),\n` | `    linkColor: NSColor(rgb: 0x4f6e52),\n` | light Instant View (236); iOS _INSTANT_PAGE_LIGHT |
| G11 | same | `    linkHighlightColor: NSColor(rgb: 0x007ee5, alpha: 0.07),\n` | `    linkHighlightColor: NSColor(rgb: 0x4f6e52, alpha: 0.07),\n` | 238 |
| G12 | same | `    panelAccentColor: NSColor(rgb: 0x007ee5),\n` | `    panelAccentColor: NSColor(rgb: 0x5b7a5e),\n` | 244 |
| G13 | same | `    linkColor: NSColor(rgb: 0x5ac8fa),\n` (count **2**) | `    linkColor: NSColor(rgb: 0xb2ceb4),\n` | grey and dark themes (302, 335); iOS |
| G14 | same | `    linkHighlightColor: NSColor(rgb: 0x5ac8fa, alpha: 0.13),\n` | `… 0xb2ceb4, alpha: 0.13),\n` | 304 |
| G15 | same | `    linkHighlightColor: NSColor(rgb: 0x5ac8fa, alpha: 0.2),\n` | `… 0xb2ceb4, alpha: 0.2),\n` | 337 |
| G16 | same | `    panelAccentColor: NSColor(rgb: 0x54b9f8),\n` | `    panelAccentColor: NSColor(rgb: 0x9dbb9f),\n` | 310 |
| G17 | same | `    panelAccentColor: NSColor(rgb: 0x50b6f3),\n` | `    panelAccentColor: NSColor(rgb: 0x9dbb9f),\n` | 343 |
| G18 | same | `checkboxFill: NSColor = NSColor(rgb: 0x007aff),` | `checkboxFill: NSColor = NSColor(rgb: 0x5b7a5e),` | default of the initializer (151); iOS |
| G19 | `packages/WidgetUI/Sources/WidgetUI/Loom/widget.hiddenspace.loom` | `tint: "#007AFF",` | `tint: "#5B7A5E",` | the "hidden" fact of the Hidden Space widget intro (36); only if Hidden Space stays (other area) |

Stay, with reason: chart colours `chartLightBlue`/`chartBlue` (LoomUIContextExtensions.swift:121) and the storage categories (`packages/DataUsageUI/Sources/DataUsageUI/StorageUsageCategory.swift:31`, `storage.usage.loom:24`) are category colours, which Desktop keeps (`KEPT_BLUE` … `statisticsChart\w+`, Desktop patch.py 2073-2076) and iOS keeps ("Telegram's category colours other than blue" stay; here they are blue but are a chart legend); drawing palettes (`ImageCanvasUI/EditImageCanvasModel.swift:129`, `media.image_canvas.loom:51`, `StoriesUI/StoryCreationRendering.swift:68`) are colours the user picks; `#if DEBUG` labs (`Telegram-Mac/app/LoomParityLab.swift`, `ChatUI/ChatReadingMotionLab.swift`); WalletUI (wallet hidden, other area); the two packages of the on-device helper (an owner question of the earlier research, out of this area). A check like iOS TELEGRAM_BLUES: no `2481cc`, `2ea6ff`, `4ba3e2`, `4c91c7`, `3ca7fe`, `68a8e2`, `62bcf9`, `007ee5`, `3e88f7`, `0a84ff` left in the patched non-test, non-DEBUG sources outside the listed exceptions.

## 9. Group H: call colours (variant A "sage")

Owner's decision of 2026-11-12 (memory `project-call-background.md`; iOS `call colours` 7559-7646, CALL_COLORS 7582-7611, CALL_BUTTON_COLORS 7612-7619): the 1:1 call background takes Pluma's three four-point sets in upstream's order of points; the group call screens, the call bar and a chat's call panel take colours of the same meaning (blues/purples → connecting set and dark sage, greens → connected set, reds/pinks/oranges → weak set). The buttons that end, decline or leave a call keep Telegram's red and the one that answers keeps its green (owner, 2026-11-13).

Sets (upstream → Pluma, same point order):
- connecting `568FD6 626ED5 A667D5 7664DA` → `3A4A3C 4F6E52 2C3A2D 5B7A5E`
- connected `ACBD65 459F8D 53A4D1 3E917A` → `5B7A5E 6F8F72 4F6E52 7FA082`
- weak signal `C0508D F09536 CE5081 FC7C4C` → `8A5A44 A86B4C 7A4E3B B97A55`
- **macOS-only fourth set** `18222C 1D2935 22303E 263646`, shown while a 1:1 call is a conference (`stateIndex` 3 when `externalState.conferenceReference != nil`, `packages/PrivateCallScreen/Sources/State.swift:324-327`): Telegram's tinted-night slate. Proposed: `131513 1B1E1B 232623 2C3A2D` (the night palette's graphite to its outgoing sage). Not in the owner's variant A, which has three states: decision D7.

Where macOS draws them (read): `packages/CallVideoLayer/Sources/CallBackgroundLayer.swift:112-137` (Metal background, arm64), `packages/PrivateCallScreen/Sources/PeerCallBackdrop.swift:8-33` (`colorSets_fallback`, the non-Metal path and the blob colour, `PeerCallChromeLoomLibrary.swift:182-187`), and the default state of `packages/PrivateCallScreen/Sources/Loom/call.peer.loom:42-44`.

| # | file | upstream (count) | replacement |
|---|---|---|---|
| H1 | `packages/CallVideoLayer/Sources/CallBackgroundLayer.swift` | `                hexToFloat(0x568FD6),\n                hexToFloat(0x626ED5),\n                hexToFloat(0xA667D5),\n                hexToFloat(0x7664DA)\n` (1) | same lines with `0x3A4A3C`, `0x4F6E52`, `0x2C3A2D`, `0x5B7A5E`, and a line before the first: `                // pluma: the call's background in Pluma's palette, variant A (owner, 2026-11-12)\n` |
| H2 | same | `ACBD65/459F8D/53A4D1/3E917A` block (1) | `0x5B7A5E`, `0x6F8F72`, `0x4F6E52`, `0x7FA082` |
| H3 | same | `C0508D/F09536/CE5081/FC7C4C` block (1) | `0x8A5A44`, `0xA86B4C`, `0x7A4E3B`, `0xB97A55` |
| H4 | same | `18222C/1D2935/22303E/263646` block (1) | `0x131513`, `0x1B1E1B`, `0x232623`, `0x2C3A2D` (D7) |
| H5-H8 | `packages/PrivateCallScreen/Sources/PeerCallBackdrop.swift` | the same four blocks as `        NSColor(0x568FD6),\n        NSColor(0x626ED5),\n        NSColor(0xA667D5),\n        NSColor(0x7664DA)\n` etc. (1 each) | the same Pluma colours as `NSColor(0x…)` |
| H9 | `packages/PrivateCallScreen/Sources/Loom/call.peer.loom` | `    "backgroundColors": ["#568fd6", "#626ed5", "#a667d5", "#7664da"],\n    "avatar": "",\n    "blobColor": "#568fd6",\n` (1) | `    "backgroundColors": ["#3a4a3c", "#4f6e52", "#2c3a2d", "#5b7a5e"],\n    "avatar": "",\n    "blobColor": "#3a4a3c",\n` |

Unit tests of PrivateCallScreen compare with `colorSets_fallback` itself (`Tests/PrivateCallScreenTests/PeerCallLoomBackgroundTests.swift:39-41`, `PeerCallStateTests.swift:266-267`), so they follow the edit.

Group calls. The group call window takes the dark palette (`GroupCallTheme`, `GroupCallAppearance.swift:49-80`: accent, greys, `greenUI`, `redUI` of `darkAppearance()`), so A2 already turns its blue accent into sage. What is left:

| # | file | upstream (count) | replacement | role (iOS CALL_COLORS literal) |
|---|---|---|---|---|
| H10 | `packages/TelegramCallsCore/Sources/TelegramCallsCore/GroupCallAppearance.swift` | `    public static let purple = NSColor(rgb: 0x3252ef)\n    public static let pink = NSColor(rgb: 0xef436c)\n` (1) | `    // pluma: the call screens' palette (owner, 2026-11-12): "can speak" blue to dark sage, pink to terracotta.\n    public static let purple = NSColor(rgb: 0x4f6e52)\n    public static let pink = NSColor(rgb: 0xa86b4c)\n` | 3252EF→4F6E52, EF436C→A86B4C |
| H11 | same | `    public static var greenStatusColor: NSColor {\n        return TelegramThemeHooks.shared.darkAppearance().colors.greenUI\n` (1) | `    public static var greenStatusColor: NSColor {\n        return NSColor(rgb: 0x7fa082) // pluma: the call screens' speaking colour (owner, 2026-11-12)\n` | speaking/unmuted 34C759/33C758→7FA082 |
| H12 | same | `    public static var speakLockedColor: NSColor {\n        TelegramThemeHooks.shared.darkAppearance().colors.redUI\n` (1) | `    public static var speakLockedColor: NSColor {\n        NSColor(rgb: 0xa86b4c) // pluma: "cannot speak" and recording in terracotta (owner, 2026-11-12)\n` | FF3B30/EF436C (cannot speak, recording) → A86B4C |
| H13 | `packages/GroupCallScreenUI/Sources/GroupCallScreenUI/GroupCallLoomLibrary.swift` | `generateFakeIconReversed(GroupCallTheme.speakLockedColor,` (1) and `generateScamIconReversed(GroupCallTheme.speakLockedColor,` (1) | `…(TelegramThemeHooks.shared.darkAppearance().colors.redUI,` | scam/fake labels are warnings and keep the theme's red (lines 179-180) |
| H14 | `packages/GroupCallScreenUI/Sources/GroupCallScreenUI/GroupCallInvitation.swift` | `              redColor: GroupCallTheme.speakLockedColor,\n` (1) | `              redColor: TelegramThemeHooks.shared.darkAppearance().colors.redUI, // pluma: destructive actions keep the red\n` | invite list's destructive red (28) |
| H15 | `packages/GroupCallScreenUI/Sources/GroupCallScreenUI/Loom/calls.groupcall.loom` | `func speakColors() = data.blobState == "unmuted" ? ["#33c659", "#0ba8a5"] : (data.blobState == "disabled" ? ["#3252ef", "#c64688"] : (data.blobState == "muted" ? ["#55b3f8", "#55adfe"] : ["surface", "surface"]))\n` (1) | same with `#6f8f72`, `#4f6e52`, `#4f6e52`, `#8a5a44`, `#5b7a5e`, `#4f6e52` | 33C659→6F8F72, 0BA8A5→4F6E52, 3252EF→4F6E52, C64688→8A5A44, 55B3F8→5B7A5E, 55ADFE→4F6E52 |
| H16 | same | `func blobColor() = data.blobState == "unmuted" ? "#33c758" : (data.blobState == "disabled" ? "#914bad" : "#397cd8")\n` (1) | `… "#7fa082" … "#3a4a3c" … "#4f6e52")` | 33C758→7FA082, 914BAD→3A4A3C, 397CD8→4F6E52 |
| H17 | same | `InfiniteProgress(nil, lineWidth: 2).color("#55adfe")` (1) | `….color("#4f6e52")` | connecting ring 55ADFE→4F6E52 (line 782) |
| H18 | `packages/CallsUI/Sources/CallsUI/CallNavigationHeaderView.swift` | `private let blue = NSColor(rgb: 0x0078ff)\nprivate let lightBlue = NSColor(rgb: 0x59c7f8)\nprivate let green = NSColor(rgb: 0x33c659)\n` (1) | `// pluma: the call bar in the call screens' palette (owner, 2026-11-12).\nprivate let blue = NSColor(rgb: 0x4f6e52)\nprivate let lightBlue = NSColor(rgb: 0x5b7a5e)\nprivate let green = NSColor(rgb: 0x6f8f72)\n` | can speak / connected / speaking (targetColors, 45-58); 007FFF→4F6E52, 00AFFE→5B7A5E, 33C659→6F8F72 |
| H19 | same | `private let purple =  NSColor(rgb: 0x766EE9)\nprivate let lightPurple =  NSColor(rgb: 0xF05459)\n` (1) | `private let purple =  NSColor(rgb: 0x3A4A3C)\nprivate let lightPurple =  NSColor(rgb: 0xA86B4C)\n` | cannot speak: purple→connecting dark, red→terracotta |
| H20 | `packages/ChatUI/Sources/ChatUI/Loom/chat.header.part.panels.loom` | `.gradient(colors: ["#ef436c", "#3252ef", "#3252ef"], stops: [0, 0.85, 1]` (1) | `.gradient(colors: ["#a86b4c", "#4f6e52", "#4f6e52"], stops: [0, 0.85, 1]` | a scheduled call's timer in a chat's call panel (294); iOS GroupCallNavigationAccessoryPanel |

Kept on purpose: `GroupCallTheme.declineColor` (leave, `redUI` at 0.3, `GroupCallLoomLibrary.swift:116`, `calls.groupcall.loom:844-847`); the green attention pulse of the 1:1 accept button `#63da6e@0.45` (`call.peer.loom:161`); the 1:1 end/accept artwork (images, no literal); greys and whites. A verify like iOS `verify_call_colors`: every hex literal in `packages/PrivateCallScreen`, `packages/CallsUI`, `packages/GroupCallScreenUI`, `packages/TelegramCallsCore`, `packages/CallVideoLayer` is Pluma's, a grey/white/black, or one of the kept ones (the scan of these trees found exactly the literals above: 35 distinct values, all classified).

## 10. Group I: call quality from the server (app side)

The engine side is the core patch (iOS `call quality from the server` 5659-6031; tgcalls `v2/InstanceV2Impl.cpp`, `VideoCaptureInterfaceImpl.{h,cpp}` through `--tgcalls`). The app side on macOS needs **no edit**; it already carries `phoneCall.custom_parameters` to tgcalls:

- `PCallSession` takes `customParameters` from the active session and passes it on (`packages/TelegramCallsCore/Sources/TelegramCallsCore/PCallSession.swift:973-984`);
- `OngoingCallContext.init(… customParameters:)` passes it to `OngoingCallThreadLocalContextWebrtc` (`packages/TelegramCallsCore/Sources/TelegramCallsCore/OngoingCallContext.swift:397, 470`);
- the macOS wrapper puts it into `tgcalls::Descriptor.config.customParameters` (`tgcalls:macos/Sources/OngoingCallThreadLocalContext.mm:1009-1030`), which `InstanceV2Impl` parses.
- Engines registered on macOS: `InstanceV2Impl` (7, 8, 9, 12, 13), `InstanceV2ReferenceImpl` (10, 11), `InstanceV2CompatImpl` (14) (`OngoingCallThreadLocalContext.mm:902-910`; `tgcalls:tgcalls/v2/InstanceV2Impl.cpp:2391-2397`, `InstanceV2ReferenceImpl.cpp:2580-2581`, `InstanceV2CompatImpl.cpp:2282`). The app offers all of them (`versionsWithIncludeReference` ignores its argument, mm 912-926; `AppDelegate.swift:1201`, `AccountContext.swift:910`). The Pluma keys act only when the server negotiates a version of `InstanceV2Impl` (iOS comment: 9.0.0 between native clients). Server check S4.
- macOS also reads Telegram's own `audio_dred` from the same JSON (`CallDredSettings.customParametersKey`, `CallDredSettings.swift:4`); no clash with Pluma's keys.
- The camera rate key (`video_fps`) acts on macOS (Desktop's note: `adaptVideoSource` drops frames on macOS, Desktop patch.py 4155-4160); the capture is the call's (`OngoingCallVideoCapturer`, `core:submodules/TelegramVoip/Sources/macOS/OngoingCallVideoCapturer.swift`).
- Screen keys: `screen_max_bitrate_kbps` acts in 1:1 calls (the screencast channel of `InstanceV2Impl`, macOS shares its screen in process). `screen_fps` and `screen_max_size_px` are read by Desktop (its tgcalls `desktop_capturer` and `platform/darwin/DesktopSharingCapturer.mm` edits, Desktop patch.py 4186-4196) but not by the iOS core patch; macOS compiles both `tgcalls/desktop_capturer` and `platform/darwin/DesktopSharingCapturer.mm`/`ScreenCaptureKitCapturer.mm` (`tgcalls:Package.swift` excludes neither; defines `TGCALLS_USE_SCREENCAPTUREKIT`). Decision D8.

## 11. Group J: end-to-end group calls (app side)

ADR 0060 / task 094; iOS `group calls end to end` 6123-7557. What is core and already applied by `patch_core` (read, not redesigned): `ConferenceCallE2EContext.swift` (report, reset, chain checks), `GroupCalls.swift` (forbidden, chain retries), `TelegramEngineCalls.swift` (`cachedGroupCallDisplayAsAvailablePeers` returns `[]`), `TdBinding.{h,mm}` (counters), tgcalls `group/GroupInstanceImpl.h`, `GroupInstanceCustomImpl.{h,cpp}` (`sendE2EStatus` over the data channel). What is app side on macOS (all in TelegramCallsCore/GroupCallScreenUI/TelegramVoip-macOS/tgcalls-macOS), with the iOS edit each mirrors:

J1. Every group call gets a key — `packages/GroupCallScreenUI/Sources/GroupCallScreenUI/GroupCallLaunch.swift`, count 1:
`    let keyPair: TelegramKeyPair? = isConference ? TelegramE2EEncryptionProviderImpl.shared.generateKeyPair() : nil\n` →
```swift
    // pluma: every group call is end-to-end (task 094, ADR 0060): a chat's call takes a key as a conference does.
    // With no key its frames are dropped (the dead encryption context of PresentationGroupCallImpl), never sent in clear.
    let keyPair: TelegramKeyPair? = TelegramE2EEncryptionProviderImpl.shared.generateKeyPair()
```
Mirrors iOS CALL_MANAGER edits (7078-7113). On macOS every join (chat panel, invite link, created or scheduled call) goes through `startGroupCall` (`GroupCallLaunch.swift:137-174`; `createVoiceChat` creates the call on the server first and then joins it with `initialCall`, 182-224), and `PresentationGroupCallImpl` makes the context at init `if let keyPair, let initialCall` (`PresentationGroupCall.swift:984-1005`). A call without `initialCall` cannot proceed (`requestCall` gets `nil`, 3296-3306), so iOS's `schedule()` context (`_SCHEDULED_CONTEXT`) has no macOS counterpart and is not needed. The other constructions: `PCallSession.swift:851-896` (1:1 → conference, has a key) and `packages/StoriesUI/Sources/StoriesUI/StoryViewerLoomLibrary.swift:1595-1606` (live stories, `keyPair: nil`; Pluma's server has none, ADR 0060 §4).

J2. Joined as oneself — same file, count 1: `invite: joinHash, joinAsPeerId: joinAs, initialInfo: initialInfo,` → `invite: joinHash, joinAsPeerId: context.peerId, initialInfo: initialInfo,` and a comment line before the `return GroupCallContext(` line (`    // pluma: a group call is joined as oneself only (task 094): the chain holds the account's key, the server refuses another join_as.\n`, anchor `    return GroupCallContext(call: PresentationGroupCallImpl(accountContext: context, initialCall: initial,` count 1). Mirrors iOS `joinAsPeerId: nil` (7108-7113). With the core's empty display-as list, `selectGroupCallJoiner` and `GroupCallDisplayAsController` already offer only the account (`packages/CallsUI/Sources/CallsUI/SelectGroupCallJoiner.swift:8-19`).

J3. **Conformance to the patched protocol (mandatory)** — `packages/TelegramCallsCore/Sources/TelegramCallsCore/PresentationGroupCall.swift`, count 1:
`    public func decrypt(message: Data, userId: Int64) -> Data? {\n        return self.call.decrypt(message, userId: userId)\n    }\n}\n` →
```swift
    public func decrypt(message: Data, userId: Int64) -> Data? {
        return self.call.decrypt(message, userId: userId)
    }

    // pluma: the state report and the checks of the self-healing rule (task 094).
    public func plumaTakeStatus() -> [String: Any] {
        return self.call.plumaTakeStatus()
    }

    public func plumaHeight() -> Int {
        return Int(self.call.plumaHeight())
    }

    public func plumaDecryptionStalled(window: Double) -> Bool {
        return self.call.plumaDecryptionStalled(window)
    }
}
```
Mirrors the iOS GROUP_CALL edit on its `ConferenceCallE2EContextStateImpl` (7238-7247, anchor `    func decrypt(message: Data, userId: Int64) -> Data? {`); the `TdCall` methods are the core TD_BINDING edits. The macOS anchor differs from iOS's (`public func`, closing brace).

J4. No frame unencrypted — same file:
- count 1: `        } else if self.isConference {\n            // Prevent non-encrypted conference calls\n            encryptionContext = OngoingGroupCallEncryptionContextImpl(e2eCall: Atomic(value: ConferenceCallE2EContext.ContextStateHolder()), channelId: 0)\n` → `        } else {\n            // pluma: no group call goes unencrypted (task 094); with no end-to-end context its frames are dropped.\n            encryptionContext = …channelId: 0)\n` (lines 1588-1591);
- count 1, the screen's context: `        } else if self.isConference {\n            encryptionContext = OngoingGroupCallEncryptionContextImpl(e2eCall: Atomic(value: ConferenceCallE2EContext.ContextStateHolder()), channelId: 1)\n` → same with `} else {` and the comment (3016-3018).
Mirrors iOS GROUP_CALL/GROUP_CALL_SCREENCAST "No frame goes unencrypted" (7195-7207).

J5. The custom engine — `packages/TelegramCallsCore/Sources/TelegramCallsCore/GroupCallEngineSelection.swift`, count 1:
`        return GroupCallEngineSelection(usesReferenceEngine: !appConfigCustomEngine)\n` → `        // pluma: always the custom engine: it reports the state of the call's encryption to the SFU (task 094).\n        return GroupCallEngineSelection(usesReferenceEngine: false)\n`.
`appConfigCustomEngine` stays a parameter (callers unchanged, `PresentationGroupCall.swift:1642-1645`). Mirrors iOS GROUP_CALL_ENGINE (7179-7194). The screen share follows (`shareUsesReferenceEngine`, 3029). The macOS bridge builds both (`core:…/macOS/GroupCallContext.swift:169`, `supportsReferenceEngine = true`; `OngoingCallThreadLocalContext.mm:1834-1836`).

J6. Rejoin on a failure, the report, the key that changes — same file:
- count 1: `    private let keyPair: TelegramKeyPair?\n` → `    private var keyPair: TelegramKeyPair? // pluma: a new one for a rejoin after a failure of the end-to-end state (task 094)\n` (924; the join reads `strongSelf.keyPair` at join time, 1738-1741). `e2eContext` stays `let` (no `schedule()` on macOS; `reset(keyPair:)` is a method of the context).
- count 1: `    private var leaving = false\n` → same plus `    private var plumaIsFailedDisposable: Disposable? // pluma: task 094\n    private var plumaE2EStatusDisposable: Disposable? // pluma: task 094\n    private var plumaE2ERejoinTimestamps: [Double] = [] // pluma: task 094\n    private var plumaE2ERejoinScheduled = false // pluma: task 094\n` (817).
- count 1: `    deinit {\n        self.joinDisposable.dispose()\n` → same plus `        self.plumaIsFailedDisposable?.dispose() // pluma: task 094\n        self.plumaE2EStatusDisposable?.dispose() // pluma: task 094\n` (1221-1222).
- count 1, the join block is the account's own: `                        let userId = strongSelf.joinAsPeerId.id._internalGetInt64Value()\n` → `                        let userId = strongSelf.accountContext.account.peerId.id._internalGetInt64Value() // pluma: as the end-to-end context's (task 094)\n` (1740; iOS 7208-7210).
- count 1, the report once the engine is there: `                self.genericCallContext = genericCallContext\n                media = .call(genericCallContext)\n` → same plus `                self.plumaForwardE2EStatus() // pluma: task 094\n` (1670; iOS 7211-7213).
- count 1, the failure (new on macOS, finding 3): `                self.temporaryParticipantsContext = nil\n                self.participantsContext = participantsContext\n                \n                if !self.didApplyInitialOutput {\n` (the established path, 2059-2063; the other assignment at 2461 is the scheduled path, which never joins) → insert after the assignment:
```swift
                // pluma: a failure of the end-to-end state rejoins the call with a new key (task 094, ADR 0060 §5);
                // upstream on macOS does not react and the call stays silent.
                self.plumaIsFailedDisposable?.dispose()
                self.plumaIsFailedDisposable = (participantsContext.isFailedEvent
                |> filter { $0 }
                |> deliverOnMainQueue).start(next: { [weak self] _ in
                    self?.plumaRejoinAfterE2EFailure()
                })
```
- count 1, the helpers, inserted before `    private func requestCall(movingFromBroadcastToRtc: Bool) {\n` (3280): iOS `plumaForwardE2EStatus`, `plumaRejoinAfterE2EFailure`, `plumaLeaveAfterE2EFailure` (patch.py 6266-6336) with three macOS adaptations: `genericCallContext` is an `OngoingGroupCallContext?`, not an enum (`guard let self, let callContext = self.genericCallContext else { return }`); signals start with `.start(next:)` as the file does; the notice is `CallsCoreHooks.shared.alert(self.accountContext.window, Localization.translate(key: "Pluma.GroupCall.EncryptionFailed", []))` (`CallsCoreHooks.alert`, `CallsCoreHooks.swift:28`; used at `PresentationGroupCall.swift:1856`; `translate(key:_:)`, `packages/Localization/Sources/Localization/LocalizableExtension.swift:130`) followed by `let _ = self.leave(terminateIfPossible: false).start()` (`leave`, 2829). The rejoin keeps iOS's rule verbatim: delays 0, 2, 5 s plus up to 1 s within 5 minutes, a fourth leaves with the notice; only from `.established` (`InternalState`, 562-566); `e2eContext.reset(keyPair:)` then `self.requestCall(movingFromBroadcastToRtc: false)`.

J7-J8. The report through the macOS bridge — `submodules/telegram-ios/submodules/TelegramVoip/Sources/macOS/GroupCallContext.swift` (finding 2). Both anchors are iOS's own texts and occur once in the macOS file (counted):
- `        func addExternalAudioData(data: Data) {\n            self.context.addExternalAudioData(data)\n        }\n` (1068-1070) → plus `\n        // pluma: task 094\n        func sendE2EStatus(_ takeStatus: @escaping () -> String?) {\n            self.context.sendE2EStatus(takeStatus)\n        }\n`;
- `    public func addExternalAudioData(data: Data) {\n        self.impl.with { impl in\n            impl.addExternalAudioData(data: data)\n        }\n    }\n` (1317-1321) → plus the iOS public `sendE2EStatus` (patch.py 7369-7383).
This file is under `CORE_DIRS`; it belongs in the macOS patch because the iOS patch does not know it. Alternatively the iOS core mode could add the macOS file to its edits (decision D9).

J9. The macOS wrapper of tgcalls — `submodules/tgcalls/macos/PublicHeaders/TgVoipWebrtc/OngoingCallThreadLocalContext.h`, count 1: `- (void)getStats:(void (^ _Nonnull)(OngoingGroupCallStats * _Nonnull))completion;\n` → `- (void)sendE2EStatus:(NSString * _Nullable (^ _Nonnull)(void))takeStatus; // pluma: task 094\n\n` + upstream line (450); and `submodules/tgcalls/macos/Sources/OngoingCallThreadLocalContext.mm`, count 1: `- (void)getStats:(void (^ _Nonnull)(OngoingGroupCallStats * _Nonnull))completion {\n` → the iOS `sendE2EStatus` implementation (patch.py 7388-7396) + upstream line (2146). `_instance` is `std::unique_ptr<tgcalls::GroupInstanceInterface>` (1514), whose `sendE2EStatus` the core patch declares (iOS GROUP_INSTANCE, 7397-7401).

J10. The key's emoji in every group call — the Loom group call screen gates the key pill and its overlay on `isConference` (`calls.groupcall.loom:980, 993-1000, 1007, 1017, 1030, 1058`; the emoji come from `call.e2eEncryptionKeyHash`, `GroupCallLoomLibrary.swift:1850, 3421-3423`, i.e. whenever there is a context). Mirrors iOS VIDEO_CHAT_SCREEN (7248-7260). `isConference` also drives invitations (91-92, 645-646), which stay. Edits (each counted 1):
- `packages/GroupCallScreenUI/Sources/GroupCallScreenUI/GroupCallLoomLibrary.swift`: `            "isConference": .bool(state.isConference),\n` → same plus `            "showsEncryptionKey": .bool(state.isConference || state.encryptionKeyEmoji != nil), // pluma: the key of every group call (task 094)\n`; `        let conferenceKeyTitleWidth = state.isConference && state.showConferenceKey\n` → `        let conferenceKeyTitleWidth = (state.isConference || state.encryptionKeyEmoji != nil) && state.showConferenceKey // pluma: task 094\n`.
- `packages/GroupCallScreenUI/Sources/GroupCallScreenUI/Loom/calls.groupcall.loom`: `    "isConference": false,\n` → same plus `    "showsEncryptionKey": false,\n`; and `data.isConference` → `data.showsEncryptionKey` in exactly these anchors: `                        if data.isConference && !showSidebar && !data.showConferenceKey {\n`; `                            if data.isConference {\n                                ZStack(alignment: .top) {\n`; `ParticipantsList(viewportHeight: height - (data.isConference ? 95 : 59))`; `                    if data.isConference {\n                        Spacer().frame(height: 40)\n`; `let extra = (data.isConference ? 40 : 0)`; `        if data.isConference && !fullscreenVideo && !data.showConferenceKey {\n`; `        if data.isConference && data.showConferenceKey {\n`. No comment syntax was found in any `.loom` file (none in `calls.groupcall.loom`, `prelude.loom`), so the reason goes into patch.py.

J11. Strings: key `Pluma.GroupCall.EncryptionFailed`, English "Couldn't restore end-to-end encryption, so you left the call. Try joining again." (iOS GROUP_CALL_STRINGS). Add to `Telegram-Mac/en.lproj/Localizable.strings` and the seven other bundled `*.lproj` (`de es it nl pt-BR ru uk`), values from the server's `pkg/langpack/own.json` entry of the same key (it exists for the `ios` pack with every language, own.json:973). Server work S2 adds it to the `macos` pack.

## 12. Group K: RTMP streams, live stories, recording

ADR 0060 §4 (iOS 6201-6209, edits from 7463): no entry to an RTMP stream or a live story, no entry to start a recording; a recording that is on still shows.

K1. "Start With..." (RTMP) in the create-call sheet — `packages/CallsUI/Sources/CallsUI/GroupCallDisplayAsController.swift`, count 1: `    let meta: [String: Value] = isCreator ? ["cancelButton": .string("DisplayMeAs.StartWith")] : [:]\n` → `    // pluma: no "Start With..." for an RTMP stream: the server serves none (ADR 0060 §4).\n    let meta: [String: Value] = [:]\n`. Without `cancelButton` the modal has one button and never sends `cancel` (`packages/InputDataUI/Sources/InputDataUI/LoomScreens.swift:46-60`), and `on cancel()` is what calls `calls.startRTMP` (`packages/CallsUI/Sources/CallsUI/Loom/calls.displayas.loom:94-99`).

K2. Defence in depth — `packages/CallsUI/Sources/CallsUI/GroupCallDisplayAsLoomLibrary.swift`, count 1, the whole action from `        libraries.implementAction("calls.startRTMP") { args, call in\n` to its closing `        }\n` before `        return libraries\n` (105-116) → 
```swift
        libraries.implementAction("calls.startRTMP") { args, call in
            // pluma: no RTMP stream (ADR 0060 §4): the setup screen does not open and the caller hears so.
            guard args.count >= 2 else { return }
            let event = args[0].text
            if !event.isEmpty {
                call.send(event, [.bool(false)])
            }
        }
```

K3. Stream key in the call settings — `packages/GroupCallScreenUI/Sources/GroupCallScreenUI/GroupCallSettingsLoomLibrary.swift`, count 1: the block `        if let peerId = call.peerId, let peer = call.peer, peer.groupAccess.isCreator {\n            credentials.set(.single(nil) |> then(call.engine.calls.getGroupCallStreamCredentials(…)\n                |> map(Optional.init)\n                |> `catch` { _ -> Signal<GroupCallStreamCredentials?, NoError> in .single(nil) }))\n        }\n` (124-128) → `        // pluma: no RTMP credentials (ADR 0060 §4): the stream key rows stay hidden (calls.groupsettings.loom 378-386).\n`. Mirrors iOS `_STREAM_KEY_OLD` (no stream key in a stream's menu).

K4. Starting a recording — same file, count 1: `            "recordable": .bool(call.canManageCall && call.scheduleTimestamp == nil && peer != nil && state.peer != nil),\n` → `            // pluma: the server does not record a call (ADR 0060 §4): the recorder shows only while a recording is on, to stop it.\n            "recordable": .bool(call.canManageCall && call.recordingStartTimestamp != nil && call.scheduleTimestamp == nil && peer != nil && state.peer != nil),\n` (78; gates the record section, `calls.groupsettings.loom:301-316`). Mirrors iOS `_NO_RECORDING` (7052).

K5. Live stories: the Mac app has no way to start one (no such entry in StoriesUI; it only watches, `StoryViewerLoomLibrary.swift:1593-1606`). No edit. `calls.rtmpstart.loom` and `RTMPStartLoomLibrary.swift` stay registered but unreachable after K1-K2 (as iOS leaves the rest of the code).

## 13. Group L: screen sharing

- macOS shares its screen inside the app through tgcalls (`TGCALLS_USE_SCREENCAPTUREKIT`, `tgcalls:Package.swift`; picker `packages/CallsUI/Sources/CallsUI/DesktopCapturer*.swift`); there is no broadcast extension, so iOS's "screen never from the broadcast extension" edits have no macOS counterpart.
- Group calls: the screen is a second `OngoingGroupCallContext` with its own encryption context on channel 1 (`PresentationGroupCall.swift:2993-3086`), encrypted after J4 and on the custom engine after J5. Joined as screencast through the core's `joinGroupCallAsScreencast` (3060).
- 1:1 calls: the screencast channel of `InstanceV2Impl`; `screen_max_bitrate_kbps` applies (group I).

## 14. Completeness of the core patch's tgcalls edits for the macOS call paths

| core edit (iOS name) | file in the macOS tree | compiled on macOS | effect on macOS |
|---|---|---|---|
| call quality (CALL_ENGINE, CALL_CAPTURE, CALL_CAPTURE_HEADER) | `submodules/tgcalls/tgcalls/v2/InstanceV2Impl.cpp`, `VideoCaptureInterfaceImpl.{h,cpp}` | yes (TgVoipWebrtc target `path: "."`, not excluded) | complete for versions 7, 8, 9, 12, 13; nothing for 10, 11, 14, as on iOS |
| E2E report in the engine (GROUP_INSTANCE, GROUP_INSTANCE_CUSTOM*) | `submodules/tgcalls/tgcalls/group/GroupInstanceImpl.h`, `GroupInstanceCustomImpl.{h,cpp}` | yes | complete once J5 forces the custom engine |
| E2E report in the Objective-C bridge (CALL_CONTEXT_HEADER, CALL_CONTEXT) | iOS-only `TgVoipWebrtc/{PublicHeaders,Sources}` | **no** | missing: J9 on `submodules/tgcalls/macos/…` |
| E2E report in Swift (GROUP_CALL_CONTEXT) | `TelegramVoip/Sources/GroupCallContext.swift` | **no** (excluded) | missing: J7-J8 on `Sources/macOS/GroupCallContext.swift` |
| TdCall counters (TD_BINDING) | `submodules/telegram-ios/third-party/td/TdBinding` | yes (`packages/TelegramCallsCore/Package.swift:39`) | complete; needs J3 |
| `TurnCustomizerImpl.cpp` "Telegram " | `submodules/tgcalls/tgcalls/TurnCustomizerImpl.cpp` | yes | iOS only counts it (CODE_TELEGRAM 552-555); never shown |

`OngoingCallThreadLocalContext.mm` of macOS also has one "Telegram" literal the iOS patch counts (CODE_TELEGRAM 556-557); not in this area.

## 15. Checks to add to `ci/patch.py` (verify step)

Mirroring iOS `verify_*` of the same sections, each failing the build on an upstream change:

1. Palettes: after A1-A4, `basicAccent == accentList[0]` in Day Classic and Tinted night (and no message colours on Day Classic's first swatch); none of `2481cc 2ea6ff 0088ff 4ba3e2 4c91c7 3ca7fe 62bcf9 68a8e2 6b93ff 72d5fd 2a9ef1 53edd6 28c9b7 9de3ff 6cc2ff 8bffee 6af1e2` left inside the four patched blocks.
2. Identity: the seven `defaultSingleColors` are Telegram's with 4 and 5 Pluma's; `darkColors` holds Pluma's 4 and 5; `colors.get(value, dark: isDark)` present; no `return PeerNameColors.defaultSingleColors[5]!` alone (iOS `verify_identity`).
3. Verified badge: the four `generateDialogVerify*(` calls in `Appearance.swift` take the palette's accent (iOS `verify_verified_badge`).
4. Premium: none of iOS PREMIUM_SHADES' Telegram colours (plus the macOS-only ones of F4) left in the files of F1-F4 (iOS `verify_premium_colors`).
5. Call colours: every hex literal in `packages/{PrivateCallScreen,CallsUI,GroupCallScreenUI,TelegramCallsCore,CallVideoLayer}` (non-test) is Pluma's, a grey/white/black, or the kept `63da6e` of `call.peer.loom`; the background is Pluma's four sets in order (iOS `verify_call_colors`).
6. Group calls: `generateKeyPair()` unconditional in `startGroupCall`; no `} else if self.isConference {` before an encryption context; `usesReferenceEngine: false` the only result of `resolve`; `sendE2EStatus` present in the macOS Swift bridge and the macOS ObjC wrapper; `plumaTakeStatus` in `ConferenceCallE2EContextStateImpl`; `isFailedEvent` subscribed; `showsEncryptionKey` in the record and the seven loom sites; no `cancelButton` in `GroupCallDisplayAsController`; no `getGroupCallStreamCredentials` in `GroupCallSettingsLoomLibrary.swift`.

Tests (definition of done for the port, to be written with the change): unit tests in `packages/ColorPalette/Tests` (palette values, first swatch = bare palette, `onFillColor(#9DBB9F) == #131513`), `packages/TelegramCallsCore/Tests` (engine selection always custom; rejoin timing as iOS's tests), `packages/PrivateCallScreen/Tests` (existing tests follow `colorSets_fallback`); patch.py tests like the iOS ones (each anchor and count); an end-to-end group call Mac ↔ iOS/Desktop/Android through the SFU with the PlumaE2EStatus seen on the server (ADR 0060 §5), and a forced failure that rejoins. TESTING-BACKLOG entries per the owner's rule.

## 16. Owner decisions needed

- **D1. Default chat background.** macOS draws, like Desktop, a bundled pattern over a four-point gradient, so this spec follows Desktop (Web K's sage gradient, the pattern stays; shown only in bubble mode, which is off by default). The alternative is iOS's plain colour (`.color` white / #131513). Recommendation: Desktop's, since the picture is in the app and the Mac app is Desktop's sibling on the same machine.
- **D2. Day Classic's outgoing bubble:** iOS's gradient #E3EAE2→#D5E1D4 (chosen here) or Desktop's solid #E3EAE2.
- **D3. The legacy seven name colours** (admin log, mention list): the table has light blue and blue and no pink; both become sage shades (#4F6E52/#3F5E42 light, #9DBB9F/#B2CEB4 dark), so the two slots look alike. Alternative: give slot 6 Telegram's pink to match the modern table (changes upstream's legacy mapping).
- **D4. Day, Night and System themes.** Day and Night get only the accent family and identity colours (their greys stay: Night keeps its purple-grey); System follows the macOS accent. Recommendation: as specified; the defaults are Day Classic and the tinted night. Say if Night should become graphite too.
- **D5. Dark name colours in dark themes.** Upstream macOS shows the light name colours in dark themes; edit P3 makes it use the dark ones (needed for Pluma's sage to read), which also changes the server's colours 7+ to their dark variants, as Telegram's iOS app shows them.
- **D6. Premium star textures** (`Resources/premium/*.jpg/png`, `star2.scn`) stay Telegram's blue-violet; only the sparkles are recoloured. iOS keeps its textures too. Repainting them is image work.
- **D7. Fourth call background set** (a 1:1 call turned conference): proposed graphite `131513 1B1E1B 232623 2C3A2D`; variant A defines three states only.
- **D8. Screen sharing quality keys** `screen_fps`, `screen_max_size_px`: Desktop reads them in tgcalls' desktop capturer, iOS does not. macOS compiles the same desktop capturer files; porting Desktop's tgcalls edits is possible. Recommendation: not in the first build (as iOS), task later.
- **D9. Where the macOS bridge edits live** (J7-J9): in pluma-macos `APP_EDITS` (this spec) or added to the iOS patch's core mode, which already writes under `submodules/TelegramVoip/` and maps tgcalls. Recommendation: pluma-macos, so the iOS patch stays about iOS.
- **D10. Loom overrides.** The `.loom` edits (C, F3, G, H9, H15-H17, H20, J10) hold only if signed Loom overrides from the update channel are off or Pluma's own (finding 6). This is decided in the updates area; this area depends on it.
- **D11. Hidden Space widget tint** (G19) only if Hidden Space ships.
- **D12. Selected chat row in the tinted night:** #7FA082 with dark text (chosen, because macOS couples the row's text to the accent) or Desktop's #2C3A2D, which would need the row's text colour decoupled (more edits in `ColorPalette`).

## 17. Server work

- **S1.** Language pack: add `Pluma.GroupCall.EncryptionFailed` to the `macos` pack (`pkg/langpack/own.json` has it for `ios` at 973; `Packs` includes `macos`, `pkg/langpack/model.go:46`).
- **S2.** Calls: confirm the version the server chooses in `phone.requestCall`/`acceptCall` when one side is a Mac. The Mac offers 7-14 (group I); the task-077 keys act only on `InstanceV2Impl` versions (7, 8, 9, 12, 13). If the server ever picks 10, 11 or 14 the call ignores Pluma's quality.
- **S3.** Peer colours: if the server answers `help.getPeerColors` with values, those override the client tables; they must carry Pluma's sage and teal for 4 and 5 with dark variants, as the core static map does, or the Mac (and iOS) show the server's.
- **S4.** SFU: the PlumaE2EStatus v1 from macOS is the same contract (the report is built in the shared core); no change expected, but the first Mac call must be checked in the SFU's diagnostics.
- **S5.** App config: nothing needed for `ios_calls_group_custom_impl` after J5; `group_call_dred_loss` and `audio_dred` (Telegram's Opus DRED keys the Mac reads) are absent on Pluma, so DRED stays off; a separate decision if wanted.

## 18. Not verified

- Nothing was built or run. Swift/ObjC correctness of the replacements (types, imports, warnings; whether the macOS packages build with warnings as errors, e.g. the now-unused `joinAs`, `isCreator`, `appConfigCustomEngine` parameters) is from reading only.
- The core API the J-edits call (`plumaStatusReportRequests`, `plumaTakeStatusReport()`, `reset(keyPair:)`, `TdCall.plumaTakeStatus/plumaHeight/plumaDecryptionStalled`) is taken from the iOS patch text, not from a patched and compiled core.
- That `isFailedEvent` of a new participants context fires again after `reset` (iOS's comment says the next participants context sees the failure again; not traced in the core).
- Loom language details: that a `.loom` state record accepts a new field and that the language has no comments (no comment found in any `.loom`; the Loom engine source, `packages/Loom`, is an empty submodule here).
- Contrast and look of the palettes on screen (no screenshots); in particular Tinted night's derived colours (`elevatedBackground`, selection) and the Loom tokens computed from them.
- Pictures in Telegram's colours that code tints only partly or not at all (asset catalogs `Telegram-Mac/Assets.xcassets`, `Resources/premium`); not searched image by image.
- Behaviour of `withAccentColor` for the other (Telegram) accents in the patched tinted night: they still derive blue-tinted backgrounds from their own hue, as upstream.
- The legacy `peerName(_:)` table's reach beyond the two callers found.
