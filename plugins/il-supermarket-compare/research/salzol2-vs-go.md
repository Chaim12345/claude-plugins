# Which codebase to keep: this Go app, or Salzol2

**Decision: keep the Go engine with the native Compose app.** Take ideas from Salzol2, not its code.

Checked on 22 Dec 2026, at Salzol2 commit `7ccbd7d`.

| | Go app (this repo) | Salzol2 (all Kotlin) |
|---|---|---|
| Builds as committed | Yes (after the Go library step) | No: `google-services.json` is missing |
| Release APK | 35.1 MB | 46.9 MB, with placeholder Firebase and signing files |
| Price rows kept | 65,116 of 65,116 on 16 real files from 8 branches | Not measured |
| Branch 1/2/6 gets another branch's file | Was present, fixed | Present |
| Coupon promotions | Excluded | Counted as ordinary prices |
| Advertised features that nothing calls | None found | Receipt scan, nutrition labels, price charts, QR share, delivery costs, family sync; widget and shortcuts not registered |
| Tests | Unit tests for engine, app layer and AI | Only Firestore rule tests, which need an emulator (not run) |

Why:

- The hard part of this app is reading the chains' files correctly. The Go engine has tests and a row-by-row audit for that. Salzol2 ported it, kept the branch bug and lost the coupon exclusion.
- Most of what Salzol2 adds is not reachable in the app, so switching would not gain those features. They would still need to be connected and tested.

Worth building here (see `BACKLOG.md`): price history chart, list sharing by link or QR, nutrition labels, and later receipt scanning.
