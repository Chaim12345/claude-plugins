# Backlog

Open items only. Issues are not enabled on this fork; these are ready to be filed once they are.

## 1. AI records are loaded on the main thread at start-up

Labels: performance, P3

**Problem**
The app opens the engine in `Application.onCreate`, and that reads every AI record synchronously (about 250 ms for 37,000 records).

**Where**
`plugins/il-supermarket-compare/core/app/engine.go` (`Open`), `core/ai/enrich.go`

**Fix**
Load the records in the background, as the catalog already is.

## 2. Percent signs may render on the wrong side in Hebrew text

Labels: bug, P3

**Problem**
Strings such as `+5%` and `−20%` are built inside right-to-left text without direction marks. Needs a check on a device.

**Where**
`plugins/il-supermarket-compare/android/app/src/main/java/il/salzol/go/`

**Fix**
Wrap signed percentages in left-to-right isolates.

## 3. Encrypt the AI key at rest

Labels: security, P3

**Problem**
The AI provider key is stored as plain text in the app's private storage.

**Where**
`plugins/il-supermarket-compare/core/app/engine.go` (state), Android side

**Fix**
Keep the key encrypted with a key from the Android Keystore.

## 4. The native app's CI workflow has never run

Labels: documentation, P3

**Problem**
`.github/workflows/salzol-native.yml` (tests, release build, emulator run) has no runs: Actions is not enabled on this fork.

**Fix**
Enable Actions in the repository's Actions tab and check the first run.

## 5. Some branches are never compared (no coordinates or unrecognised city)

Labels: bug, P3

**Problem**
77 of the embedded branches have no coordinates, so no location ever includes them. Names such as `ת"א` or a city inside the branch name are not recognised.

**Where**
`plugins/il-supermarket-compare/core/directory.go`, `directory.json`

**Fix**
Add the missing coordinates and more city spellings.

## 6. Price history chart on the product page

Labels: enhancement, P2

**Value**
See whether a "deal" is really cheaper than last week.

**Approach**
The engine already records price changes. Keep a short series per followed or frequently bought product and draw it on the product sheet. Size: M.

## 7. Share a shopping list to another phone (link or QR)

Labels: enhancement, P2

**Value**
Two people can build one list without a server or an account.

**Approach**
Encode codes and quantities in a `salzol://` link and QR code; opening it offers to merge into the cart. Size: M.

## 8. Price target alerts

Labels: enhancement, P2

**Value**
"Tell me when this is under ₪12 nearby" instead of an alert on any drop.

**Approach**
Store an optional target with each watched product and check it when notices are built. Size: S.

## 9. Suggest substitutes for items a branch does not sell

Labels: enhancement, P2

**Value**
A cheap branch that misses one item currently sinks in the ranking.

**Approach**
Offer the same product type and pack size by unit price, and show the total with substitutes. The older app had swaps. Size: M.

## 10. Best two-branch split

Labels: enhancement, P3

**Value**
The current split assumes every item is bought at its cheapest branch, which can mean many stops.

**Approach**
Search pairs of nearby branches and show the saving against the best single one. Size: S.

## 11. Nutrition labels and allergens

Labels: enhancement, P3

**Value**
See sugar, sodium and allergen warnings next to the price.

**Approach**
Optional lookup by barcode in Open Food Facts, cached on the phone. Say clearly where the data comes from. Size: M.

## 12. Home-screen shortcut and widget

Labels: enhancement, P3

**Value**
Scan at the shelf or see the cart total without opening the app first.

**Approach**
App shortcuts for scan and shopping mode first; a widget later. Size: S to M.

## 13. Accessibility pass: TalkBack labels, font scaling, touch targets

Labels: accessibility, P2

**Problem**
Some controls have no spoken label and several rows use fixed small text with one-line limits that clip at large font sizes.

**Where**
`plugins/il-supermarket-compare/android/app/src/main/java/il/salzol/go/`

**Acceptance**
Every control is named in TalkBack, the screens work at 200% font size, and touch targets are at least 48 dp.

## 14. Say which branches are on an older price file

Labels: enhancement, P2

**Problem**
When a branch's download fails, the sync now keeps its last file for up to 4 days, and the app does not say so.

**Where**
`plugins/il-supermarket-compare/core/sync.go` (the `stale` event), Android branch list

**Fix**
Mark the branch with the file's date.
