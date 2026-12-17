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
