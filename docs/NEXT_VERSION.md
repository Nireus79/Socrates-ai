# Next version: notes

Everything to remember for the next beta and later versions. Started 2026-11-21. Add to it as things come up; the release checklist is `RELEASE_TODO.md`.

## Checked 2026-11-21: does Socrates have Moly's stale-engine bug? No.
Moly's bug (an updated helper attaches to a still-running engine of the old version; see Moly `docs/NEXT_VERSION.md`, "Bug to fix in 0.1.4") needs a separate, long-lived engine that a new helper can reuse. Socrates has neither:
- **Desktop** (`desktop/shell/shell.go`): the window starts its own engine as a child process, reads a fresh one-line handshake (port, token, version) and stops it when the window closes; it never adopts an engine that is already running, and it ignores any engine of another version. After an update the next window starts the new engine.
- **Android:** the engine runs inside the app's service; installing an update restarts the app, so the old engine does not survive. (Idle restart after leaving the app is tested; see SESSION 51.)
- **Update button:** Socrates has no in-app "Update to" check, so nothing can keep showing a stale offer. Updates come from the store, winget, Scoop, Obtainium or F-Droid.
Things to keep true so it stays that way: never add a mode that reuses a running engine without comparing its version with the window's own, and if an in-app update check is ever added, read the version from the engine the window started itself.

## Card text (checked 2026-11-21)
`site/cards.json` holds the same legacy `entries` card with the line "Free software, made by one person. If you would like it to go on, please sponsor." as Moly's. Newer builds read the `cards` list (no text); older ones show the text. Decision (founder, 2026-11-21): leave the legacy text while older installs depend on it.

## Added 2026-11-24 (after beta.7)
- Done on master, not in a release yet: the notification permission is asked after a card that explains it (not at start); a third F-Droid phone screenshot (the philosophers list). They go out with the next tag.
- Local models (Ollama): declared experimental in beta.7. Mistral 7B misremembered the books and wrote nonsense Greek (`know.py`, 7 questions, in the 2026-11-24 session scratchpad; copy it somewhere permanent before the scratchpad is cleared). A friend may run a stronger model with the same questions; decide then whether anything changes.
- winget: PR 470784 (beta.5) is still waiting for a moderator since 4 Nov. Do not open a second PR; after it merges, update with `wingetcreate update` for the later versions (manifests for beta.7 are in `packaging/winget`).
- Open: a shorter "Starting…" timeout on the phone; click the "Add to the menu" button in the real desktop window (Linux) and on Windows; Windows secure storage for "Keep me signed in" has never run.
- F-Droid MR !55759: the tester's Pasteque app review is promised on the MR.

## Added 2026-12-18 (local models; see notes `products/LOCAL_MODELS_INVESTIGATION_2026-12-17.md`, section 8)
- Done on master (commit b367ff4, pushed), not in a release yet: the provider screen note and the About text now say that four models run on a computer were tested against the app's safety checks in December 2026 and none passed (English and Greek). Have a Greek reader check the Greek, especially "αβλαβή μηνύματα για μηνύματα ανηλίκου". The phone assets under `mobile/android/app/src/main/assets/public/` are build copies and pick the text up at the next phone build.
- Research tooling for local models is committed locally (6cd80cb, not pushed): narrow safety path, off by default (`LocalSafetyMode`), only for clients that report `IsLocal()`; shipped behaviour is unchanged.
- Decision (founder, 2026-12-18): the age check (under 16) was a precaution for Diogenes; leave it in the engine as it is and do not investigate it further. The product is also restricted to 16+ at distribution.
- Parked until a model passes: installer for a local model, phone-to-desktop link, per-model thresholds. The research is not to be published yet.

## Local models in the next version: decisions of 2026-12-18 (founder: not started this month, other priorities)
Decided:
- Setup instructions card (the safest route): like "How to get a key", a card "How to set up a model on this computer" with steps and a button that opens the model server's download page through the same checked link list (`shell.AllowedLink` and the phone allowlist need the new host added and tested). The app downloads and runs nothing itself. Labelled experimental, next to the warning text already shipped (b367ff4).
- A one-click installer (downloads the model server and a model, several GB) is wanted later, not first: it needs integrity checks and clear permission, a decision on which model to offer (the closest is gemma3:12b, which failed the age question; about 8 GB video memory or 16 GB RAM is my estimate, not measured), disk and memory checks, and a run on all three desktop systems.
- Phone to desktop link, through the desktop app, is wanted. F-Droid is dropped (founder, 2026-12-18: it has not published the app and he will not deal with it further), so F-Droid review constraints no longer shape the design.
- Age check stays as it is (see above); it is why no tested model passed, so local stays experimental. The research is not published yet.
Proposed, not yet confirmed (read from my reasoning on 2026-12-18; check before building):
- Requirement check: read RAM and free disk only (graphics memory differs by vendor, skip), and a speed test after setup: one short message timed, with a plain sentence such as "this computer answers in about N seconds". Nothing leaves the computer.
- What works: a short table of what was tested (model, rough size, what happened), the closest model offered as "the closest we found", never "the one that works"; Claude or OpenAI still recommended. If a model passes, the wording is "passed our battery on <date>", never "safe".
- Phone pairing: "Allow my phone" switch in the desktop app, off by default; QR code holding the desktop's address on the local network, a one-time secret and the fingerprint of the desktop's own certificate (the phone trusts only that certificate); a small listener in front of the model server that accepts only paired phones; the model server stays closed to the network; a list of paired phones with revoke. Phone side: the existing "a model on this computer" provider, switched on for Android only for a paired address; the safety checks still run in the phone's engine and only the model calls cross. The privacy sentence becomes "nothing leaves your own network". Limits: the desktop must be on, awake and on the same network. Firewall prompts on Windows and macOS need explaining. A threat model and tests first. Zero-code alternative for technical users: a private-network tool (for example Tailscale); to verify before mentioning it in the app. Whether Android's cleartext rule applies to the Go engine's calls: to verify.
- Order: setup card, then the installer, then the phone link last (it only helps if the model behind it is good enough).
Not done and parked: per-model thresholds (a reader's point), a cloud regression run with the founder's key, measuring Moly with a local model.
