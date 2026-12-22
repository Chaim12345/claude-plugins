# סל זול – Android builds

## `salzol-native.apk` — the current app (Go engine, native screens), version 2.3

- New in 2.3: every item has a picture. Chain photos by barcode, then Open Food Facts, otherwise an icon for the kind of product; on the product page you can take your own photo.

- New in 2.2: price history on the product page, a notice at a target price, a two-branch split of the basket, a warning on branches with older price files, launcher shortcuts, and less writing and redrawing on each tap. Installs over 2.1.

- 64-bit ARM phones. Built with `android/build-go.sh` (`TARGETS=android/arm64`) and `./gradlew assembleRelease`.
- Signed with a release key that is kept outside this repository (set `SALZOL_KEYSTORE` and `SALZOL_KEYSTORE_PASSWORD` when building). **Versions before 2.1 were signed with throwaway keys, so uninstall the old app before installing this one; the cart, lists and settings are lost once.** Later versions signed with the same key install over it.
- Builds and passes the Go tests. This build has not been run on a device or emulator.
- Check the download against `SHA256SUMS`.

## `salzol-android-arm64.apk` — the older React Native app

Release build for 64-bit ARM phones (nearly all phones from 2017 on).

- Built from the commit that added it (`git log -1 -- releases/`), with `scripts/build-go.sh android`, `npx expo prebuild -p android` and `./gradlew assembleRelease -PreactNativeArchitectures=arm64-v8a`.
- Signed with the debug key, so it is for sideloading and testing, not the Play Store. Android may ask you to allow installs from this source.
- Not yet run on a physical device. CI runs it on an emulator with Maestro; see `.github/workflows/salzol-app.yml`.
- Check the download against `SHA256SUMS`.
