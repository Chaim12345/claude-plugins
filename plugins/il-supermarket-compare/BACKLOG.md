# Backlog

Open items only. Issues are not enabled on this fork; these are ready to be filed once they are.

## 1. Percent signs may render on the wrong side in Hebrew text

Labels: bug, P3

**Problem**
Strings such as `+5%` and `−20%` are built inside right-to-left text without direction marks. Needs a check on a device.

**Where**
`plugins/il-supermarket-compare/android/app/src/main/java/il/salzol/go/`

**Fix**
Wrap signed percentages in left-to-right isolates.

## 2. Encrypt the AI key at rest

Labels: security, P3

**Problem**
The AI provider key is stored as plain text in the app's private storage.

**Where**
`plugins/il-supermarket-compare/core/app/engine.go` (state), Android side

**Fix**
Keep the key encrypted with a key from the Android Keystore.

## 3. The native app's CI workflow has never run

Labels: documentation, P3

**Problem**
`.github/workflows/salzol-native.yml` (tests, release build, emulator run) has no runs: Actions is not enabled on this fork.

**Fix**
Enable Actions in the repository's Actions tab and check the first run.

## 4. Some branches are never compared (no coordinates or unrecognised city)

Labels: bug, P3

**Problem**
77 of the embedded branches have no coordinates, so no location ever includes them. Names such as `ת"א` or a city inside the branch name are not recognised.

**Where**
`plugins/il-supermarket-compare/core/directory.go`, `directory.json`

**Fix**
Add the missing coordinates and more city spellings.

## 5. Price history as a chart

Labels: enhancement, P3

**Value**
The product page lists the last price moves. A small chart would show the trend at a glance.

**Approach**
Draw the recorded moves per branch on the product sheet. The engine keeps 30 days; a longer series for followed products would need its own store. Size: M.

## 6. Share a shopping list to another phone (link or QR)

Labels: enhancement, P2

**Value**
Two people can build one list without a server or an account.

**Approach**
Encode codes and quantities in a `salzol://` link and QR code; opening it offers to merge into the cart. Size: M.

## 7. Suggest substitutes for items a branch does not sell

Labels: enhancement, P2

**Value**
A cheap branch that misses one item currently sinks in the ranking.

**Approach**
Offer the same product type and pack size by unit price, and show the total with substitutes. The older app had swaps. Size: M.

## 8. Nutrition labels and allergens

Labels: enhancement, P3

**Value**
See sugar, sodium and allergen warnings next to the price.

**Approach**
Optional lookup by barcode in Open Food Facts, cached on the phone. Say clearly where the data comes from. Size: M.

## 9. Home-screen widget and a scan shortcut

Labels: enhancement, P3

**Value**
See the cart total, or scan at the shelf, without opening the app first. The launcher shortcuts cover shopping mode, list pasting, deals and the cart.

**Approach**
A scan shortcut needs an intent that opens the scanner; a widget after it. Size: S to M.

## 10. Accessibility pass: TalkBack labels, font scaling, touch targets

Labels: accessibility, P2

**Problem**
Some controls have no spoken label and several rows use fixed small text with one-line limits that clip at large font sizes.

**Where**
`plugins/il-supermarket-compare/android/app/src/main/java/il/salzol/go/`

**Acceptance**
Every control is named in TalkBack, the screens work at 200% font size, and touch targets are at least 48 dp.
