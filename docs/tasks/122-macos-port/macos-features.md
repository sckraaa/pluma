# Pluma patch of Telegram for macOS: features Pluma changes (design, not applied)

Upstream: `telegram-macos` at `098396da` (`~/pluma-work/reference-236/macos`), shared core Telegram-iOS `4334a025` (`~/pluma-work/reference-236/macos-core`, unpatched copy; the iOS patch's `--core` mode patches it in the build).
Paths below are relative to the macOS checkout root; core files are written `submodules/telegram-ios/submodules/...` (in the reference they live under `macos-core/submodules/...`).

Every "count" is the number of occurrences of the exact anchor text in the file, counted with Python `str.count` on the reference files (`/private/tmp/.../anchors.py`, run 2026-12-09); `grep -c` counts lines and is not used. Every replacement is meant for the `(file, exact upstream text, replacement, count)` tuples of `pluma-macos/ci/patch.py`.

Nothing here was built or run. Swift and Loom forms are written after the neighbouring code; none was compiled.

---

## 0. Mechanics every edit below depends on

1. **The UI is Loom documents.** Almost every screen is `packages/<Pkg>/Sources/<Pkg>/Loom/<id>.loom`, compiled at build by `LoomScreensPlugin` (`AGENTS.md`, "The UI is Loom"). Edits of `.loom` files are ordinary text edits. Loom accepts `//` comments (`packages/SidebarUI/Sources/SidebarUI/Loom/settings.folders.folder.loom` has `//TODOLOOM(...)`) and `} else if` (`settings.folders.folder.loom`, 7 times). Pluma comments in `.loom` and `.swift` are `// pluma: ...`.
2. **Loom updates must stay off.** `Telegram-Mac/packages-integration/hooks/LoomUpdatesInstall.swift:12` (`loomUpdatesChannel = "loom_macos"`) and `packages/LoomUpdates/Sources/LoomUpdates/LoomUpdater.swift` replace bundled screen documents at run time. A downloaded `.loom` would silently undo every `.loom` edit of this spec. That switch belongs to the updates area; this spec assumes it.
3. **Strings.** `Telegram-Mac/en.lproj/Localizable.strings` is UTF-16 LE with BOM (`fffe`, checked for all 8 bundled languages: de, en, es, it, nl, pt-BR, ru, uk). `Tree.read`/`replace` of `pluma-macos/ci/patch.py` read UTF-8 and would fail on it: the patch needs a UTF-16 path for `*.lproj/Localizable.strings` (`AGENTS.md`: "never append UTF-8 to it").
4. **Generated accessors.** Swift reads strings through per-target generated `Strings+<Target>.swift` (`L.<first>.<rest>`), and Loom keys are listed in generated `generatedLoomLocalizationKeys`. A new key, or an existing key used by a target that did not use it, needs `python3 -B tools/l10n gen` after the edits (`AGENTS.md`, "Strings"). The generator is local and offline (`tools/l10n`, `tools/l10n_generate.py`: no network imports). The accessor names used below are inferred from two examples (`"Chat.Context.Peer.SendMessage"` → `L.chat.contextPeerSendMessage`, `packages/ChatUI/Sources/ChatUI/Strings+ChatUI.swift:249`; `"Presence.Support"` → `L.presence.support`, `packages/TelegramUtils/Sources/TelegramUtils/Strings+TelegramUtils.swift:189`): check them after `gen`.
5. **Languages.** Bundled: 8 languages. Pluma keys go into all 8 bundled files (owner rule "user-visible texts only as localization keys in all bundled languages"); the server's `macos` language pack carries the other languages (section "Server work").
6. **The core is already patched** by `wt-pluma-ios-236/ci/patch.py --core` (`patch_core`, `patch.py:1748`): it adds `banMentionAll`/`mentionAllKnown` (bits 31/30), `PendingMessageFailureReason.mentionAllForbidden`, `RequestEditMessageError.mentionAllForbidden`, the reaction limit from `UserLimitsConfiguration`, `premiumStickersAvailable()`, `MtProtoKit` as default engine. App code that must cooperate with these is in sections 2, 9 and 13 below; one of them is a **build break** without an app edit (P-ALL-5).

Where macOS already uses `isPremium` for a gate, nothing is edited: the server sets `premium` for every user (ADR 0041, `wt-121/docs/adr/0041-premium-and-boosts-for-everyone.md`) and sends `premium_purchase_blocked = true`. Where macOS uses `premium_purchase_blocked` (`context.premiumIsBlocked`, `Telegram-Mac/account/AccountContext.swift:368-370`, read at `AccountContext.swift:153` and `packages/TelegramContext/Sources/TelegramContext/PremiumLimitConfig.swift:119`, default `true`) to hide a Premium *feature* (not a purchase), the gate becomes "blocked and not Premium", so a Pluma user gets what a Premium user of Telegram gets.

---

## 1. Premium for everyone (ADR 0041; iOS I-109, I-137; Desktop D-084)

### Present at 098396da?
Yes. Purchase rows of Settings are hidden by upstream when `premium_purchase_blocked` (`packages/SettingsUI/Sources/SettingsUI/SettingsRootData.swift:163` `showsPremium = !context.premiumIsBlocked`; `Loom/settings.root.loom:313-324`). The Premium star after every name is **not** hidden by upstream: `PremiumStatusControl` draws it from `peer.isPremium` alone (`packages/PremiumStatusUI/Sources/PremiumStatusUI/PremiumStatusControl.swift:207, 226, 488, 529, 538`).

### P-PREM-1. No Premium star after names
- File: `packages/PremiumStatusUI/Sources/PremiumStatusUI/PremiumStatusControl.swift`
- Edit a (insert, count 1), anchor:
```
public final class StarsEffectLayer: SimpleLayer {
```
  replacement:
```
// pluma: everybody has Premium and nobody can buy it (ADR 0041): no Premium star after a
// name, as the other clients show none while Premium is not sold. Emoji statuses and the
// verified, scam and fake marks are upstream's.
private extension Peer {
    var showsPremiumMark: Bool {
        return false
    }
}

public final class StarsEffectLayer: SimpleLayer {
```
- Edit b (replace all), anchor `peer.isPremium`, **count 7** (5 lines; line 207 holds it three times), replacement `peer.showsPremiumMark`.
- Effect: `hasControl`, `controlSize`, `control`, `set` and `accessibilityLabel` see no Premium. Every caller that is gated by `PremiumStatusControl.hasControl/controlSize/control` loses the star with no edit of its own: `packages/WebAppUI/.../WebappBrowserLoomLibrary.swift:915-926`, `packages/SelectPeersUI/.../SelectPeersLoomLibrary.swift:615-627`, `packages/ChatListUI/.../ChatListRowsLoomLibrary.swift:854-866`, `packages/PollResultsUI/.../PollResultLoomLibrary.swift:177-188`, `Telegram-Mac/packages-integration/hooks/LoomUIInstall.swift:2330-2342`, `packages/ChatUI/.../ChatCompactChrome.swift:619-626`, `packages/PeerInfoUI/.../PeerInfoProfileHeader.swift:1403-1404`, `packages/ChatUI/.../ChatHeaderBubblesView.swift:991-992` with `ChatHeaderTitlePartsLoom.swift:582` (statusPeer only when `statusControl != nil`, `ChatHeaderBubblesView.swift:1589`), `packages/ChatUI/.../MessageReadMenuItem.swift:909`, `packages/SettingsUI/.../SettingsRootLoomLibrary.swift:425, 523`.
- Why: iOS: "На iOS звезда уже скрыта `isPremiumDisabled`" (`wt-121/clients/patches/ios.md:1050`, I-109); Desktop D-084: `Session::premiumBadgesShown` only in support mode (`desktop.md`, D-084).
- Not touched: `Telegram-Mac/app/MonochromeLab.swift:237` (a lab, not the app UI).

### P-PREM-2. Star in the share sheet
- File: `packages/ShareUI/Sources/ShareUI/ShareModalLoomLibrary.swift` (not gated by `hasControl`, lines 1124-1142)
- Anchor (count 1):
```
            } else if peer.isPremium {
                badge = "icon.peerPremium"
            }
            if peer.verificationIconFileId != nil {
```
- Replacement:
```
            }
            // pluma: no Premium star (ADR 0041), as PremiumStatusControl.showsPremiumMark.
            if peer.verificationIconFileId != nil {
```

### P-PREM-3. Star in chat-list search results
- File: `packages/ChatListUI/Sources/ChatListUI/ChatListSearchLoomResults.swift` (`verification(_:)`, line 596, called at 577 and 629 without `hasControl`)
- Anchor (count 1): `        if peer.isPremium { return .string("icon.peerPremium") }\n`
- Replacement: `        // pluma: no Premium star (ADR 0041), as PremiumStatusControl.showsPremiumMark.\n`

### P-PREM-4. Star in News rows
- File: `packages/NewsUI/Sources/NewsUI/NewsPostCompactRecord.swift:142`
- Anchor (count 1): `        if peer.isPremium { return ("", "icon.peerPremium" + suffix, size) }\n`
- Replacement: `        // pluma: no Premium star (ADR 0041), as PremiumStatusControl.showsPremiumMark.\n`
- News is hidden by default (section 7); the edit keeps the rule complete when the server turns News on.

### P-PREM-5 and P-PREM-6. Four accounts (Premium limit)
- Upstream: with `premium_purchase_blocked`, the "Add account" row and the quick switcher stop at `normalAccountsLimit` = 3 (`packages/InAppSettings/Sources/InAppSettings/AccountsLimit.swift:3`), although a Premium account may add a 4th (`packages/SettingsUI/Sources/SettingsUI/SettingsRootActions.swift:222-225`: at 3 accounts, `hasPremium` → `beginNewAuth`).
- P-PREM-5, `packages/SettingsUI/Sources/SettingsUI/SettingsRootData.swift:129`, anchor (count 1):
```
    let effectiveLimit = context.premiumIsBlocked ? normalAccountsLimit : normalAccountsLimit + 1
```
  replacement:
```
    // pluma: Premium's limit of accounts for everybody with Premium (ADR 0041).
    let effectiveLimit = context.premiumIsBlocked && !context.isPremium ? normalAccountsLimit : normalAccountsLimit + 1
```
- P-PREM-6, `packages/QuickSwitcher/Sources/QuickSwitcher/QuickSwitcherLoomLibrary.swift:248` (inside `accountEntries(context:query:)`, `context` in scope), anchor (count 1):
```
            let limit = premiumIsBlocked ? normalAccountsLimit : normalAccountsLimit + 1
```
  replacement:
```
            // pluma: Premium's limit of accounts for everybody with Premium (ADR 0041).
            let limit = premiumIsBlocked && !context.isPremium ? normalAccountsLimit : normalAccountsLimit + 1
```
- Why: ADR 0041 §1 "Лимиты — премиальные". Not in the iOS/Desktop registries (unverified whether their upstreams gate it the same way).

### Gates that need no edit (expect only)
- Saved Messages tags (iOS I-096, Desktop D-073): every gate is `context.isPremium` / `accountPeer?.isPremium` (`packages/ChatUI/Sources/ChatUI/ChatHistoryRowActions.swift:595, 693, 730`, `ChatControllerView.swift:601`, `ChatSearchRowLoomLibrary.swift:450`). Open with the server's flag. Reaction/tag limit comes from the core (I-097, patched core).
- Read date (iOS I-058): `packages/ChatUI/Sources/ChatUI/MessageReadMenuItem.swift:540-618` (`canViewReadStats`) has no Premium gate; only `chat_read_mark_*` and `readDatesPrivate`. As Android (I-058 cites Android). See P-READ-1 for the upsell.
- Premium sticker sending: `packages/EntertainmentUI/Sources/EntertainmentUI/StickerPackPreviewLoomLibrary.swift:86` `!file.isPremiumSticker || context.isPremium` (count of `!file.isPremiumSticker || context.isPremium,` = 1).
- Emoji status row ("Set status", `settings.root.loom:249-251`, shown for `data.premium`): kept. Desktop D-084 hid the status link because the server did not serve `account.updateEmojiStatus` on 2026-11-09; it does now (`wt-121/docs/project/api-coverage.md:174`, `ok`).
- Transcription button: the server transcribes for everyone (I-121, D-095); macOS shows it by `isPremium`. View-once guard: not checked in this pass (see "Not verified").

### Premium stickers (iOS I-108, Desktop D-083)
Present: yes, and **hidden by `premium_purchase_blocked`**: the stickers panel drops premium stickers from installed packs, recent and saved (`packages/EntertainmentUI/Sources/EntertainmentUI/StickersPanelLoomLibrary.swift:477-498, 566-645`, fed from line 830), and the full-screen effect is off for everybody (`ChatUI/StickerMediaContentView.swift:190, 197`, `ChatCompactStickerItem.swift:257`, `ChatController.swift:9698`).

- P-STK-1, `packages/EntertainmentUI/Sources/EntertainmentUI/StickersPanelLoomLibrary.swift:830`, anchor (count 1): `            let premiumIsBlocked = context.premiumIsBlocked\n` → 
```
            // pluma: premium stickers in the panel for everybody with Premium (ADR 0041, task 058).
            let premiumIsBlocked = context.premiumIsBlocked && !context.isPremium
```
- P-STK-2, `packages/ChatUI/Sources/ChatUI/StickerMediaContentView.swift:190`, anchor (count 1): `                if media.isPremiumSticker, !context.premiumIsBlocked {\n` → `                if media.isPremiumSticker, !context.premiumIsBlocked || context.isPremium {\n`
- P-STK-3, same file :197, anchor (count 1): `            if media.isPremiumSticker, !media.noPremium, !context.premiumIsBlocked, let parent = parent {\n` → `            if media.isPremiumSticker, !media.noPremium, !context.premiumIsBlocked || context.isPremium, let parent = parent {\n`
- P-STK-4, `packages/ChatUI/Sources/ChatUI/ChatCompactStickerItem.swift:257`, anchor (count 1): `        if file.isPremiumSticker, !context.premiumIsBlocked {\n` → `        if file.isPremiumSticker, !context.premiumIsBlocked || context.isPremium {\n`
- P-STK-5, `packages/ChatUI/Sources/ChatUI/ChatController.swift:9698`, anchor (count 1): `                        if !file.noPremium, !context.premiumIsBlocked, file.isPremiumSticker {\n` → `                        if !file.noPremium, !context.premiumIsBlocked || context.isPremium, file.isPremiumSticker {\n`
- Each carries a `// pluma: as a Premium user of Telegram (ADR 0041, task 058).` line above it (the Swift edits P-STK-2…5 add that line before the anchor's indentation; in a condition list `,` binds looser than `||`, so the form is valid Swift).
- `noPremium` is still honoured (upstream; I-108 and D-083 leave the recipient's effect alone). Difference from iOS/Desktop: there the effect already played without Premium; on macOS it is off under `premium_purchase_blocked`, so these four edits are needed to match them. Decision to confirm (owner list, Q4).

### P-READ-1 and P-READ-2. Read date without the Premium upsell (iOS I-059)
- `packages/ChatUI/Sources/ChatUI/MessageReadMenuItem.swift:514-519`: when a private chat's read stats are empty, the item opens `PremiumShowStatusController(..., source: .read)`, whose screen ends with "Upgrade to Premium / Subscribe" (`packages/PremiumUI/Sources/PremiumUI/Loom/premium.privacy_upsell.loom`). The same screen is the profile's "show" link of a hidden last seen (`PeerInfoProfileHeader.swift:1099-1104, 1763-1769`).
- P-READ-1, anchor (count 1):
```
            if readState.isEmpty, !readState.isLoading(message, context: context), message.id.peerId.namespace == Namespaces.Peer.CloudUser, let peer = message.peers[message.id.peerId] {
```
  replacement (comment line + condition):
```
            // pluma: "Read" without the Premium upsell while Premium is not sold (task 033, iOS I-059).
            if !context.premiumIsBlocked, readState.isEmpty, !readState.isLoading(message, context: context), message.id.peerId.namespace == Namespaces.Peer.CloudUser, let peer = message.peers[message.id.peerId] {
```
  The `else` branch (`handler = items.first?.handler`) gives `nil` for empty stats: plain text, no action.
- P-READ-2 (profile path; the screen keeps "Show my read time / last seen", which is a privacy change the server serves): four edits.
  - `packages/PremiumUI/Sources/PremiumUI/PremiumShowStatusController.swift`, anchor (count 1): `        state: ["readTime": .bool(source == .read), "peerName": .string(peer._asPeer().compactDisplayTitle)],\n` → `        state: ["readTime": .bool(source == .read), "peerName": .string(peer._asPeer().compactDisplayTitle), "premiumBlocked": .bool(context.premiumIsBlocked)],\n`
  - `premium.privacy_upsell.loom`, anchor (count 1) `state successNotice = ""\n` → `state successNotice = ""\nstate premiumBlocked = false\n`
  - same file, anchor (count 1):
```
        HStack(spacing: 10) {
            Rect().background(.separator).frame(width: 60, height: 1)
```
    → prefix `        // pluma: no "Upgrade to Premium" while Premium is not sold (ADR 0041).\n        if !premiumBlocked {\n`
  - same file, anchor (count 1): `            .pressScale(1.03).pressOpacity(1).margin(h: 20).onTap { emit("subscribe") }.id("premium")\n` → same line + `        }\n` (body not re-indented, as Desktop D-103 does).
- Unverified: whether the server ever sends `userStatus*` with `by_me` to a Premium user (that flag drives `statusIsHidden`, `PeerInfoProfileHeader.swift:882-891`).

---

## 2. Telegram Business (task 105, ADR 0067; iOS I-132, Desktop D-103)

Present: yes. The row lives inside the purchase block of Settings and is hidden with it (`settings.root.loom:313-324`; `SettingsRootActions.swift:115` resolves "business" only when `showsPremium`). For a Premium user the row opens the Business editors (`SettingsRootActions.swift:203-212`, `.businessStandalone`). The standalone page has a "Do Not Hide Ads" switch (`packages/PremiumUI/Sources/PremiumUI/Loom/premium.boarding.loom:173-180`), which sends `account.toggleSponsoredMessages` (`PremiumBoardingLoomLibrary.swift:230`; served `blocked`, `api-coverage.md:160`).

- P-BUS-1, `packages/SettingsUI/Sources/SettingsUI/Loom/settings.root.loom`, anchor (count 1):
```
            SectionRow(id: "gift", title: l10n("AccountSettings.SendGift"), image: "settingsGiftPremium", active: "settingsGiftPremium")
            Gap(height: 20)
        }
```
  replacement:
```
            SectionRow(id: "gift", title: l10n("AccountSettings.SendGift"), image: "settingsGiftPremium", active: "settingsGiftPremium")
            Gap(height: 20)
        } else if data.premium {
            // pluma: Telegram Business for everybody with Premium, and everybody has it (ADR 0041,
            // task 105); the rows that buy Premium, Stars and TON stay hidden while it is not sold.
            SectionRow(id: "business", title: l10n("AccountSettings.TelegramBusiness"), image: "settingsBusiness", active: "settingsBusinessActive")
            Gap(height: 20)
        }
```
  (`data.premium` = `isPremium && peer != nil`, `SettingsRootData.swift:89-91`, `SettingsRootLoomLibrary.swift:365`.)
- P-BUS-2, `packages/SettingsUI/Sources/SettingsUI/SettingsRootActions.swift:115`, anchor (count 1): `        case "business": return source.showsPremium ? .business : nil\n` → 
```
        // pluma: Business for everybody with Premium (task 105).
        case "business": return source.showsPremium || source.isPremium ? .business : nil
```
- P-BUS-3, `premium.boarding.loom`, anchor (count 1):
```
    } else {
        SectionGap()
        Header(text: l10n("Business.SwitchAd.Title"))
        Card {
            SwitchRow(title: l10n("Business.SwitchAd"), on: data.adsEnabled, id: "toggle_ads")
        }
        Footer(text: l10n("Business.SwitchAd.Info"))
    }
```
  replacement:
```
    }
    // pluma: no "Do Not Hide Ads": Pluma shows no ads and the server does not serve
    // account.toggleSponsoredMessages (ADR 0067 p. 7, task 105).
```
- Settings search has no Business or ads entries (`SettingsSearchableItems.swift`, searched for premium/business/ads: none). The Dictator's `setAdsEnabled` (`packages/LocalAgent/Sources/LocalAgent/Areas/ChatSettingsActions.swift:459`) goes with Dictator (section 14).

---

## 3. Boosts (ADR 0041 §2; iOS I-110, Desktop D-085)

Present: yes (`packages/BoostUI`). The server answers `premium.getBoostsStatus` with level 0 (I-110).

- P-BST-1, `packages/BoostUI/Sources/BoostUI/BoostSubject.swift:4`, anchor (count 1):
```
public func requiredBoostSubjectLevel(subject: BoostSubject, group: Bool, context: any AccountContextProtocol, configuration: any BoostPremiumConfiguration) -> Int32 {
```
  replacement:
```
// pluma: no channel or group needs boosts (ADR 0041, task 071): every level is 0.
public func requiredBoostSubjectLevel(subject: BoostSubject, group: Bool, context: any AccountContextProtocol, configuration: any BoostPremiumConfiguration) -> Int32 {
    return 0
}

private func telegramRequiredBoostSubjectLevel(subject: BoostSubject, group: Bool, context: any AccountContextProtocol, configuration: any BoostPremiumConfiguration) -> Int32 {
```
  (Upstream's body stays as an unused private function: no "will never be executed" warning, which a `return 0` before the `switch` would raise.) Mirrors `requiredBoostSubjectLevel → 0` of I-110.
- **Not anchored in this pass** (found, must be read before patching): level badges "Level 1+" (`packages/PeerInfoUI/Sources/PeerInfoUI/ChannelInfoEntries.swift:1273, 1282` with `enabled: level >= targetLevel`; `GroupInfoEntries.swift:1738`); the `boost` link (`Telegram-Mac/utils/InAppLinks.swift:2500-2528`, I-110/D-085: open the channel instead); boost entries `PeerInfoController.swift:191`, `ChatController.swift:4255`, `AppActionsInstall.swift:504, 704, 1706, 2516`; per-colour levels outside this function (`packages/ColorPalette/Sources/ColorPalette/PeerNamesColor.swift`, `packages/TelegramUtils/Sources/TelegramUtils/ImageUtils.swift`, `packages/WallpaperUI/Sources/WallpaperUI/ChannelWallpapersLoomLibrary.swift`); `boostNeed`/`restrictedByBoosts` (`ChatPresentationInterfaceState.swift`, `ChatInputSendModel.swift`).

---

## 4. Stars, TON, wallet, paid gifts, ads off

Present: all of them (`packages/StarsUI`, `WalletUI`, `WalletEngine`, `AddTonBalanceUI`, `MonetizationUI`, `AffiliateUI`, `GiftCraftingUI`). The server serves none of Stars/gifts (`payments.getStarsStatus`, `payments.getStarGifts`: `missing`, `api-coverage.md:882, 888`).

Off already (expect only, count 1 each):
- Wallet: `context.appConfiguration.getBoolValue("wallet_available", orElse: false)` in `SettingsRootData.swift`, `ChatInputAttachView.swift`, `ChatMessageMenuItems.swift` (default off; mirrors D-088 and I-113 `OFF_BY_SERVER`).
- Stars balance row: `        let stars_purchase_blocked = context.appConfiguration.getBoolValue("stars_purchase_blocked", orElse: true)\n` (`SettingsRootData.swift:167`); Premium/Stars/TON/gift rows sit under `!data.premiumBlocked` (`settings.root.loom:313`).
- Gift in the attach menu: `                if context.premiumLimits.show_premium_gift_in_attach_menu, !peer.isPremium, peer.isUser {\n` (`ChatInputAttachView.swift:202`; everybody is Premium and the key defaults to false, `PremiumLimitConfig.swift:120`).
- Channel gift button: `                if let cachedData = cachedData as? CachedChannelData, cachedData.flags.contains(.starGiftsAvailable) {\n` (`ChatPresentationInterfaceState.swift:860`; the server does not set the flag — unverified on the server).
- "Hide ad": `            if !context.premiumIsBlocked {\n                items.append(ContextMenuItem(L.chat.contextHideAd, handler: {\n` (`ChatMessageMenuItems.swift:797-798`).
- Premium offer link: `InAppLinks.swift:2451` `if !context.premiumIsBlocked`.

Edits (choke points, then visible entry points):
- P-GIFT-1 `packages/StarsUI/Sources/StarsUI/GiftingController.swift:7`, anchor (count 1): `    guard let environment = (context as? LoomUIContextProviding)?.loomUI else { return nil }\n` →
```
    // pluma: no gift shop: Pluma sells no gifts or Stars (ADR 0041 §3).
    guard !context.premiumIsBlocked, let environment = (context as? LoomUIContextProviding)?.loomUI else { return nil }
```
  Covers every `GiftingController(` (26 calls with `multigift(`), including `ChatController.swift:6867` (chatInteraction.sendGift), `ChatMessageMenuItems.swift:889` ("send another gift"), `UserInfoEntries.swift:294`, `ChannelInfoEntries.swift:248`, `StarTransactionLoomLibrary.swift:590`, `InAppLinks.swift:2087` (`settings/send_gift/self`), `AppActionsInstall.swift:2533` (QR studio gift shop).
- P-GIFT-2 `packages/StarsUI/Sources/StarsUI/PremiumGiftingController.swift:7`, same anchor text (count 1 in that file), same replacement.
- P-GIFT-3 `packages/StarsUI/Sources/StarsUI/MultiGiftPremium.swift:21`, anchor (count 1):
```
public func multigift(context: any AccountContextProtocol, type: MultigiftType = .both, selected: [PeerId] = [], morphSource: (() -> NSView?)? = nil) {
```
  → same line followed by
```
    // pluma: no gifts: Pluma sells no Premium, gifts or Stars (ADR 0041 §3).
    guard !context.premiumIsBlocked else {
        return
    }
```
  Covers settings "gift", `settings/send_gift`, `stars/gift`, `Star_ListScreenLoomLibrary.swift:1111`, `UserInfoEntries.swift:823`.
- P-GIFT-4 `packages/StarsUI/Sources/StarsUI/Star_ListScreen.swift:11-12`, anchor (count 1):
```
public func Star_ListScreen(context: any AccountContextProtocol, currency: CurrencyAmount.Currency = .stars, source: Star_ListScreenSource, analyticsContext: AnalyticsContext?, onPurchased: (() -> Void)? = nil) -> LoomModalController? {
    guard let environment = (context as? LoomUIContextProviding)?.loomUI else { return nil }
```
  → second line becomes `    guard !context.premiumIsBlocked, let environment = (context as? LoomUIContextProviding)?.loomUI else { return nil }` with `    // pluma: no Stars or TON balance screens: the server serves no Stars (ADR 0041 §3).` above it. Covers 31 `Star_ListScreen(` calls (stars links, `stars_topup`, TON).
- P-GIFT-5 input gift button (Saved Messages always has one: `ChatPresentationInterfaceState.swift:477-485`, `return peer.id == accountPeer?.id`), `packages/ChatUI/Sources/ChatUI/ChatInputActionsView.swift:159`, anchor (count 1): `            gift: value.hasGift && inputIsEmpty && chatInteraction.mode.customChatContents == nil,\n` → 
```
            // pluma: no gift button while gifts are not sold (Desktop D-049).
            gift: value.hasGift && inputIsEmpty && chatInteraction.mode.customChatContents == nil && !chatInteraction.interactionContext.premiumIsBlocked,
```
  (`interactionContext` is `any AccountContextProtocol`, `ChatInterfaceInteraction.swift:117`, which declares `premiumIsBlocked`, `AccountContextProtocol.swift:77`). Mirrors D-049.
- P-GIFT-6 QR studio gifts tab (iOS I-110 `QrStudioLook.availableKinds`), `packages/QrStudioUI/Sources/QrStudioUI/QrStudioLook.swift:233`, anchor (count 1): `        return [.color, .emoji, .gift]\n` → `        // pluma: no gifts tab: empty, it led to the gift shop (task 071).\n        return [.color, .emoji]\n`.
- P-BDAY-3 (profile birthday row's gift), section 5.
- **Not anchored**: Stars-paid features reachable without a purchase screen (paid reactions, paid media, paid messages, `sendPaidMessageStars`), monetization/affiliate screens (`InAppLinks.swift:2149-2158`, `Affiliate_PeerController`, `FragmentStarMonetizationController`), `nft`/`stargift_auction`/`grams`/`sendGrams` links (`InAppLinks.swift:1828, 2591`; `known_scheme`, `packages/TelegramLinks/Sources/TelegramLinks/LinkParsing.swift:46`), `ChatCompactGiftCardItem.swift:211-219`. With P-GIFT-1…4 the shop and balance screens cannot open; these remain to be read.

---

## 5. Birthdays (task 020 variant A; iOS I-054…I-057, Desktop D-048…D-050)

Present: yes. Banner `packages/ChatListUI/Sources/ChatListUI/ChatListBirthdayItem.swift` (built in `ChatListController.swift:1104-1120` from `contactBirthdays`, with no Premium check — unlike Desktop's `premiumCanBuy`), tap → `invoke` → `multigift` (gift shop); right click → names menu that opens chats (`loomMenuItems()`, :179-191, used at `ChatListController.swift:1664`). Text "Send them a Gift." (`ChatList.BirthdayInfoNew_other`, en strings line 15880).

- P-BDAY-1, `ChatListBirthdayItem.swift:194-195`, anchor (count 1):
```
        let context = self.context
        multigift(context: context, selected: self.birthdays.map { $0.peer.id }, morphSource: morphSource)
```
  replacement:
```
        // pluma: the banner opens the chat, not gifts, which Pluma does not sell (task 020, variant A):
        // one birthday opens that chat, several show the menu of names that the right click shows.
        let items = self.loomMenuItems()
        if items.count == 1 {
            items[0].handler?()
        } else if let view = morphSource?(), let event = NSApp.currentEvent {
            let menu = ContextMenu()
            for item in items {
                menu.addItem(item)
            }
            AppMenu.show(menu: menu, event: event, for: view)
        }
```
  `ContextMenuItem.handler` is `public var handler:(()->Void)?` (`packages/LoomNative/Sources/LoomNative/Interaction/ContextMenu.swift:67`); `AppMenu.show(menu:event:for:)` (`LoomNative/Interaction/AppMenu.swift:108`), used the same way in `ChatListRowItem.swift:100-102`. Order: `birthdays` order (dictionary order, as I-054 notes for iOS); sorting by name like I-054 is an option.
- P-BDAY-2, same file, anchor (count 1): `            info: .initialize(string: L.chatList.birthdayInfoNew(birthdays.count), color: theme.colors.grayText, font: .normal(.text)),\n` → `            info: .initialize(string: L.chat.contextPeerSendMessage, color: theme.colors.grayText, font: .normal(.text)),\n` (existing key `"Chat.Context.Peer.SendMessage" = "Send Message"`, en strings line 4857; needs `tools/l10n gen` for ChatListUI). Mirrors I-055 / D-048 p.4. Comment line above: `            // pluma: "Send Message" instead of "Send them a Gift." (task 020).`
- P-BDAY-3, `packages/PeerInfoUI/Sources/PeerInfoUI/UserInfoEntries.swift:2906`, anchor (count 1): `                        infoBlock.append(.birthday(sectionId: sectionId, text: birthday.formattedYears, birthday.isEligble, viewType: .singleItem))\n` → `                        infoBlock.append(.birthday(sectionId: sectionId, text: birthday.formattedYears, birthday.isEligble && !arguments.context.premiumIsBlocked, viewType: .singleItem))\n` (the flag drives `gift: canBirth ? arguments.giftBirthday : nil`, :2529-2530). Mirrors I-057 / D-050.
- Dismissing the banner sends `help.dismissSuggestion` with no toast (`ChatListBirthdayItem.swift:198-200`): nothing to remove (I-056 has no macOS counterpart).

---

## 6. AI message editor removed (task 079; iOS I-117 and its 13.5 entry, Desktop D-091 and D-115 `AI_OPENERS`)

Present: yes, more entry points than iOS. The editor is `TranslateModalController` in **input mode** (`packages/TranslateUI/Sources/TranslateUI/TranslateLoomLibrary.swift:398-399`: `inputMode = onUse != nil || onUseRich != nil`; title `Translate.AIEditor`, tabs translate/style/fix, `translate.modal.loom:87, 217-236, 337-338`), sending `messages.composeMessageWithAI` / `composeRichMessageWithAI` (`TranslateLoomLibrary.swift:756, 797`). Entry points found by searching every caller of the input-mode constructors, `composeMessageWithAI(`, `composeRichMessageWithAI(`, `openAIEditor`, `openAI()`, `aiCompose` and Loom ids `"ai"`:

| # | Entry | Code |
|---|---|---|
| 1 | AI button of the chat input (4+ lines of text) | `ChatInputDocumentComposer.swift:837-838, 904`; tap `ChatInputAttachView.swift:465, 535` → `openAIEditor` :361-392 |
| 2 | "Enhance" after dictation, its style menu and "open editor" | `ChatDictationEnhance.swift:399-409` (`canOffer`), :488-492, :600; called from `ChatVoiceTranscription.swift:547` |
| 3 | "Translate" on selected text of any input (opens the editor in input mode) | `InputTextView/UIInputView.swift:280-326`; menu item `InputView/ChatInputTextView.swift:1361, 1501` |
| 4 | AI button of the rich text editor (selection → editor; none → AI compose sheet) | `Loom/chat.rich_editor.loom:56-64, 133-138`; `RichTextEditorSession.swift:458-497`; `RichTextAiComposeController.swift`, `Loom/chat.rich_editor.ai_compose.loom` |
| 5 | AI style links (`addstyle`) | `InAppLinks.swift:2704-2715` → `AiStylePreviewModalController` |
| 6 | Premium feature page `ai_compose` | `premium.features.loom:46` (order from `premium_promo_order`) |

- P-AI-1, `packages/ChatUI/Sources/ChatUI/ChatInputDocumentComposer.swift:838` (`showAi` is used 9 times in the file; it also sets the attach column height :841 and the expand button :880, which iOS keeps), anchor (count 1):
```
        let showAi = hasExpandedText && chatInteraction.peerId.namespace != Namespaces.Peer.SecretChat
```
  replacement:
```
        let showsExpand = hasExpandedText && chatInteraction.peerId.namespace != Namespaces.Peer.SecretChat
        // pluma: no AI message editor (task 079); the expand button keeps upstream's condition.
        let showAi = false
```
- P-AI-2, same file :880, anchor (count 1): `        let showExpand = ((showAi && presentation.state == .normal) || richDraftPreview != nil)` → `        let showExpand = ((showsExpand && presentation.state == .normal) || richDraftPreview != nil)`.
  (A `let` constant `false` gives no compiler warning; iOS's `if false && …` built with `-warnings-as-errors`, I-117.)
- P-AI-3, `packages/ChatUI/Sources/ChatUI/ChatDictationEnhance.swift:401` (inside `static func canOffer`, :399), anchor (count 1): `        guard presentation.state == .normal, presentation.peer?.isSecretChat != true else {\n` → 
```
        // pluma: no AI "Enhance" after dictation (task 079, iOS I-117 13.5).
        let offersAIEditor = false
        guard offersAIEditor, presentation.state == .normal, presentation.peer?.isSecretChat != true else {
```
  (the only caller is `ChatVoiceTranscription.swift:547`; the styles menu and "open editor", :447-492, live in the object that is then never made).
- P-AI-4, `packages/InputTextView/Sources/InputTextView/UIInputView.swift:281-282`, anchor (count 1):
```
    public func inputTextCanTranslate() -> Bool {
        guard let context = self.context, !isSecretChat else { return false }
```
  replacement:
```
    public func inputTextCanTranslate() -> Bool {
        // pluma: translating typed text is the AI message editor (task 079: "перевести набранный текст").
        let offersAIEditor = false
        guard offersAIEditor, let context = self.context, !isSecretChat else { return false }
```
- P-AI-5, `packages/ChatUI/Sources/ChatUI/Loom/chat.rich_editor.loom:133-138`, anchor (count 1):
```
        if !isSecretChat {
            Spacer().frame(width: 8)
            HStack(spacing: 0) {
                ToolButton(id: "ai", icon: "richEditorIcon:ai", label: l10n("VoiceOver.RichEditor.AICompose"), starred: !isPremium).onTap { emit("tapAI") }
            }.padding(h: 4, v: 4).frame(width: 38, height: 38).glass(radius: 19)
        }
```
  replacement: `        // pluma: no AI button in the rich text editor (task 079), as upstream in secret chats.\n` (iOS 13.5 entry: "В редакторе форматированного текста кнопки нет, как у апстрима в секретных чатах"). `on tapAI()` (:56-64) stays, unreachable.
- Guards (expect, count 1 each): `ChatInputAppActions.makeTranslateModalObserved(` in `ChatInputAttachView.swift`, `ChatInputAppActions.makeRichTranslateModalObserved(` in `RichTextEditorSession.swift`, `InputTextViewAppActions.showTranslateObserved(` in `UIInputView.swift`, `context.engine.messages.composeMessageWithAI(` in `ChatDictationEnhance.swift`; `        guard !isSecretChat, let context, context.isPremium else { return }\n` in `RichTextEditorSession.swift`. A new caller of the input-mode constructors must stop the patch (as D-115 `AI_OPENERS`): the check counts `onUse:`/`onUseRich:` callers of `TranslateModalController(` (`AppActionsInstall.swift:1376`, `ChatInputUIHooksInstall.swift:105-119`) — 5 registration sites today.
- Left as iOS/Desktop leave them: AI style links (server answers with an error, I-117), Premium page `ai_compose` (not in the server's `premium_promo_order`), `AIStyleModalController` (reachable only from the editor's style tab).

---

## 7. Translation without "emojify" (task 101; iOS I-130)

Present, but only in the editor: the emojify control is shown only in input mode (`translate.modal.loom:331` `let showEmojify = data.isInputMode && data.mode != "fix" && !data.limitExceeded`, count 1). Message, poll, rich-message, selection and transcription translation (`ChatHistoryUIHooksInstall.swift:284-293, 350-361`, `dismissOnly: true`, no `onUse`) uses `messages.translateText` (`TranslateLoomLibrary.swift:807`, core `Translate.swift:32-49`), not `composeMessageWithAI`. With section 6 nothing reaches the toggle: **no edit**, one `expect` on the `showEmojify` line.
- Note for the server: macOS sends `tone` (flag 2) on `messages.translateText` (`Translate.swift:35-37`, tone picker `onToneChanged`); the server ignores it, "no client sends it" (`wt-121/app/bff/translation/internal/core/messages.translateText_handler.go:48-49`). That comment is now wrong for macOS (server work).

---

## 8. News feed only when `news_feed` says so (Android A-137, iOS I-113 13.5)

Present: yes (`packages/NewsUI`, tab `MainViewController.swift:319, 500-504`, chat input bar `ChatInputView.swift:91-95`, `ChatInterfaceHooksInstall.swift:132`, Dictator tools `LocalAgentHooksInstall.swift:219`). Upstream already hides it without the key: `newsFeedAvailability` returns `.unavailable` for `.disabled, nil` (`packages/NewsUI/Sources/NewsUI/NewsFeedConfiguration.swift:35-47`), and `.premium` is available to Premium users (everybody). **No edit.** Expect (count 1 each): `    case .disabled, nil:\n        return .unavailable\n`, `public let newsFeedAppConfigurationKey = "news_feed"\n`, `        tabSlots.install(showsNews: isNewsFeedEnabled(context: context), showsContactsSlot: showsContactsSlot)\n`; core `public let newsFeedApiIsAvailable = true\n` (`TelegramEngineFeed.swift:29`). Every entry point found goes through `newsFeedEnabled`/`isNewsFeedEnabled`/`newsFeedAvailability` (searched all callers).

---

## 9. On-device speech recognition by default (iOS I-139)

Present: yes, macOS's own engine (`packages/OnDeviceSpeech`, `TinyASR`), not the core's `TelegramUIPreferences` (the macOS app does not link `TelegramUIPreferences`: no import in `Telegram-Mac`/`packages`, none in `Telegram.xcodeproj/project.pbxproj`). Default: device for non-Premium, server for Premium.
- P-SPEECH-1, `packages/OnDeviceSpeech/Sources/OnDeviceSpeech/SpeechModels.swift:182`, anchor (count 1): `            return key.flatMap { preferences.voiceOverrides[$0] } ?? !isPremium\n` → `            // pluma: on the device until the user chooses the server, as without Premium (I-139).\n            return key.flatMap { preferences.voiceOverrides[$0] } ?? true\n`
- P-SPEECH-2, `packages/DataUsageUI/Sources/DataUsageUI/SpeechSettingsLoomLibrary.swift:89` (the switch in Data and Storage), anchor (count 1): `            "voice": .bool(snapshot.voiceOverride ?? !premium),\n` → `            "voice": .bool(snapshot.voiceOverride ?? true),\n` (comment line above).
- Gate kept: `models.isAvailable` (`ChatController.swift:2075-2081`); without models the server transcribes (`ChatController.swift:6471-6475`).
- Related, server: dictation falls back to `messages.transcribeAudioFile` (`ChatVoiceTranscription.swift:245-251`), which the server does not have (`api-coverage.md:810`, `missing`).

---

## 10. Video quality (task 052; iOS I-090…I-095)

Present partly. Gallery videos are sent **as files, not re-encoded** (`packages/TelegramMediaUtils/Sources/TelegramMediaUtils/FetchVideoMediaResource.swift:75-91`, `copyItem`; expect count 1): I-090/I-095 have no counterpart. Re-encoding happens for edited videos, round videos and GIF files.
- P-VQ-1 edited video bitrates (`EditVideoQuality`, maxSide 480/640/848/1280/1920, `packages/ImageCanvasUI/Sources/ImageCanvasUI/EditVideoExport.swift:85-113`), anchor (count 1):
```
        case .veryLow:
            return 400_000
        case .low:
            return 700_000
        case .medium:
            return 1_600_000
        case .high:
            return 3_000_000
        case .veryHigh:
            return 6_600_000
```
  → 800_000, 1_500_000, 2_500_000, 5_000_000, 12_000_000, each line with `// pluma: <N> in Telegram (task 052)` (I-090 table: 400→800, 700→1500, 1600→2500, 3000→5000, 6600→12000).
- P-VQ-2 audio bitrate, same file, anchor (count 1):
```
    public var audioBitrate: Int {
        switch self {
        case .veryLow, .low:
            return 32_000
        default:
            return 64_000
        }
    }
```
  → `.veryLow, .low: 64_000`, `default: 128_000` (I-091).
- P-VQ-3 channels, anchor (count 1):
```
    public var audioChannels: Int {
        switch self {
        case .veryLow, .low:
            return 1
        default:
            return 2
        }
    }
```
  → `return 2` for all (I-091: 240p/360p stereo). Form: `    public var audioChannels: Int {\n        // pluma: stereo at every quality (task 052).\n        return 2\n    }\n`.
- P-VQ-4 round video, `packages/MediaRecorderUI/Sources/MediaRecorderUI/VideoMessageConfig.swift:13`, anchor (count 1): `        return VideoMessageConfig(videoBitrate: 1000, audioBitrate: 64, diameter: 384, fileSizeLimit: 12 * 1024 * 1024)\n` → `videoBitrate: 2000, audioBitrate: 96` (I-093, I-091). The server can override through `round_video_encoding` (:27-37); the server sends none (searched `wt-121/app`, `pkg`).
- P-VQ-5 GIF → mp4, `packages/TGGifConverter/Sources/TGGifConverter/TGGifConverter.m:53`, anchor (count 1): `            AVVideoAverageBitRateKey: @512000,\n` → `            AVVideoAverageBitRateKey: @1000000, // pluma: 512000 in Telegram (task 052)\n` (I-094: 1 Mbit/s).
- Not changed: video avatars (`AvatarVideoExport.swift:57`, not in the iOS table either), story rendering.

---

## 11. Login code screens (task 076, ADR 0044; iOS "login code screens", `wt-pluma-ios-236/ci/patch.py:3867-4120`)

Present: one Loom screen `packages/AuthUI/Sources/AuthUI/Loom/auth.code.loom` for all kinds (`AuthCodeEntryLoomLibrary.swift:98-159`: `otherSession`, `sms`, `call`, `fragment` with `fragmentUrl`, `email`). Upstream: "Didn't get the code?" on the App screen and the resend link of the word screen both show `smsAppError` (`AuthLoomLibrary.swift:952-953` and `1059-1060`) → `auth.showSmsAppError("openTelegramSite")` (`auth.root.loom:67-68`): Telegram's help, never `auth.resendCode`. The Fragment screen shows the pirate flag, "Enter Code", "…in the Anonymous Numbers section on **Fragment**" and "Open Fragment" (`auth.code.loom:39, 50-52, 65, 70`; en strings 2911, 2920, 12646). The countdown only says "Sending you an SMS in m:ss" for `nextType == "sms"` (:44).

Pluma's server: `sentCodeTypeApp` (other sessions), `sentCodeTypeFragmentSms` with `url = tg://resolve?domain=<account>` (code in the person's Telegram), `sentCodeTypeSms` (not delivered: the administrator issues it), `next_type = codeTypeSms` while `auth.resendCode` can move on (`patch.py:3869-3880`).

Edits (Loom and Swift; the exact new Loom text to be written at implementation, anchors counted):
- L-1 `AuthLoomLibrary.swift`, anchor (count **2**):
```
                    }, takeResend: { [weak self] in
                        self?.publishPrompt("smsAppError")
```
  → `takeResend` calls a new method `self?.plumaResendCode()`, which calls `resendAuthorizationCode(accountManager:account:apiId:apiHash:firebaseSecretStream: .single([:]))` (the form the word screen already uses for its next type, `AuthLoomLibrary.swift:956`, count 1) once at a time, and maps the answer: `PHONE_CODE_EXPIRED` → back to the phone number (as `codeExpired`, :1053-1056); `SEND_CODE_UNAVAILABLE` or no `nextType` → prompt `askAdministrator`; `FLOOD_WAIT` (`.limitExceeded`) → `Login.FloodWait` and the link waits 60 s (iOS: Android's default, `LoginActivity.java 1903-1905`). `resendAuthorizationCode` sends `auth.resendCode` only when `nextType != nil` (core `Authorization.swift:546-548`) and returns `.generic(info: (code, description))` for unknown errors (:560-561).
- L-2 `auth.root.loom`, anchor (count 1) `            } else if data.prompt.kind == "smsFee" {\n` → prefix `            } else if data.prompt.kind == "askAdministrator" {\n                auth.showAlert(l10n("Pluma.Login.AskAdministratorTitle"), l10n("Pluma.Login.AskAdministratorText"))\n`.
- L-3 `auth.code.loom` texts, anchors (count 1 each): `func header() = …` (`:38`), `func info() = …` (`:39`): `fragment` → `Pluma.Login.CheckTelegramTitle` / `Pluma.Login.CheckTelegramText`; `sms` → `Pluma.Login.NotDeliveredTitle` / `Pluma.Login.NotDeliveredText`; others unchanged.
- L-4 picture: anchor `            Media("lottie:pirate_flag").frame(width: 140, height: 140).accessibility(role: "none")\n` (count 1) → `lottie:code_note:once` (iOS: the sticker of the other code screens, not Fragment's).
- L-5 button: anchors `            Text(l10n(data.kind == "fragment" ? "Login.Next.Fragment" : "Login.Next"))…` (count 1) and `                    if data.kind == "fragment" { authCode.openLink(data.fragmentUrl) } else { authCode.submit() }\n` (count 1): `fragment` with Telegram installed → "Open Telegram" (`Pluma.Login.OpenTelegram`) opening `fragmentUrl`; `sms` with Telegram installed → "Open Telegram settings" opening `tg://settings/phone_privacy`; otherwise "Next" (submit). New record field `telegramInstalled` in `AuthCodeEntryLoomLibrary.swift` after anchor `            "fragmentUrl": .string(fragmentUrl),\n` (count 1): `NSWorkspace.shared.urlForApplication(toOpen: URL(string: "tg://resolve")!)` is an app other than `Bundle.main` (macOS counterpart of iOS's `canOpenURL` + `LSApplicationQueriesSchemes`; unverified API choice), and the state declaration line (count 1) gets `"telegramInstalled": false`.
- L-6 link: anchors `func base() = …` (count 1), `func countdown(r) = …` (count 1), `func nextText() = …` (count 1), `                if data.kind == "otherSession" {\n                    Text {\n` (count 1), `                        .onLink { authCode.resend() }\n` (count 1): for `otherSession`, `fragment`, `sms`: while the timeout runs, "Send again in m:ss" (`Pluma.Login.SendAgainIn`, macOS form `%d:%@` as `Login.willSendSms`), then a link: "Didn't get the code?" (existing `Login.SendSmsIfNotReceivedAppCode`, en line 3000) on App and Telegram screens, "Send again" (`Pluma.Login.SendAgain`) on the not-delivered screen; the link calls `authCode.resend()` only when `remaining() <= 0`; with no `nextType` the same link shows `askAdministrator`.
- Opening `tg://` links must reach the Telegram app, not Pluma: `LinkHooks.shared.openExternalLink` (`AuthCodeEntryLoomLibrary.swift:76-78`) hands them to the system, and the app's `Info.plist` registers `tg` (`Telegram-Mac/Info.plist:30-34`). Pluma must stop registering `tg` (links/identity area) or this button reopens Pluma.
- Change of phone number (`packages/ChangePhoneNumberUI`): not read in this pass (iOS edits `ChangePhoneNumberController.swift` too).
- Strings: the eleven `Pluma.Login.*` keys exist in the server's `own.json` for `ios` (English values listed in `wt-pluma-ios-236/ci/patch.py:3950-3966`); macOS needs them in its 8 bundled files and in the `macos` pack, with the macOS info texts ending in ` · [Edit]()` as their neighbours do (`Login.New.Code.SmsInfo`, en line 2914) so "Edit" still changes the number.

---

## 12. Intro first page (iOS I-026…I-030)

Not present: the macOS app has no intro pages; it starts at the phone/QR screen (`auth.root.loom`, `auth.qr.loom`, `auth.phone.loom`). The QR screen's airplane (`Media("auth:qr-airplane")`, `auth.qr.loom:69`) is branding (another area). No edit here.

## 13. Account directories on a fresh install (iOS I-116)

Same core function as iOS: `managedCleanupAccounts` → `removeUnusedAccountDirectories` (core `AccountManager.swift:396-453, 468`), called from `Telegram-Mac/account/SharedAccountContext.swift:563`. The upstream fix I-116's 13.5 entry relies on is in this core. No app edit; the iOS guard `ACCOUNT_CLEANUP_GUARDS` (`patch.py:5645-5651`) applies to the core unchanged (it is a `verify_*`, not part of `patch_core`: add it to the macOS patch's core checks).

## 14. Service account status text (task 080, ADR 0048; iOS I-120, Desktop D-094)

Present: `"Presence.Support" = "support"` (en line 3285), shown by `PeerStatusText.swift:101-102` (chat header, profile; expect the two-line anchor, count 1). Not present in the 7 other bundled languages (they fall back to English; checked).
- P-SVC-1 strings: en value `"Presence.Support" = "service account";` (count 1 of `"Presence.Support" = "support";`, UTF-16). Server: `override.json` `macos` → `Presence.Support` in every language (as `ios` has `Bot.GenericSupportStatus`).
- P-SVC-2 contacts list: without a presence the row says "last seen recently" (`packages/ChatListUI/Sources/ChatListUI/ContactsListLoomLibrary.swift:141-143`); anchor (count 1): `            let (text, color) = status(contact.presence, timeDifference: timeDifference, now: now)\n` → 
```
            // pluma: "service account" for the support account, which has no status (task 080).
            let (text, color) = (contact.peer as? TelegramUser)?.flags.contains(.isSupport) == true ? (L.presence.support, theme.colors.grayText) : status(contact.presence, timeDifference: timeDifference, now: now)
```
  (`Contact.peer: Peer`, :25-27; ChatListUI needs `tools/l10n gen` for `Presence.Support`.)
- Rows that show nothing for a peer without presence (no edit; upstream behaviour): `SelectPeersController.swift:340-355` (username or empty), `ChannelMembersLoomLibrary.swift:261-266` (empty), `RestrictedLoomLibrary.swift:131` ("recently" — not read further), `PeerMediaGroupMembersLoomLibrary.swift`, `ChannelBlocklistLoomLibrary.swift`, `SearchController.swift` (not read).

## 15. "@all" in groups (task 119, ADR 0076; iOS I-138, Desktop D-114)

Core (patched, checked on the iOS patch text `patch.py:13274-13320`): `banMentionAll` (bit 31) / `mentionAllKnown` (bit 30) in `SyncCore_TelegramChatBannedRights.swift` (anchor `    public static let banManageLinkedPeers = TelegramChatBannedRightsFlags(rawValue: 1 << 28)\n}\n`, count 1 in this core), the marker in `apiBannedRights` and member unban, `PendingMessageFailureReason.mentionAllForbidden` (anchor `    case starsBalanceTooLow\n}\n`, count 1), `RequestEditMessageError.mentionAllForbidden`. The TL needs no change (raw flags, `?true` takes no bytes).

App edits:
- P-ALL-1 **build break otherwise**: `packages/ChatUI/Sources/ChatUI/ChatSendFailure.swift:35-61` switches exhaustively over `PendingMessageFailureReason?`. Anchor (count 1):
```
        case .starsBalanceTooLow:
            return (L.star.listSpendTopupUnavailable, true)
```
  → same + `        // pluma: only admins may mention everyone in the group (task 119).\n        case .mentionAllForbidden:\n            return (L.pluma.mentionAllForbidden, false)\n`.
- P-ALL-2 edit errors: `ChatController.swift:3134, 3179`, anchor (count **2**): `                            if case .restricted = error { return .failed(.permission) }\n` → prefix `                            if case .mentionAllForbidden = error { return .failed(.permission) }\n` — the text shown for `.permission` was not read; it must become `Pluma.MentionAll.Forbidden` (to read before patching: the consumer of `mediaEditSubmission` results). Also `RichTextEditorLoomLibrary.swift:231` (`.start(error: { _ in`, generic).
- P-ALL-3 permission list: `packages/TelegramUtils/Sources/TelegramUtils/GroupPermissions.swift`, anchor (count **2**, `allGroupPermissionList`, forum and non-forum): `            (.banPinMessages, .pinMessages),\n` → same + `            (.banMentionAll, .banMembers), // pluma: "@all" (task 119)\n`. The internal list `internal_allPossibleGroupPermissionList` (anchor `    (.banPinMessages, .pinMessages),\n    (.banEditRank, .banMembers),\n`, count 1) stays without it (iOS guard "внутренний список прав без @all").
- P-ALL-4 its title: `packages/PeerModerationUI/Sources/PeerModerationUI/ChannelPermissionsController.swift:33-34`, anchor (count 1): `    } else if right.contains(.banPinMessages) {\n        return L.channel.editAdminPermissionPinMessages\n` → same + `    } else if right.contains(.banMentionAll) {\n        return L.pluma.mentionAllRight\n`. `compactStringForGroupPermission` (:61-99) gets nothing (no short word, as iOS); callers that join compact strings were not read.
- P-ALL-5 admin log: `packages/ChannelAdminUI/Sources/ChannelAdminUI/ChannelEventLogItem.swift:46`, anchor (count 1) `    order.append(.banPinMessages)\n` → same + `    order.append(.banMentionAll)\n`; `packages/TelegramUtils/Sources/TelegramUtils/ChatRightsExtensions.swift:64-65`, anchor (count 1) `        case TelegramChatBannedRightsFlags.banPinMessages:\n            return L.eventLog.serviceDemotePinMessages\n` → same + `        case TelegramChatBannedRightsFlags.banMentionAll:\n            return L.pluma.mentionAllRight\n`.
- P-ALL-6 suggestion row: `ChatInterfaceStateContextQueries.swift:258`, anchor (count 1) `                    let mentions = PairedInlineBotMention.merge(…)\n` → after it, put `global` first when: basic group or megagroup, not monoforum, not a channel-post thread, no `customChatContents`, `normalizedQuery` empty or a prefix of `all`, `!global.hasBannedRights(.banMentionAll)` (admins and creator always), megagroup members ≤ `pluma_mention_all_max_members` (10000 without the key) — the iOS conditions (`patch.py:13216-13228`). Rendering and choosing: `.mentions(peers)` become `.peer` entries (`InputContextHelper.swift:645-652`); the row item factory and the selection that inserts the text were **not located** in this pass (`InputContextHelper.swift:52, 87` build `.peer` rows). The group row must show the group avatar and "Mention everyone" / "@all", and choosing it inserts `@all ` with no mention entity.
- P-ALL-7 tap on `@all`: `packages/TelegramLinks/Sources/TelegramLinks/LinkParsing.swift:736`, anchor (count 1) `    if url.hasPrefix("@"), options.hasOpenInfo, options.hasContext {\n` → prefix `    // pluma: "@all" mentions everyone; there is no user "all" to open (task 119).\n    if url.lowercased() == "@all" {\n        return .nothing\n    }\n` (`case nothing`, `ParsedInAppLink.swift:47`).
- Strings: `Pluma.MentionAll.Title`, `.Right`, `.Forbidden` (en values: "Mention everyone", "Mention Everyone (@all)", "Only admins can mention everyone in this group.", `own.json` `ios`) in the 8 bundled files (UTF-16) and the server's `macos` pack.

## 16. Dictator (agent harness) and Loom plugins

Present at 098396da:
- **Dictator** is a separate app (`tools/agent-harness`, empty submodule here) that the Mac app installs and drives. The Settings row is always there: `settingsDictatorStatus` returns "Install" when Dictator is absent (`LocalAgentHooksInstall.swift:2607-2623`), so `data.dictator` is true (`SettingsRootLoomLibrary.swift:355, 390`; `settings.root.loom:328-331`). Install downloads `dictator_release` releases through the logged-in account (`DictatorInstaller.swift:319-344`, `LocalAgentHooksInstall.swift:74`): on Pluma that asks our server. The assistant tab needs Dictator installed and enabled (`AIAssistantService.swift:168-184`).
- **Loom plugins**: a registry of plugins (`packages/LoomPlugins`), repository URL and publisher key from `Info.plist` `LoomPluginRepositoryURL`/`LoomPluginPublisherKey` (`Info.plist:99-102`) = `$(LOOM_PLUGIN_REPOSITORY_URL)`/`$(LOOM_PLUGIN_PUBLISHER_KEY)`, defined nowhere in the public tree (searched xcconfig, pbxproj, scripts): no repository, only developer-signed local plugins (`PluginRepository.swift:8-47`), installed from Dictator's studio or `tg://plugin?` (`LoomPluginsInstall.swift:68-69, 112-125`).

Edits (recommended "leave out" for version 1, `rep-macos.txt` OWNERDECISIONS; Q1):
- P-DIC-1 `SettingsRootData.swift:320`, anchor (count 1): `AppActions.perform(.settingsDictatorStatus, context) ?? .single(nil)` → `Signal<String?, NoError>.single(nil)`, with a second edit adding `        // pluma: no Dictator row: Dictator is left out of version 1.\n` before the line `        let apply = combineLatest(queue: prepareQueue,` (count 1, counted). Hides the row and makes `resolve("dictator")` nil (`SettingsRootActions.swift:120`).
- P-DIC-2 `InAppLinks.swift:2468-2470`, anchor (count 1):
```
    case let .dictator(_, context):
        AppActions.perform(.settingsDictatorOpen, context)
        afterComplete(true)
```
  → `    case .dictator:\n        // pluma: no Dictator (left out of version 1).\n        afterComplete(true)\n`.
- Loom plugins: no edit proposed; the empty build variables leave no repository (the patch should `expect` the two `Info.plist` lines). Whether to block local plugins too is Q2.

---

## Things that need an owner decision
1. **Dictator** — hide entirely (P-DIC-1/2, recommended), or show the row only when Dictator.app is already installed? It runs agents with the user's own model keys against the Pluma app's local interface.
2. **Loom plugins** — leave the registry for developer-signed local plugins (no repository configured), or switch plugins off (`LoomPluginsInstall.activate`)?
3. **"Translate" on selected text in the input** — removed with the AI editor (P-AI-4: it opens the editor with style/fix tabs). Keep it if translation of typed text alone is wanted; that would need the editor's tabs hidden and the server's translate form of `composeMessageWithAI` (task 101) — more Loom edits.
4. **Premium sticker effect for everyone** (P-STK-2…5): on macOS upstream turns the effect off under `premium_purchase_blocked`; the edits make Pluma users see it as Telegram Premium users do.
5. **Several birthdays** (P-BDAY-1): a menu of names at the banner (as the right click) — confirm, or open the first contact's chat.
6. **Four accounts** (P-PREM-5/6): follows ADR 0041 ("лимиты премиальные"); confirm only if 3 was intended for the Mac.

## Things that need server work
1. Language pack `macos`: `own.json` has no `macos` section (only `android`, `ios`, `tdesktop`, `webk`); add it with `Pluma.Login.*` (11), `Pluma.MentionAll.Title/.Right/.Forbidden`, and `override.json` `macos.Presence.Support` ("service account") in every language; re-import.
2. `messages.transcribeAudioFile` (`missing`): macOS dictation falls back to it (`ChatVoiceTranscription.swift:245-251`).
3. `messages.translateText` `tone`: macOS sends it (`Translate.swift:35-37`); the handler's comment says no client does (`messages.translateText_handler.go:48-49`). Decide: honour or ignore knowingly.
4. Keys the macOS app reads and the server must keep absent or set: `premium_purchase_blocked = true`, `news_feed` absent, `wallet_available` absent, `stars_purchase_blocked` absent (default true), `premium_gift_attach_menu_icon` absent, `round_video_encoding` absent (or set to 2000/96 and drop P-VQ-4), `pluma_mention_all_max_members`.
5. Verify: the server never sets `userFull.display_gifts_button` (`CachedUserData.displayGiftButton`, `ChatPresentationInterfaceState.swift:479`) or `channelFull.stargifts_available`; never sends `userStatus*` `by_me` to Premium users.
6. `dictator_release` and `loom_macos` usernames: reserve on the server (no channel should take them), as `rep-macos.txt` VERDICT recommends for `loom_macos`.

## Things not verified
- No build: every Swift and Loom form above is unchecked by a compiler; `-warnings-as-errors` status of the macOS targets unknown. `ContextMenu`/`AppMenu` visibility from `ChatListUI` (P-BDAY-1) assumed from `ChatListRowItem.swift:100-102`.
- Accessor names after `tools/l10n gen` (`L.pluma.mentionAllForbidden`, `L.pluma.mentionAllRight`, `L.chat.contextPeerSendMessage` in ChatListUI) inferred from two examples.
- Whether the project lint (`tools/tgprecommit`, `lint-hosts.py`) rejects `// pluma:` comments or host-side logic; the build does not run them as far as read (not checked).
- Not located: the mention panel's row and selection code (P-ALL-6), the text shown for `.failed(.permission)` (P-ALL-2), boost badges/links (section 3), Stars-paid features (section 4), change-of-number code screens (section 11), view-once transcription guard on macOS (iOS I-121), callers of `compactStringForGroupPermission`.
- `NSWorkspace.urlForApplication(toOpen:)` as the macOS test that the Telegram app is installed (L-5).
- Server-side flags in item 5 of "Server work".
