# Backlog

Issues are not enabled on this fork yet. These are ready to be filed once they are.

## 1. A branch numbered 1, 2 or 6 can show another branch's prices

Labels: bug, P1

**Problem**
The portal file lists were searched for `-001-` anywhere in the file name. That also matches the sub-chain field (`PriceFull<chain>-001-737-<date>`), so branch 1 could download the newest file of any branch, and the cleanup step then deleted other branches' downloads. 48 branches in the embedded directory are numbered 1, 2 or 6.

**Where**
`plugins/il-supermarket-compare/core/chains.go`, `portals_extra.go`, `sync.go`

**Fix**
Read the branch from the field just before the date.

## 2. One bad byte drops the rest of a branch's price file

Labels: bug, P1

**Problem**
A control character (`0x0B`, `0x1A`, `&#x1F;`), a lone windows-1255 byte or a stray `<` followed by a digit or space stops the XML decoder. Reproduced with three rows: only the first survives and the branch is skipped. This breaks the rule that no listed product is lost.

**Where**
`plugins/il-supermarket-compare/core/parse.go` (`openXML`, `eachRecord`), `promo.go` (`eachPromotion`)

**Fix**
Clean the byte stream before decoding: drop illegal characters, decode stray Hebrew bytes as windows-1255, escape a `<` that cannot start a tag.

## 3. An error page or empty file is cached as a branch's prices

Labels: bug, P1

**Problem**
If a portal answers a download with an HTML page or an empty body, parsing returns zero items and no error. The file is kept, so the next sync does not download it again and the branch stays empty until the file name changes.

**Where**
`plugins/il-supermarket-compare/core/sync.go` (parse step), `parse.go`

**Fix**
Treat a price file with no items, or an HTML document, as a failed download and delete it.

## 4. A cancelled sync can replace the catalog with a partial one

Labels: bug, P1

**Problem**
When the context is cancelled or times out midway (the background refresh has an 8 minute limit), the stores that failed are listed as skipped and a catalog with only the finished ones is written, with no error returned.

**Where**
`plugins/il-supermarket-compare/core/sync.go` (`Sync`)

**Fix**
Return the context error and keep the previous catalog.

## 5. Deals on a chain's own item codes are dropped

Labels: bug, P1

**Problem**
Products with internal codes are keyed `<chain>:<code>` in the catalog, but promotions are matched by the raw code. Their deals are counted as `not_in_catalog` and never shown (deli, bakery, butcher and some own-brand items).

**Where**
`plugins/il-supermarket-compare/core/promo.go` (`BuildPromos`, `BuildNotes`)

**Fix**
Also look up `<chain>:<code>` and put the matched product key in the promotion's codes. Bump `CatalogVersion`.

## 6. A new APK cannot be installed over the old one (throwaway signing key)

Labels: bug, P1

**Problem**
The release build is signed with the build machine's debug key. A different machine means a different key, so Android refuses the update and the user has to uninstall, losing the cart, lists and settings. The APKs released so far and one built today have different certificates. `versionCode` is also always 1.

**Where**
`plugins/il-supermarket-compare/android/app/build.gradle.kts`

**Fix**
Sign releases with one private key kept outside the repository (read from the environment), and raise `versionCode` on each release.

## 7. The APK installs on unsupported processors and then crashes

Labels: bug, P1

**Problem**
The Go engine is built for arm64 only, but other libraries add `armeabi-v7a`, `x86` and `x86_64` folders. A 32-bit phone accepts the install and crashes on launch.

**Where**
`plugins/il-supermarket-compare/android/app/build.gradle.kts`, `android/build-go.sh`

**Fix**
Set `ndk.abiFilters` to the ABIs the engine is actually built for.

## 8. UI lag: each + tap rebuilds whole screens in the engine

Labels: performance, P1

**Problem**
Every quantity change re-reads everything on screen. `Home()` calls `Deals()`, which de-duplicates the deals four times, re-scores them inside the sort comparator and builds lists Home never shows. Measured on a real catalog of 33,967 products on a server CPU: Home 143 ms, deals page 118 ms, and a quantity change waits about 1 s behind eight pending Home calls (they hold the read lock). Phones are slower.

**Where**
`plugins/il-supermarket-compare/core/app/views.go` (`Home`, `Deals`), `core/shop/deals.go`, `android/app/src/main/java/il/salzol/go/Screens.kt`

**Fix**
Cache the per-build deal lists, score once per sort, compute only what Home shows.

## 9. Fast taps on + lose increments

Labels: bug, P2

**Problem**
The buttons send an absolute quantity computed from what is on screen (`inCart + qty`). A second tap before the screen reloads sends the same number.

**Where**
`plugins/il-supermarket-compare/android/app/src/main/java/il/salzol/go/Screens.kt` (deal cards), `ui/Components.kt` (stepper)

**Fix**
Add an atomic `addQty(code, delta)` in the engine and use it for + and −.

## 10. Shopping mode: the branch picker does not scroll

Labels: bug, P2

**Problem**
"סניף אחר" opens a dialog that lists every branch in a plain `Column`. With a wide radius the list is taller than the screen and the lower branches cannot be reached.

**Where**
`plugins/il-supermarket-compare/android/app/src/main/java/il/salzol/go/Features.kt` (`ShopScreen`)

**Fix**
Use a `LazyColumn` or `verticalScroll` inside the dialog.

## 11. One failed download removes a branch that was fine yesterday

Labels: bug, P2

**Problem**
If today's file fails to download (HTTP 500 and the like), the branch disappears from the catalog although the previous file is still on the phone.

**Where**
`plugins/il-supermarket-compare/core/sync.go`

**Fix**
Fall back to the newest cached file for that branch (with an age limit) and say in the UI that it is older.

## 12. Data race on the skipped-branches list during a sync

Labels: bug, P2

**Problem**
The race detector reports it: the list is appended without the lock while parse goroutines append with it.

**Where**
`plugins/il-supermarket-compare/core/sync.go` (parse loop)

**Fix**
Hold the same lock for both appends.

## 13. The outlier filter can set aside the correct price

Labels: bug, P2

**Problem**
Prices more than 4x from the median are set aside, with one vote per branch. With only two prices (6.50 and a mistyped 65.00) the cheap, correct one is removed. Three branches of one chain also outvote a second chain.

**Where**
`plugins/il-supermarket-compare/core/catalog.go` (`BuildCatalog`)

**Fix**
Take the median with one vote per chain, and only set prices aside when at least three chains list the product.

## 14. Fruit and vegetable category catches the wrong products

Labels: bug, P2

**Problem**
Ground black pepper, crushed tomatoes, fried onion, frozen strawberries and watermelon-flavoured gum are classed as fresh produce, while cucumbers fall under pantry and lemons and melons under other.

**Where**
`plugins/il-supermarket-compare/core/catalog.go` (`Categorize`)

**Fix**
Match produce on whole words with exclusions for processed forms, and add tests with these names.

## 15. Catalog tools screen recomputes its candidates on every engine event

Labels: performance, P2

**Problem**
`Catalog()` recomputes the name and duplicate candidates on each call (315 ms on a 33,967-product catalog on a server CPU), and it is re-read on every event while an AI run reports progress.

**Where**
`plugins/il-supermarket-compare/core/app/catalog.go`

**Fix**
Cache the counts until the catalog or the curation changes.

## 16. Catalog load decodes the products twice

Labels: performance, P2

**Problem**
`FromCatalog` marshals the already decoded products back to JSON and decodes them again, which adds start-up time and a large amount of short-lived memory.

**Where**
`plugins/il-supermarket-compare/core/shop/catalog.go`, `core/app/engine.go` (`loadCatalog`)

**Fix**
Decode the rows once, straight from the file.

## 17. AI records are loaded on the main thread at start-up

Labels: performance, P3

**Problem**
The app opens the engine in `Application.onCreate`, and that reads every AI record synchronously (about 250 ms for 37,000 records).

**Where**
`plugins/il-supermarket-compare/core/app/engine.go` (`Open`), `core/ai/enrich.go`

**Fix**
Load the records in the background, as the catalog already is.

## 18. Percent signs may render on the wrong side in Hebrew text

Labels: bug, P3

**Problem**
Strings such as `+5%` and `−20%` are built inside right-to-left text without direction marks. Needs a check on a device.

**Where**
`plugins/il-supermarket-compare/android/app/src/main/java/il/salzol/go/`

**Fix**
Wrap signed percentages in left-to-right isolates.

## 19. Confirm before deleting a saved list or replacing the cart

Labels: enhancement, P3

**Problem**
The trash icon deletes a saved list at once, and "לסל במקום הנוכחי" replaces the cart without asking. Neither can be undone.

**Where**
`plugins/il-supermarket-compare/android/app/src/main/java/il/salzol/go/Features.kt` (`ListsScreen`)

**Fix**
Ask first, or offer an undo.

## 20. Encrypt the AI key at rest

Labels: security, P3

**Problem**
The AI provider key is stored as plain text in the app's private storage.

**Where**
`plugins/il-supermarket-compare/core/app/engine.go` (state), Android side

**Fix**
Keep the key encrypted with a key from the Android Keystore.

## 21. The native app's CI workflow has never run

Labels: documentation, P3

**Problem**
`.github/workflows/salzol-native.yml` (tests, release build, emulator run) has no runs: Actions is not enabled on this fork.

**Fix**
Enable Actions in the repository's Actions tab and check the first run.

## 22. Some branches are never compared (no coordinates or unrecognised city)

Labels: bug, P3

**Problem**
77 of the embedded branches have no coordinates, so no location ever includes them. Names such as `ת"א` or a city inside the branch name are not recognised.

**Where**
`plugins/il-supermarket-compare/core/directory.go`, `directory.json`

**Fix**
Add the missing coordinates and more city spellings.

## 23. Price history chart on the product page

Labels: enhancement, P2

**Value**
See whether a "deal" is really cheaper than last week.

**Approach**
The engine already records price changes. Keep a short series per followed or frequently bought product and draw it on the product sheet. Size: M.

## 24. Share a shopping list to another phone (link or QR)

Labels: enhancement, P2

**Value**
Two people can build one list without a server or an account.

**Approach**
Encode codes and quantities in a `salzol://` link and QR code; opening it offers to merge into the cart. Size: M.

## 25. Price target alerts

Labels: enhancement, P2

**Value**
"Tell me when this is under ₪12 nearby" instead of an alert on any drop.

**Approach**
Store an optional target with each watched product and check it when notices are built. Size: S.

## 26. Suggest substitutes for items a branch does not sell

Labels: enhancement, P2

**Value**
A cheap branch that misses one item currently sinks in the ranking.

**Approach**
Offer the same product type and pack size by unit price, and show the total with substitutes. The older app had swaps. Size: M.

## 27. Best two-branch split

Labels: enhancement, P3

**Value**
The current split assumes every item is bought at its cheapest branch, which can mean many stops.

**Approach**
Search pairs of nearby branches and show the saving against the best single one. Size: S.

## 28. Nutrition labels and allergens

Labels: enhancement, P3

**Value**
See sugar, sodium and allergen warnings next to the price.

**Approach**
Optional lookup by barcode in Open Food Facts, cached on the phone. Say clearly where the data comes from. Size: M.

## 29. Home-screen shortcut and widget

Labels: enhancement, P3

**Value**
Scan at the shelf or see the cart total without opening the app first.

**Approach**
App shortcuts for scan and shopping mode first; a widget later. Size: S to M.

## 30. Accessibility pass: TalkBack labels, font scaling, touch targets

Labels: accessibility, P2

**Problem**
Some controls have no spoken label and several rows use fixed small text with one-line limits that clip at large font sizes.

**Where**
`plugins/il-supermarket-compare/android/app/src/main/java/il/salzol/go/`

**Acceptance**
Every control is named in TalkBack, the screens work at 200% font size, and touch targets are at least 48 dp.
