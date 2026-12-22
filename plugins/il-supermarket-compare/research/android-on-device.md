# On-device Android APIs for planned features

Checked 2026-12-22 against Google's pages. Nothing here was tried on a device.

## The limit that decides most of it: Hebrew

| API | Hebrew | Note |
| --- | --- | --- |
| [ML Kit Text Recognition v2](https://developers.google.com/ml-kit/vision/text-recognition/v2/languages?hl=en) | Not listed | Latin, Chinese, Devanagari, Japanese, Korean. Digits and prices should still be readable. |
| [ML Kit GenAI Speech Recognition](https://developers.google.com/ml-kit/genai/speech-recognition/android) | Not listed | Beta. |
| [ML Kit GenAI Prompt API](https://developers.google.com/ml-kit/genai/prompt/android) (Gemini Nano) | Not stated | [Supported devices](https://developers.google.com/ml-kit/genai) are recent flagships; many phones in use are not on the list. Per-app quota; foreground use. |
| Platform `SpeechRecognizer` | Unverified offline | Check on the phone with `checkRecognitionSupport` for `he-IL`. |

## Usable

| Feature | API | Note |
| --- | --- | --- |
| Capture a receipt | [ML Kit Document Scanner](https://developers.google.com/ml-kit/vision/doc-scanner) | Crops and cleans on the device, no camera permission, delivered by Play services. Reading the Hebrew still needs another step. |
| Read a receipt without AI | ML Kit Latin recognizer | Only if receipts print barcodes as digits: match barcode and price. Needs real receipts to confirm. |
| Read Hebrew text | Tesseract `heb`, or the user's own AI key (vision model) | Tesseract is weaker on real receipts and adds app size. The AI route sends the photo to the provider. |
| Send a list into the app | `ACTION_SEND` `text/plain` intent filter | Opens the paste screen with the shared text. |
| Send a list out | Sharesheet; QR with a small library | The code scanner already in the app can read QR codes. |
| Widget, quick scan | Jetpack Glance; Quick Settings tile | |
| Remind near a supermarket | Geofencing (Play services) | Needs background location permission. |
| Protect the AI key | Android Keystore | |

## Google's apps and cloud

| Route | Works for | Limit |
| --- | --- | --- |
| Gemini API with the user's key (already in settings) | Fully automatic receipt or note reading, result comes back to the app | The photo leaves the phone. On the unpaid tier Google [may use it to improve products and people may review it](https://ai.google.dev/gemini-api/docs/logs-policy). |
| Share to the Gemini app | No key needed | No documented way to get the answer back: the user copies it or shares it into the app. Whether it takes a photo and a question together is untested. |
| Google Lens | Reading text by hand | Found no documented API that returns text to another app. |

## Not now

- **Gemini Nano:** device coverage and no stated Hebrew support.
- **A bundled Gemma model:** [Gemma 4 E2B is a 2.58 GB download](https://developers.google.com/edge/litert-lm/models/gemma-4); Hebrew quality not checked.
- **[AppFunctions](https://developer.android.com/ai/appfunctions) (Gemini calling the app):** experimental, Android 16+, testing with Gemini needs a developer preview application.
- **[EmbeddingGemma](https://developers.googleblog.com/introducing-embeddinggemma/) for substitutes:** possible later; product types and pack sizes may be enough.

## Suggested order

1. Share a list into and out of the app.
2. Substitutes (engine work, no new API).
3. Receipt check: Document Scanner, then barcode digits on the device, with the AI key as fallback.
4. Widget and quick-scan tile.
