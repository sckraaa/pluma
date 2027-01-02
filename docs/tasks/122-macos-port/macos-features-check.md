# Check of `macos-features.md` (features Pluma changes, macOS 098396da)

Method: every anchor of the spec was re-counted with `python3 -I` (`str.count` on the file read as UTF-8; Localizable.strings decoded as UTF-16) in `~/pluma-work/reference-236/macos`; core claims against `~/pluma-work/reference-236/macos-core` and `wt-pluma-ios-236/ci/patch.py`. Nothing was built. Line numbers are of the reference checkout.

## 1. Anchors

81 anchors/expects re-counted; **all match the stated counts** (P-PREM-1a/1b (7), P-PREM-2…6, SPP expect, P-STK-1…5, P-READ-1, P-READ-2 a–d, P-BUS-1…3, P-BST-1, the six "off already" expects, P-GIFT-1…6, P-BDAY-1…3, P-AI-1…5, `showAi` ×9, the five AI guards, the `showEmojify` expect, the three News expects, P-SPEECH-1/2, P-VQ-1…5, L-1 (2), L-2, L-4, L-5b/c, L-6a/b, P-SVC-2, P-ALL-1, P-ALL-2 (2), P-ALL-3 (2) and its internal-list expect, P-ALL-4, P-ALL-5a/b, P-ALL-7, P-DIC-1 and its second anchor, P-DIC-2, the `copyItem` expect). `"Presence.Support" = "support";` is in `en.lproj` once and absent from the 7 other bundled files (UTF-16 LE, BOM `fffe`, all 8).

Anchors that are **not exact text** (written with `…`), so not usable as `patch.py` tuples:
- P-ALL-6 `let mentions = PairedInlineBotMention.merge(…)` — exact text and a full edit in §3.1.
- §11 L-3 `func header() = …`, `func info() = …`; L-5 `Text(l10n(data.kind == "fragment" ? …))…`; L-6 `func base() = …`, `func countdown(r) = …`, `func nextText() = …`. The exact lines (each counted, 1 occurrence) are `packages/AuthUI/Sources/AuthUI/Loom/auth.code.loom` lines 38, 39, 44, 45, 46 and 65, e.g.:
  - `func header() = data.kind == "otherSession" ? l10n("Login.New.Code.EnterCode") : l10n("Login.New.Code.EnterSms")\n` (1)
  - `func base() = data.kind == "otherSession" ? l10n("Login.SendSmsIfNotReceivedAppCode") : ""\n` (1)
  - `            Text(l10n(data.kind == "fragment" ? "Login.Next.Fragment" : "Login.Next")).font(size: 14, weight: .medium).color(.accentText).lineLimit(1).textAlign(.center).offsetY(-1)\n` (1)
  The section itself says the Loom text is "to be written at implementation": §11 is a design, not an edit list.
- L-4: replacing only the `pirate_flag` line leaves `if data.kind == "fragment" { code_note } else { code_note }`. Cleaner exact anchor (counted, 1): lines 50-54
```
        if data.kind == "fragment" {
            Media("lottie:pirate_flag").frame(width: 140, height: 140).accessibility(role: "none")
        } else {
            Media("lottie:code_note:once").frame(width: 140, height: 140).accessibility(role: "none")
        }
```
  → `        // pluma: the code arrives in the person's Telegram, not on Fragment (task 076).\n        Media("lottie:code_note:once").frame(width: 140, height: 140).accessibility(role: "none")\n`.

## 2. Wrong or incomplete claims

W1. **P-ALL-2 changes nothing the user sees.** `.failed(.permission)` at `ChatController.swift:3134, 3179` is the outcome of `AnalyticsMediaEditSubmission` (`beginMediaEditSubmission` returns `AnalyticsMediaEditSubmission?`, `ChatInterfaceInteraction.swift:255`; class in `packages/AppAnalytics/Sources/AppAnalytics/AnalyticsMediaEditJourney.swift:266`), not a text. What the user sees: the pending edit path (`:3129-3141`) shows nothing on failure; the scheduled path shows `L.unscoped.unknownError` (`:3184`); the rich editor's edit shows `L.unscoped.unknownError` (`RichTextEditorLoomLibrary.swift:231-233`). Also the closure of `mediaEditSubmission?.complete` does not run when the submission is nil, so nothing user-facing can live there. iOS shows `Pluma_MentionAll_Forbidden` for an edit (`MENTION_ALL_EDIT_ALERT`, `wt-pluma-ios-236/ci/patch.py:13328-13332`). Keep P-ALL-2 only for analytics (optional) and add §3.2.

W2. **P-ALL-7 is on a path a tapped `@all` does not take.** A mention entity becomes `ChatHistoryLink.followResolvedName(link:username:…)` directly (`packages/ChatUI/Sources/ChatUI/ChatMessageEntities.swift:155-160`, username = the entity text, `@` included) → `inAppLink.followResolvedName` (`Telegram-Mac/packages-integration/hooks/ChatHistoryUIHooksInstall.swift:217-218`) → executed at `Telegram-Mac/utils/InAppLinks.swift:1384`, which resolves the name and fails. `LinkParsing.swift:736` only handles strings parsed through `inApp(for:)`. P-ALL-7 may stay as a second guard, but the needed edit is §3.3.

W3. **P-ALL-6 is not an edit**: anchor with `…`, rendering and choosing "not located". They are located; full edits in §3.1.

W4. **Dictator "left out" is incomplete (P-DIC-1/2).** The row and the link are hidden, but at every login the app starts the local agent socket service and the harness poller regardless of settings: `Telegram-Mac/app/AppDelegate.swift:1547-1548` (`LocalAgentActionService.shared.start(context:)` → `LocalAgentActionService.swift:288-311`, socket watcher + loop; `activateAIAssistant` → `LocalAgentHooksInstall.swift:1400-1439`, `AIAssistantService.shared.start()` polls every 2 s, `AIAssistantService.swift:185-200, 227-250`). With Telegram's Dictator.app installed on the same Mac, Pluma would talk to it and can pop the pairing screen `ai.connect` (`LocalAgentHooksInstall.swift:1418-1423`). Edit in §3.4.

W5. **P-GIFT-1 "covers" a visible entry, which becomes a dead button.** The profile's "Send Gift" action (`packages/PeerInfoUI/Sources/PeerInfoUI/PeerInfoProfileHeader.swift:145-149`, shown when `cachedData.disallowedGifts != .All`; the core sets `[]` when the server omits `disallowed_gifts`, `UpdateCachedPeerData.swift:449`) calls `arguments.giftPremium` → `GiftingController` → `nil` after P-GIFT-1: the button stays and does nothing. Edit in §3.5. (Channel header, `:359-361`, is behind `.starGiftsAvailable`, which the server does not set — server item 5 of the spec; message menu `ChatMessageMenuItems.swift:887-892` only on `.starGift` service messages, which Pluma never creates.)

W6. P-PREM-6 reads `context.isPremium` inside the `map` that runs on `prepareQueue` (`QuickSwitcherLoomLibrary.swift:241-249`); upstream captured `premiumIsBlocked` before the signal on purpose, and `isPremium` is a plain main-thread var (`Telegram-Mac/account/AccountContext.swift:361`). Corrected replacement: also edit the anchor `        let premiumIsBlocked = context.premiumIsBlocked\n        return context.sharedContext.activeAccountsWithInfo` (count 1) to `        // pluma: Premium's limit of accounts for everybody with Premium (ADR 0041).\n        let premiumIsBlocked = context.premiumIsBlocked && !context.isPremium\n        return context.sharedContext.activeAccountsWithInfo`, and drop the P-PREM-6 edit of line 248.

W7. Section 0.4 / P-SVC-1: the `hash:` in generated accessors is the hash of the **key** for table lookup (`LocalizedStringTable.swift:110-125`, `_LocalizedStringFor`, `LocalizableExtension.swift:531-543`), not of the value: changing an existing English value needs no `tools/l10n gen`. New keys still need it.

W8. P-ALL-3: the list also feeds the per-member restriction screen (`RestrictedLoomLibrary.swift:139, 154`) and the delete-and-ban sheet (`DeleteGroupMessagesLoomLibrary.swift:71-79, 203`), titled through the same `stringForGroupPermission` (`ChatPanelsHooksInstall.swift:9-10`), so P-ALL-4 covers their titles — consistent with iOS (member exceptions). Ids are `perm.\(rawValue)` / `right_\(rawValue)` and parse back with `Int32(...)` (`ChannelPermissionsLoomLibrary.swift:297-298`, `RestrictedLoomLibrary.swift:138, 168`): bit 31 gives `-2147483648`, which round-trips. `TelegramUtilsShare/GroupPermissions.swift` is a **symlink** to the same file (counted 2 there too): the patch must write through the link, not replace it.

W9. P-BUS-3 leaves `tg://settings/business/do-not-hide-ads` (`InAppLinks.swift:2132-2135`, `focus = "toggle_ads"`, `PremiumBoardingLoomLibrary.swift:79-81`) focusing an element that no longer exists: opens the Business page, no row. Acceptable; say it in the comment.

W10. P-SVC-1: owner rule "texts in all bundled languages" — the spec changes only `en` and relies on the server pack for the rest; the 7 other bundled files have no `Presence.Support` today and fall back to English. Either add the key to the 7 files or state the deviation.

Claims checked and correct: PremiumStatusControl gates every listed caller (also `ChatHeaderTitleStatusMark.image`, `ChatHeaderTitlePartsLoom.swift:175-190`, used only with `statusPeer` when `statusControl != nil`, `ChatHeaderBubblesView.swift:1589`; and `ChatLoomDrawnRowChrome.statusImage`, `:129-141`, used only after `hasControl`, `ChatCompactChrome.swift:619-626`); `showsPremiumMark` is used only on `Peer` values (`:195, 457, 475, 527, 537, 540`), Postbox imported; P-BUS-1/2 symbols exist (`SettingsRootSource.isPremium`, `SettingsRootData.swift:68`); P-READ-2 Loom `if` inside a VStack is used upstream (`premium.privacy_upsell.loom:55`); P-GIFT-5 `interactionContext` (`ChatInterfaceInteraction.swift:117`) and `premiumIsBlocked` on the protocol (`AccountContextProtocol.swift:77`); P-BDAY-1 symbols (`ChatListBirthdayMenuItem` passes `handler` to `ContextMenuItem`, `ChatListBirthdayItem.swift:133-137`); the core patch carries `banMentionAll`/`mentionAllKnown`, `PendingMessageFailureReason.mentionAllForbidden`, `RequestEditMessageError.mentionAllForbidden` (`MENTION_ALL_EDITS`, `patch.py:13525-13534`, applied by `patch_core` → `patch_mention_all`, `:1748-1761`, CoreTree writes only CORE_DIRS, `:1419-1435`); the only exhaustive app switch over `PendingMessageFailureReason?` is `ChatSendFailure.swift:35-61` (ShareUI's has `default`, `ShareMessageDeliveryFeedback.swift:22-26`); no app switch over `RequestEditMessageError` is exhaustive; News, emojify, speech, video-quality claims hold.

## 3. Missed places (complete edits)

### 3.1 "@all" suggestion row: list, row, choice (replaces P-ALL-6)

a. `packages/ChatUI/Sources/ChatUI/ChatInterfaceStateContextQueries.swift`, anchor (counted, 1):
```
                    return { _ in return .mentions(mentions) }
```
→
```
                    // pluma: "@all" first (task 119).
                    let mentionAll = plumaMentionAllRow(global, query: normalizedQuery, state: chatPresentationInterfaceState, context: context)
                    return { _ in return .mentions(mentionAll + mentions) }
```
b. same file, anchor (counted, 1): `private func firstDetectedUrl(_ text: String) -> String? {\n` → prefix:
```
// pluma: "@all" in groups (task 119, ADR 0076 of the server). The group itself is the first
// row of the mentions while the query is the start of "all", in a basic group or a supergroup,
// not in a channel, a monoforum, the comments of a channel's post or custom contents; for a
// member the group lets (its creator and admins always: hasBannedPermission); in a supergroup
// of at most pluma_mention_all_max_members members (10000 without the key). As iOS (I-138).
private func plumaMentionAllRow(_ peer: Peer, query: String, state: ChatPresentationInterfaceState, context: any AccountContextProtocol) -> [Peer] {
    if !query.isEmpty && !"all".hasPrefix(query) {
        return []
    }
    if state.chatMode.customChatContents != nil {
        return []
    }
    if case .thread(mode: .comments) = state.chatMode {
        return []
    }
    if let group = peer as? TelegramGroup {
        return group.hasBannedPermission(.banMentionAll) ? [] : [group]
    }
    guard let channel = peer as? TelegramChannel, case .group = channel.info, !channel.flags.contains(.isMonoforum), channel.hasBannedPermission(.banMentionAll) == nil else {
        return []
    }
    let maxMembers = Int(context.appConfiguration.getGeneralValue("pluma_mention_all_max_members", orElse: 10000))
    if let count = (state.cachedData as? CachedChannelData)?.participantsSummary.memberCount, Int(count) > maxMembers {
        return []
    }
    return [channel]
}

```
Symbols: `hasBannedPermission` (core `TelegramGroup.swift:53`, `TelegramChannel.swift:293`), `isMonoforum` (`SyncCore_TelegramChannel.swift:186`), `getGeneralValue` (`packages/TelegramContext/Sources/TelegramContext/AppConfigurationValues.swift:5`), `ChatMode.thread(mode:)`/`ReplyThreadMode.comments(origin:)` (`packages/ChatModeTypes/Sources/ChatModeTypes/ChatMode.swift:11-16, 777-784`), `cachedData` (`ChatPresentationInterfaceState.swift:406`). The member count is the cached one; iOS reads `ParticipantCount` (`patch.py:13405-13416`) — same data, unverified that it is loaded before the first `@`.

c. Mark the row. `packages/ChatUI/Sources/ChatUI/InputContextHelper.swift`, anchor (counted, 1):
```
                            entries.append(.peer(peers[i],entries.count, Int64(arc4random())))
```
→
```
                            // pluma: the chat itself among the mentions is the row of "@all" (task 119).
                            let isMentionAll = peers[i].id == chatInteraction.peerId && !(peers[i] is TelegramUser)
                            entries.append(.peer(peers[i],entries.count, isMentionAll ? plumaMentionAllStableId : Int64(arc4random())))
```
and anchor (counted, 1) `public class InputContextHelper: NSObject {\n` → prefix `// pluma: the stable id of the "@all" row (task 119); upstream's fixed ids are -1…-3, -1000, -2000.\nlet plumaMentionAllStableId: Int64 = -119\n\n`. (`entries(for:…chatInteraction:)` is a method of `InputContextHelper`, `:638-652`; `.peer`'s third value is its `stableId`, `:52-53`.)

d. Row text. `packages/ChatUI/Sources/ChatUI/InputContextLoomLibrary.swift`, anchor (counted, 1):
```
        case let .peer(peer, _, _):
            rowKind = "peer"
            height = 42
            title = peer.displayTitle
            detail = (peer as? TelegramUser)?.addressName.map { "@" + $0 } ?? ""
```
→
```
        case let .peer(peer, _, stableId):
            rowKind = "peer"
            height = 42
            if stableId == plumaMentionAllStableId {
                // pluma: "Mention everyone" and "@all" with the group's avatar (task 119).
                title = L.pluma.mentionAllTitle
                detail = "@all"
            } else {
                title = peer.displayTitle
                detail = (peer as? TelegramUser)?.addressName.map { "@" + $0 } ?? ""
            }
```
(`title`/`detail` are `let` declared before the switch, `:689-697`: definite initialisation in both branches.) Avatar stays `InputContextLoomImages.avatar(peer.id, …)` = the group's.

e. Choice. `packages/ChatUI/Sources/ChatUI/ChatController.swift` (`movePeerToInput`, `:4669-4692`), anchor (counted, 1):
```
                    let name:String = peer.addressName ?? peer.compactDisplayTitle
```
→
```
                    // pluma: the group itself is the row of "@all" (task 119): "@all " as typed, no
                    // mention of a peer.
                    if peer.id == strongSelf.chatInteraction.peerId, !(peer is TelegramUser) {
                        let distance = inputText.distance(from: range.lowerBound, to: range.upperBound)
                        _ = strongSelf.chatInteraction.appendText("all ", selectedRange: textInputState.selectionRange.lowerBound - distance ..< textInputState.selectionRange.upperBound)
                        return
                    }
                    let name:String = peer.addressName ?? peer.compactDisplayTitle
```
(upstream keeps the `@` for a username with `atLength = 0`, `:4680-4682`.) The search panel has its own `movePeerToInput` (`ChatSearchController.swift:99`) and its mentions come from `chatContextQueryForSearchMention` (`:509, 554`), untouched. Media captions (`PreviewSenderLoomLibrary.swift:3321`) use that function too: no `@all` there (iOS: not checked).

f. String `Pluma.MentionAll.Title` (spec already lists it) → `tools/l10n gen` for ChatUI.

### 3.2 Edit refused for "@all" (replaces the user-visible part of P-ALL-2)
- `ChatController.swift`, anchor (counted, 1): `                    pendingEditPresentation.end()\n` → prefix
```
                    if case .failed(.mentionAllForbidden) = result {
                        // pluma: only admins may mention everyone in the group (task 119).
                        Queue.mainQueue().async {
                            alert(for: context.window, info: L.pluma.mentionAllForbidden)
                        }
                    }
```
  (the completion runs on the manager's queue, core `PendingUpdateMessageManager.swift:33-35`).
- same file, anchor (counted, 1):
```
                            if case .restricted = error { return .failed(.permission) }
                            return .failed(.requestFailed)
                        }
                        self.chatInteraction.update({ $0.updatedInterfaceState({ $0.updatedEditState({ $0?.withUpdatedLoadingState(.none) }) }) })
                        alert(for: context.window, info: L.unscoped.unknownError)
```
  → same first four lines, last line replaced by
```
                        if case .mentionAllForbidden = error {
                            // pluma: task 119.
                            alert(for: context.window, info: L.pluma.mentionAllForbidden)
                        } else {
                            alert(for: context.window, info: L.unscoped.unknownError)
                        }
```
- `packages/ChatUI/Sources/ChatUI/RichTextEditorLoomLibrary.swift`, anchor (counted, 1): `.start(error: { _ in\n            showModalText(for: context.window, text: L.unscoped.unknownError)\n        })\n` → `.start(error: { error in\n            // pluma: task 119.\n            if case .mentionAllForbidden = error {\n                showModalText(for: context.window, text: L.pluma.mentionAllForbidden)\n            } else {\n                showModalText(for: context.window, text: L.unscoped.unknownError)\n            }\n        })\n`.

### 3.3 Tap on "@all" (replaces P-ALL-7 as the working edit)
`Telegram-Mac/utils/InAppLinks.swift`, anchor (counted, 1): `    case let .followResolvedName(_, username, postId, forceProfile, context, action, callback):\n` → same line +
```
        // pluma: "@all" mentions every member of the group; there is no one to open (task 119).
        if username.lowercased() == "@all" || username.lowercased() == "all" {
            afterComplete(false)
            return
        }
```
(`executeConfirmedLink(…afterComplete:…)`, `:1116`; mirrors `MENTION_ALL_TAP`, `patch.py:13334-13339`; a Telegram username cannot be 3 letters, so no real name is lost.)

### 3.4 Dictator off at run time (with P-DIC-1/2, owner Q1)
`Telegram-Mac/app/AppDelegate.swift`, anchor (counted, 1):
```
                            LocalAgentActionService.shared.start(context: context.context)
                            activateAIAssistant(context: context.context)
```
→ `                            // pluma: no Dictator in version 1: no local agent socket, no polling of the harness.\n`. Not verified without a build: what else waits for `AIAssistantChats.activate` (`LocalAgentHooksInstall.swift:1402`) — the assistant tab needs `service.enabled` (`AIAssistantService.swift:166-172`), which stays false. Paired inline bot in mentions (`ChatInterfaceStateContextQueries.swift:186-188`, `.chatAgentPairedInlineBot`) then stays nil.

### 3.5 Profile "Send Gift"
`packages/PeerInfoUI/Sources/PeerInfoUI/PeerInfoProfileHeader.swift`, anchor (counted, 1): `                if cachedData.disallowedGifts != .All {\n` → `                // pluma: no "Send Gift": Pluma sells no gifts (ADR 0041 §3), the gift shop does not open.\n                if cachedData.disallowedGifts != .All, !arguments.context.premiumIsBlocked {\n` (`arguments.context` used at `:138`).

## 4. Additions to the spec's lists
- Server: the "always use AI" send path (`ChatController.swift:3608-3660`) transforms a message with `composeMessageWithAI` whenever the cloud per-chat `AiComposeStyle` exists (`ChatAIEditorSettings.swift:98-113`); with the editor gone only the server can set it: the server must never send that field.
- Not verified: `tg://settings/premium` (`InAppLinks.swift:2162-2166`) and every Premium upsell still open `PremiumBoardingController` for a Premium user; whether that page shows a purchase/renew button with `premium_purchase_blocked` was not read (ADR 0041: purchase screens unreachable).
- Not verified: `PremiumBoardingFeaturesLoomLibrary.swift:24` order lists `.ai_compose`; reachable only if the server's `premium_promo_order` names it (spec's claim kept).
