# Independent check of `macos-visual.md` (colours and calls)

Checked against `~/pluma-work/reference-236/macos` (098396da), `macos-core` (4334a025, pristine: `git status` clean, no Pluma edits) and `macos-tgcalls` (b676377). Every count below was taken with `python3 -I -c` / a script calling `str.count` on the real file (scripts in the session scratchpad only). Where a table row is applied inside a palette block, the rows were applied in order and each count re-taken on the block as it stands at that moment, and also on the original block: both agree for every row.

## 1. Summary

- Anchors counted: about 320 (A1-A4 170 rows, header, A5, B 8, C 4, P1-P4, F1-F3 16, F4 35 hex + 7 fraction literals, F5 2, G1-G19, H1-H20 incl. the four background sets in two files, J1-J10 28, K1-K4 incl. the full K2/K3 blocks).
- **No anchor has a wrong count.** Every exact text the spec gives occurs the stated number of times.
- Not verbatim (cannot be used by `Tree.replace` as written): F4's five fraction shorthands (`0.937,0.412,0.133` etc. occur 0 times), K2 ("the whole action from … to its closing"), K3 (contains `…`), J4's replacement (contains `…`). Exact texts in §3.
- One edit is functionally wrong (A5, the text on Night's sage never changes), one verify check fails on the patched tree (§15.6 `getGroupCallStreamCredentials`), two edits break existing upstream unit tests the spec does not mention (J5, A5/J10), and there are missed places: two Night palette fields, the dark name colours of most callers, the unseen-story ring, the default file icon, the group-call video area under the key pill, `reconnect(as:)`, the Loom `badgeOnAccent` token, and a few low-priority defaults.

## 2. Wrong claims

### W1. A5 does nothing: `onFillColor(#9DBB9F)` is white, not black

Spec §2 ("On #9DBB9F it is black (edit A5 makes it the palette's #131513)") and A5 put the Pluma colour inside the black branch. The function (`packages/ColorPalette/Sources/ColorPalette/ColorPalette.swift:897-903`) returns black only when `onWhite < 45 && onBlack > onWhite + 15`. With the file's own APCA (`apcaLuminance`/`apcaContrast`, ColorPalette.swift:2551-2568) recomputed for #9DBB9F: onWhite = 45.5, onBlack = 63.0, so the result is **white** (45.5 is not < 45). The margin is 0.5 and the input goes through `usingColorSpace(.sRGB)` from a deviceRGB colour, so the branch is not even stable across displays. For reference: #5B7A5E → white (78.6/30.9), #7FA082 → white, #B2CEB4 → black.

Consequences: the verified badge's check (`Appearance.swift:1311-1313`, `palette.onFillColor(palette.basicAccent)`), `underSelectedColor`, `listSelectionText` and the selected-row text in Tinted night and Night stay white; the note in A1-A4 "night #7FA082 because the text on it is … black/#131513" is wrong for the same reason.

Corrected A5 (count 1, counted):

- File: `packages/ColorPalette/Sources/ColorPalette/ColorPalette.swift`
- Upstream:
```
        let onBlack = abs(apcaContrast(text: black, background: fill))
        return onWhite < 45 && onBlack > onWhite + 15 ? black : white
```
- Replacement:
```
        let onBlack = abs(apcaContrast(text: black, background: fill))
        // pluma: the palette's #131513 on Night's sage #9DBB9F, as its text, not white or black (task 017).
        if fill.rgb == 0x9dbb9f {
            return NSColor(0x131513)
        }
        return onWhite < 45 && onBlack > onWhite + 15 ? black : white
```
`fill.rgb` reads deviceRGB components (`Colors.swift:438-448`) and `NSColor(0x9dbb9f)` is made in deviceRGB (`Colors.swift:57-61, 414-416`); `UInt32((v/255)*255) == v` for every byte value (checked), so the comparison is exact.

**Breaks an upstream test:** `packages/ColorPalette/Tests/ColorPaletteTests/MonochromePaletteTests.swift:89-91` asserts `underSelectedColor.argb == 0xffffffff` for `whitePalette, dayClassicPalette, nightAccentPalette, darkPalette`. After the corrected A5 that is false for `nightAccentPalette` and `darkPalette` (#131513). The patch must change the test (count 1, counted):
```
        for palette in [whitePalette, dayClassicPalette, nightAccentPalette, darkPalette] {
            XCTAssertEqual(palette.underSelectedColor.argb, 0xffffffff, palette.name)
        }
```
→ keep the loop for `[whitePalette, dayClassicPalette]` and add `for palette in [nightAccentPalette, darkPalette] { XCTAssertEqual(palette.underSelectedColor.argb, 0xff131513, palette.name) }` with a `// pluma:` comment. (If the patch policy is not to edit upstream tests, the alternative is to accept white text, which contradicts iOS NIGHT_SAGE_TEXT, iOS patch.py 3549-3553.)

### W2. Verify check §15.6 fails on the patched tree

"no `getGroupCallStreamCredentials` in `GroupCallSettingsLoomLibrary.swift`": the file has it **twice** (counted 2): line 125 (removed by K3) and line 249 in `groupcall.revokeKey`. After K3 the second remains, so the check raises. Either the check becomes "count 1, inside `groupcall.revokeKey`" or K3 also neutralises `revokeKey` (unreachable once `credentials` is never set, since `calls.groupsettings.loom:125,142,378` gate the rows on `call.credentials != nil`). Recommended: change the check; leave `revokeKey`.

### W3. J5 breaks upstream tests that the spec does not mention

`packages/TelegramCallsCore/Tests/TelegramCallsCoreTests/GroupCallEngineSelectionTests.swift` asserts the reference engine by default: `testDefaultIsReference` (13-16), the `XCTAssertTrue(... .usesReferenceEngine)` lines of `testTheKillswitchFromTheServerSelectsCustom` (21-23), `XCTAssertTrue(selection(nil).shareUsesReferenceEngine)` (31) and `XCTAssertTrue(selection(nil).buildsReferenceEngine(bridgeSupportsReferenceEngine: true))` (37). All fail after J5. The spec's "tests (definition of done)" asks for new tests but must also say these are rewritten (custom engine in every case; stream unchanged).

### W4. J10 breaks upstream Loom flow tests as designed

`packages/LoomTelegram/Tests/LoomTelegramTests/GroupCallFlowTests.swift` pushes `"isConference": .bool(true)` and expects the key pill/overlay (418, 560, 585 `("showConferenceKey", "conference-key-backdrop")`, 824, 853, 883-884, 1075); `LoomTelegramUITests/GroupCallVideoScrollTests.swift:36, 67, 115` likewise. With J10's `data.isConference` → `data.showsEncryptionKey`, those records lack `showsEncryptionKey` and the key UI disappears. Fix that keeps upstream tests valid and the same behaviour: in the seven `.loom` anchors replace `data.isConference` by `(data.isConference || data.showsEncryptionKey)` instead of by `data.showsEncryptionKey`, and in the Swift record send `"showsEncryptionKey": .bool(state.encryptionKeyEmoji != nil)`. Exact anchors are J10's (all counted 1).

### W5. Smaller inaccuracies

- J11 says "Server work S2 adds it to the `macos` pack"; the language-pack item is S1 (S2 is the call version).
- §18 lists "the now-unused `joinAs`, `isCreator`, `appConfigCustomEngine` parameters" as a warnings risk: Swift does not warn on unused function parameters, so this is not a risk.
- §9 "the scan of these trees found exactly the literals above: 35 distinct values, all classified": the call trees also hold `#748391@0.2` (`call.peer.loom:208`, a blue-grey shimmer), `0x121212`, `0x111111` and alpha whites/blacks (`#00000099`, `#ffffff1a` …). The verify step (§15.5) must list them as greys explicitly, as iOS CALL_GREYS does, or it fails.
- §14 row "TdCall counters … complete; needs J3": correct, but the same core patch also changes `TelegramEngineCalls.sendConferenceCallBroadcast` to `Signal<Bool, NoError>` and adds `RemoveGroupCallBlockchainParticipantsResult.forbidden`; checked that no macOS app file calls or switches on either (grep: no hits), so nothing more breaks. Worth stating.

Everything else checked holds: findings 1-6 of §0 (the conformer at `PresentationGroupCall.swift:69-121`; `TgVoipWebrtc` taken from `../../../tgcalls` by `core:TelegramVoip/Package.swift` and from `../../submodules/tgcalls` by `TelegramCallsCore/Package.swift:38`, no package or pbxproj refers to `telegram-ios/submodules/TgVoipWebrtc`; `GroupCallContext.swift`/`OngoingCallContext.swift` excluded, `Sources/macOS/GroupCallContext.swift` compiled; no `isFailed` in macOS `PresentationGroupCall.swift`; `resolve` returns `!appConfigCustomEngine`; `LoomTheme.telegram` maps every token from `ColorPalette`; `darkAppearance` is `nightAccentPalette` in a light theme), the ThemeSettings default (dayClassic, nightAccent, `bubbled: false`), `hasWallpaper` false when not bubbled, tgcalls version lists (7,8,9,12,13 / 10,11 / 14), `customParameters` reaching `Descriptor.config` (mm 1009-1030), the macOS wrapper's `_instance` type (mm 1514), `TGCALLS_USE_SCREENCAPTUREKIT`, the iOS section line numbers (3527, 4557, 4762, 5659, 6123, 7559, 7715, 8045), the Premium shade mapping against iOS PREMIUM_SHADES (8073-8083), the call sets against `project-call-background.md` and iOS CALL_COLORS. `TelegramThemeHooks` (H13/H14) is imported through `TelegramTheme` in both files; `GroupCallUIState.encryptionKeyEmoji` exists (GroupCallLoomLibrary.swift:751, 3421-3454); `PresentationGroupCallState.recordingStartTimestamp` exists (K4); `CallsCoreHooks.alert(Window, String)` and `accountContext.window` (used at PresentationGroupCall.swift:1856); `translate(key:_:)` (LocalizableExtension.swift:130); `NSColor(rgb:)` in `PremiumStarSceneView.swift` resolves through `LoomNative` as in `Star_GoldenStar.swift` with the same imports.

## 3. Non-verbatim anchors, corrected

### F4 fractions — `packages/PremiumUI/Sources/PremiumUI/PremiumBoardingValues.swift` (each counted 1)

| upstream (exact) | replacement |
|---|---|
| `NSColor(red: 0.937, green: 0.412, blue: 0.133, alpha: 1)` | `NSColor(rgb: 0x3A4A3C)` |
| `NSColor(red: 0.914, green: 0.365, blue: 0.267, alpha: 1)` | `NSColor(rgb: 0x3A4A3C)` |
| `NSColor(red: 0.949, green: 0.51, blue: 0.165, alpha: 1)` | `NSColor(rgb: 0x3A4A3C)` |
| `NSColor(red: 0.906, green: 0.584, blue: 0.098, alpha: 1)` | `NSColor(rgb: 0x3A4A3C)` |
| `NSColor(red: 0.404, green: 0.42, blue: 1, alpha: 1)` | `NSColor(rgb: 0x6F8F72)` |

(The first two of `businessGradient`, `NSColor(red: 0, green: 0.478, blue: 1, alpha: 1)` and `NSColor(red: 0.675, green: 0.392, blue: 0.953, alpha: 1)`, are verbatim in the spec; counted 1 each.)

### K2 — `packages/CallsUI/Sources/CallsUI/GroupCallDisplayAsLoomLibrary.swift`, count 1 (counted)

Upstream:
```
        libraries.implementAction("calls.startRTMP") { args, call in
            guard args.count >= 2 else { return }
            let event = args[0].text
            let scheduleDate = args[1].asDouble.map { Date(timeIntervalSince1970: $0) }
            let opened = LoomScreens.open("calls.rtmpstart", context: context, state: ["peerId": .int(Int(peerId.toInt64()))], presentation: .modal, onResult: { result in
                guard result == .bool(true) else { return }
                completion(peerId, scheduleDate, true)
            }) != nil
            if !event.isEmpty {
                call.send(event, [.bool(opened)])
            }
        }
```
Replacement: as in the spec. Sending `false` is handled by `calls.displayas.loom:101-106` (`on rtmpOpened(opened)` only resets `openingRTMP`).

### K3 — `packages/GroupCallScreenUI/Sources/GroupCallScreenUI/GroupCallSettingsLoomLibrary.swift`, count 1 (counted)

Upstream:
```
        if let peerId = call.peerId, let peer = call.peer, peer.groupAccess.isCreator {
            credentials.set(.single(nil) |> then(call.engine.calls.getGroupCallStreamCredentials(peerId: .init(peerId.toInt64()), isLiveStream: false, revokePreviousCredentials: false)
                |> map(Optional.init)
                |> `catch` { _ -> Signal<GroupCallStreamCredentials?, NoError> in .single(nil) }))
        }
```
Replacement: the spec's comment line. (See W2 for the verify check.)

### J4 replacements written out (`packages/TelegramCallsCore/Sources/TelegramCallsCore/PresentationGroupCall.swift`, each anchor counted 1)

```
        } else {
            // pluma: no group call goes unencrypted (task 094); with no end-to-end context its frames are dropped.
            encryptionContext = OngoingGroupCallEncryptionContextImpl(e2eCall: Atomic(value: ConferenceCallE2EContext.ContextStateHolder()), channelId: 0)
```
and the same with `channelId: 1` for the screen's anchor.

## 4. Missed places (complete edit specs)

### M1. Night (`darkPalette`): two blues left (add to A4)

Inside the A4 block (counted on the block, each 1; the leading spaces and the space before the colon are upstream's):

| upstream (in the block) | replacement | why |
|---|---|---|
| `bubbleBackgroundHighlight_outgoing : NSColor(0x2A5A90)` | `bubbleBackgroundHighlight_outgoing : NSColor(0x36473a)` | the highlight of an outgoing bubble; A4 makes the bubble #2C3A2D, a blue highlight on it is Telegram's; same value as A2 row 76 |
| `revealAction_accent_background: NSColor(0x1A5CA0)` | `revealAction_accent_background: NSColor(0x4f6e52)` | the accent swipe action; same value as A2 row 80 |

A scan of the four patched blocks after A1-A4 for saturated blues (hue 0.5-0.75) found only these two besides the violet identity colour and the non-default accent swatches; Night's greys (#8699A3, #292B36) are the D4 decision. Also add `2a5a90`, `1a5ca0` to verify check 1.

### M2. Dark name colours: P3 reaches only one caller of `get`

P3 changes `PeerColor.nameColors(_:isDark:)`, but most name colours go straight through `PeerNameColors.get(_:)` with its default `dark: false` (`packages/TelegramTheme/Sources/TelegramTheme/CoreTypeExtensions.swift:22`): the authors' names in the chat (`ChatUI/ChatCompactChrome.swift:422, 491, 520`, `ChatCompactTextItem.swift:1758`, `ChatCompactListChrome.swift:151`, `ChatCompactStickerRow.swift:208`), reply and link-preview colours (`TelegramTheme/ChatPresentationUtils.swift:395, 419`), the input's own colour (`ChatUI/ChatInputView.swift:1051`, `PreviewSenderUI/PreviewSenderLoomLibrary.swift:1366`), stories (`StoriesUI/StoryInput.swift:135`, `StoryChromeCaption.swift:60`), giveaways (`ChatCompactGiveawayCard.swift:120`, `ChatLoomDrawnGiveaway.swift:143`), the colour picker (`TelegramChatColorsItems.swift:134`). With P1/P2 alone Pluma's #4F6E52 sage name shows on #131513 in Tinted night in all these.

Edit P5 — `packages/TelegramTheme/Sources/TelegramTheme/CoreTypeExtensions.swift`, count 1 (counted):
```
    func get(_ color: PeerNameColor, dark: Bool = false) -> Colors {
```
→
```
    // pluma: dark themes take the dark name colours, as Telegram's iOS app does (task 017).
    func get(_ color: PeerNameColor, dark: Bool = theme.colors.isDark) -> Colors {
```
`theme` is public in the same module (`AppearanceGlobal.swift:30`), and both files are compiled into `TelegramThemeShare` too (symlinks), so the default argument resolves in both. No caller passes `dark:` explicitly (grep `\.get([^)]*, dark:`: none). P3 then becomes redundant but harmless; keep it for clarity or drop it. Same decision D5 applies. Verify check 2 should look for `dark: Bool = theme.colors.isDark`.

### M3. The ring of an unseen story (iOS `storyUnseenColors`, iOS patch.py 3587-3588, 7744-7760)

macOS draws Telegram's green-blue ring `#34C76F → #3DA1FD` from literals, not from the palette. iOS turns it into `0x9dbb9f`/`0x4f6e52` outside the themes (`_STORY_UNSEEN`, 7760). Recolour by literal (counts per file, counted):

| file | `NSColor(rgb: 0x34C76F)` | `NSColor(rgb: 0x3DA1FD)` |
|---|---|---|
| `packages/AvatarUI/Sources/AvatarUI/AvatarStoryIndicatorComponent.swift` (178, 503-504; `AvatarUIShare/` copy is a symlink) | 2 | 2 |
| `packages/ChatUI/Sources/ChatUI/ChatHeaderTitlePartsLoom.swift` (407, 420) | 2 | 2 |
| `packages/ChatUI/Sources/ChatUI/ChatCompactStoryMentionItem.swift` (57) | 1 | 1 |
| `packages/PeerInfoUI/Sources/PeerInfoUI/PeerInfoHeadRingLoomLibrary.swift` (14) | 1 | 1 |

Replacements: `NSColor(rgb: 0x34C76F)` → `NSColor(rgb: 0x9dbb9f)`, `NSColor(rgb: 0x3DA1FD)` → `NSColor(rgb: 0x4f6e52)` (iOS `_STORY_UNSEEN`). The close-friends green (`0x7CD636/0x26B470`) and the live red stay (semantic). Also `packages/StatisticsUI/Sources/StatisticsUI/Loom/channel.statistics.loom`, count 1: `["#3da1fd", "#34c76f"]` → `["#4f6e52", "#9dbb9f"]` (a story in the statistics list, same ring; order kept as upstream's). Add `3da1fd`, `34c76f` to the TELEGRAM_BLUES-like check.

### M4. The icon of a file of no known extension (iOS `_FILE_ICON_BLUE`, iOS patch.py 7735-7737, 7761-7762)

`packages/TelegramMediaUtils/Sources/TelegramMediaUtils/FileExtensionThumbnail.swift`, count 1 (counted):
```
private let blueColors: (UInt32, UInt32) = (0x60b0e8, 0x4597d1)
```
→
```
private let blueColors: (UInt32, UInt32) = (0x9dbb9f, 0x5b7a5e) // pluma: sage, as Telegram's blue file icon on iOS (task 118)
```
`blueColors` is only the default for unmapped extensions (line 96 of the file, the only use besides its definition).

### M5. The video area under the key pill (J10 is incomplete)

`GroupCallLoomLibrary.videoContainerSize` lowers the video area by 40 pt for the key pill only in conferences; J10 shows the pill in every keyed call, so the pill overlaps the video in a chat's call. `packages/GroupCallScreenUI/Sources/GroupCallScreenUI/GroupCallLoomLibrary.swift`, count 1 (counted):
```
            if state.isConference {
                height = max(160, height - 40)
```
→
```
            if state.isConference || state.encryptionKeyEmoji != nil { // pluma: the key's pill in every group call (task 094)
                height = max(160, height - 40)
```

### M6. `reconnect(as:)` (iOS GROUP_CALL edit, iOS patch.py 7225-7228)

macOS reaches it from the call settings (`GroupCallSettingsLoomLibrary.swift:174-177`, action `groupcall.joinAs`). The core's empty display-as list hides the choice, but iOS also guards the method. `packages/TelegramCallsCore/Sources/TelegramCallsCore/PresentationGroupCall.swift`, count 1 (counted):
```
    public func reconnect(as peerId: PeerId) {
        if peerId == self.joinAsPeerId {
```
→
```
    public func reconnect(as peerId: PeerId) {
        // pluma: a group call is joined as oneself only (task 094).
        if peerId == self.joinAsPeerId || peerId != self.accountContext.account.peerId {
```

### M7. Loom's text on an accent badge (iOS NIGHT_SAGE_TEXT, "unread counters … the palette's #131513")

`Telegram-Mac/packages-integration/hooks/LoomUIContextExtensions.swift`, count 1 (counted):
```
"badgeOnAccent": colors.accent.lightness > 0.8 ? .black : .white,
```
→
```
"badgeOnAccent": colors.accent.rgb == 0x9dbb9f ? NSColor(0x131513) : (colors.accent.lightness > 0.8 ? .black : .white),
```
(#9DBB9F has `lightness` 0.70, so upstream gives white.) Used by `community.view.loom`, `community.edit.loom`, `calendar.modal.loom`. The comment goes into patch.py (the line is inside a dictionary literal; a trailing `// pluma:` comment is valid Swift there too). Lower priority; mirrors iOS.

### M8. Lower priority defaults and dead branches (record, decide)

- `packages/InstantPageUI/Sources/InstantPageUI/Loom/instantPage.article.loom`, each count 1: `    "linkColor": "#007ee5",\n` → `    "linkColor": "#4f6e52",\n`; `    "codeHeaderBg": "#007ee533",\n` → `    "codeHeaderBg": "#4f6e5233",\n`. Default state only; Swift overwrites it from `pageTheme` (`InstantPageLoomLibrary.swift:1063-1065`), so this is the same class as G1/G2 and only matters for the TELEGRAM_BLUES check (which would otherwise fail on `007ee5`).
- Premium lock badge gradient `["#F977CC", "#1391FF"]` in `packages/SettingsUI/Sources/SettingsUI/Loom/settings.appearance.loom:219` and `packages/WidgetUI/Sources/WidgetUI/Loom/widget.appicon.loom:17` (count 1 each): → `["#4F6E52", "#6F8F72"]` by PREMIUM_SHADES (pink → 4F6E52, blue → 6F8F72). Shown only when `d.locked`; with Premium for everyone (ADR 0041) probably never, but it is a Premium colour.
- `packages/TelegramTheme/Sources/TelegramTheme/PremiumBadgeImages.swift:23` gradient `#1391FF/#F977CC`: dead branch (every caller of `generatePremium` passes `color:`, 10 call sites read). No edit; list it in the Premium verify as known-unreachable.
- Static `NSColor.accentIcon` `0x0f8fe4` (`Colors.swift:388-392`, `TGColor.swift:306-309`): no caller found; leave, but exclude from the blue check.
- `packages/LocalAgent/Sources/LocalAgent/Areas/ChatSettingsActions.swift:433`: `createGroupCall(..., isExternalStream: liveStream)` is another way into an RTMP stream, through the on-device helper. Out of this area (the helper is an owner question), but K's "no entry to an RTMP stream" holds only if the helper is removed or this action is guarded.
- `OngoingCallContext.swift:432-453` (macOS app package): the reflectors are the server's, as iOS `tree.expect(CALLS, CALL_CONNECTIONS)` checks; worth the same `expect` in the macOS patch (`            let unfilteredConnections = [connections.primary] + connections.alternatives\n`, counted 1).

### M9. Upstream tests that follow other edits (for the patch's test list)

Read and found unaffected (each test pushes its own record with upstream literals, it does not read the edited code): `LoomTelegramTests/PeerCallChromeFlowTests.swift:60-73` (`#568fd6…`, H9), `WallpaperPickerFlowTests.swift:43` (`#dbddbb`), `SaveModalFlowTests.swift:62, 90` (`#2481cc`, G5), `GroupCallSettingsFlowTests.swift:61, 333` (`recordable`, K4). The tests that do fail are the ones in W1, W3 and W4; run the ColorPalette, TelegramCallsCore and LoomTelegram test targets after the change.

## 5. tgcalls completeness (§14): confirmed

- `macos-tgcalls/Package.swift` compiles `path: "."` with `publicHeadersPath: "macos/PublicHeaders"`, excludes no file the core patch edits (`v2/InstanceV2Impl.cpp`, `VideoCaptureInterfaceImpl.*`, `group/GroupInstanceImpl.h`, `group/GroupInstanceCustomImpl.*`).
- The iOS core mode writes tgcalls through `TGCALLS = "submodules/TgVoipWebrtc/tgcalls"` (iOS patch.py 234), which `CoreTree.path` maps to `--tgcalls` and `write_bytes` allows (it starts with `submodules/TgVoipWebrtc/`), so all `CALL_ENGINE`, `CALL_CAPTURE*`, `GROUP_INSTANCE*` edits land in the app's tgcalls.
- `call_parameter_edits()` touch only `CALL_ENGINE`, `CALL_CAPTURE`, `CALL_CAPTURE_HEADER` (counted 15/3/2 tuples in 5659-6012): no Swift-side core edit of call quality is missed on macOS.
- Missing on macOS, as the spec says: the ObjC bridge (`CALL_CONTEXT_HEADER`, `CALL_CONTEXT` → J9 on `macos/PublicHeaders/TgVoipWebrtc/OngoingCallThreadLocalContext.h:450` and `macos/Sources/OngoingCallThreadLocalContext.mm:2146`, both anchors counted 1) and the Swift bridge (`GROUP_CALL_CONTEXT` → J7-J8 on `core:TelegramVoip/Sources/macOS/GroupCallContext.swift`, both anchors counted 1).

## 6. Owner decisions added

- A5 (W1): Night's sage with #131513 text needs an edit of an upstream unit test; or accept white text (differs from iOS).
- M3: the story ring in dark themes: macOS has one static ring for both; iOS uses Day's values outside the themes. Proposed: Day's (#9DBB9F→#4F6E52) everywhere.

## 7. Not verified

- APCA result on a real display (the 45.5 value is computed from the formula with sRGB = device components; it is the reason the corrected A5 tests `rgb` before APCA).
- That `GroupCallFlowTests` pass with the W4 variant (read only, not run). Nothing was built or run.
