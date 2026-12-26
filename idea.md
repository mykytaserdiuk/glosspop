# GlossPop – Vocabulary cards that pop up in between

> Status: M0 implemented (core logic, database, CSV import, CLI, Wails prototype) · As of: 17.12.2026
> Open from M0: manual test of the prototype (focus, full screen, Spaces – see §9). No desktop app yet.
> This document is the source of truth for requirements and decisions.

## 1. Summary

GlossPop is a small desktop app that runs in the background (in the menu bar on macOS) and shows
**a learning card at regular intervals**:

- The card shows a **word in the target language**.
- Below it are **several answer options**: either **translations** or **images**.
- A click on the **correct** option → brief positive feedback, the card disappears.
- A click on a **wrong** option → the correct answer is highlighted, the card disappears,
  and the word lands in the **failed list**. After **X** more cards it comes up again.
- **Esc** → the card disappears immediately, without being graded.

Learning "on the side": no need to open a separate learning program, just one word every few minutes.

Technology: **Go**, **SQLite** database, own **settings window**, builds for several
operating systems – **macOS first** (MacBook).

## 2. Goals and non-goals

### Goals (MVP)

- Runs permanently and unobtrusively in the background (menu bar icon, no Dock icon).
- Shows a card at configurable intervals; quiet hours and pause are possible.
- Two card types: **choose the translation** and **choose the image**.
- Failed list with repetition after X cards.
- Target language and translation language freely selectable and switchable at any time.
- Import words (CSV) and manage them in the settings window.
- Everything local in SQLite, works completely **offline**, no telemetry.
- One build command produces a startable macOS app (`.app`).

### Non-goals (for now)

- No full spaced-repetition system like Anki (may come later, see §12).
- No cloud, no account, no synchronization.
- No mobile apps.
- No automatic translation in the MVP.

## 3. Terms

| Term | Meaning |
|---|---|
| **Target language** (`target_lang`) | The language being learned. The word on the card is in this language. |
| **Translation language** (`source_lang`) | The language of the answer options (usually the native language). |
| **Language pair** | Combination of target and translation language, e.g. `de → uk`. |
| **Concept** (`concept`) | One meaning, independent of language, e.g. "Hund". Has words in several languages and optionally an image. |
| **Term** (`term`) | The spelling of a concept in one language, e.g. `de: der Hund`, `uk: собака`. |
| **Card** | A concrete question: prompt + answer options. |
| **Distractor** | A wrong answer option. |
| **Failed list** | Concepts that were answered wrongly and will be repeated soon. |
| **X** (`retry_after`) | After how many answered cards a failed card shows up again. |

## 4. Flow from the user's perspective

1. Start the app (or automatically at login). Only an icon appears in the menu bar.
2. When the interval has elapsed, a card appears (default: top right, above all windows).
3. Reaction:
   - **correct option** → green flash (~0.4 s), card disappears.
   - **wrong option** → chosen option red, correct one green; after ~2 s (or click/Esc) the card disappears.
     The concept goes into the failed list.
   - **Esc** → card disappears immediately, no grading.
   - **no reaction** (timeout, e.g. 30 s) → same as Esc.
   - A click closes an answered card only from 1 s after the answer on (`CLICK_CLOSE_LOCK_MS` in the card page), so
     a double click or a quick second click does not hide the result unseen. Esc and ✕ close at once.
4. The next interval begins.

Menu bar menu: display "Next card around 14:35" · **Pause** (30 min. / 1 hour / until tomorrow / until further notice) ·
**Settings…** · **Quit**. **Show card now** exists only in **developer mode** (setting
`dev_mode`, default off, decided 20.12.2026): without it no card can be summoned manually; they come
only on schedule. A card that is still visible is replaced by the new one; unanswered, it counts as dismissed (as with
Esc). Statistics are in the settings window. If a card could not be shown, a line under the status says why
(daily limit, too few words, paused; see §5.1).

### Card sketch

```
┌───────────────────────────────────────┐
│ DE → UK                        ✕ Esc  │
│                                       │
│          der Schmetterling            │
│                                       │
│   [1] метелик        [2] бджола       │
│   [3] жук            [4] мураха       │
└───────────────────────────────────────┘
```

In image mode, four images in a 2×2 grid replace the words.
Operation with the mouse or with the keys **1–4**; **Esc** closes.

### Card back: example sentences (decided 25.12.2026)

```
┌───────────────────────────────────────┐
│ DE → UK                     ↩   ✕ Esc │
│ Beispielsätze mit „warten“            │
│ [A1] Ich warte vorne.                 │
│      Я чекаю попереду.                │
│ [B1] Wir warten seit einer Stunde …   │
│      EN We have been waiting …        │
│ Sätze: Netzverb (www.verben.de) …     │
└───────────────────────────────────────┘
```

- After the answer, when the word has example sentences, a **"?"** button appears at the top right (key `?`). It turns
  the card over: the back shows up to three sentences in the target language, ordered by level (A1 first, sentences
  without a level after them, otherwise in the stored order), each with its translation into the source language. A
  sentence without one shows the English translation with an `EN` tag, or none.
- The sentences reach the page **only with the answer** (`POST /api/card/answer` → `examples`, `exampleSource`):
  before the answer they would give the solution away (§8.2 rule "the frontend does not grade").
- With sentences an answered card stays at least 2.5 s (instead of 0.4 s after a correct answer), and pointing at the
  "?" keeps it open. The first turn calls `POST /api/card/hold`: the app no longer closes the card after the
  feedback but only when it is closed, at the latest after `app.HoldTime` (5 min., a safety net for a page that never
  reports back); the countdown bar disappears. **Esc** on the back turns it back to the front, Esc on the front
  closes; a click closes only on the front (the sentences on the back can be selected).
- **Offline rule:** the card only shows stored sentences. They come from the term sheet ("Begriff hinzufügen …" /
  "Begriff bearbeiten": group "Beispielsätze" with sentence, translation, level, remove; at most 10 per language) or
  from "Nachschlagen" there (§8.10), never from a request while a card is shown.
- **verben.de** lists about ten sentences per word (from Tatoeba), German with an English translation only and
  **without a level**. The lookup suggests three of them, the shortest, the longest and one in between (simple to
  harder), with level "unknown"; the user can translate them and set a level. The card names the source
  ("Netzverb (www.verben.de), CC BY-SA 4.0, and Tatoeba, CC BY 2.0 FR") when a shown sentence came from there.
- **CSV and starter decks (decided 26.12.2026):** the CSV format has example columns (§8.6). Every word of the
  starter decks has one sentence of our own (German, Ukrainian, English; level = the word's level), written for
  GlossPop and not taken from verben.de or Tatoeba, so the card shows no source note for them. Imported sentences are
  stored with source `import`; importing again (also the automatic starter deck update) replaces only those and keeps
  the user's own. Editing an imported sentence or its translation in the term sheet makes it the user's own.
- Open: sentences per preposition in "Verb hinzufügen …"; a level per sentence from another source (satzapp.de has
  levels but no translations).

### Hard words: unclear translations (26.12.2026, steps 1 and 2 implemented)

**Problem.** Abstract words have no one-word translation that is clear on its own. `nachhaltig → сталий` is
correct, but `сталий` also means "stable, constant"; the distractors (`суворий`, `зрозумілий`, `цілеспрямований`)
are adjectives of the same kind and fit just as vaguely. The learner guesses instead of recognizing the meaning.
The example sentences would help, but they only come after the answer (they carry the translation).

**Idea: hints that never give the answer away.** A hint may only use information that every option has in the
same form, or that is in the target language. Three parts, the first two before the answer:

1. **Context on the front (target language).** Under the prompt a small line shows the word in use, the word
   highlighted: *„Das Unternehmen setzt auf **nachhaltige** Verpackungen.“* Source: the shortest stored example
   sentence of the target language (only the sentence, never its translation). This is safe in `translate` mode:
   the German sentence does not tell which Ukrainian option is right. Not in `reverse` mode (§5.4), where it would.
   Later a dedicated short collocation per concept (`nachhaltige Entwicklung`) can replace the sentence.
2. **Bridge language under every option.** A grey second line per option in a third language, `hint_lang`
   (default `en`, never one of the pair's languages): `сталий` / *sustainable*, `суворий` / *strict*. Shown only when
   **every** option has a term in that language, otherwise on none, so that no option stands out. All starter words
   have an English term, so this works without new data. Learners who do not know English switch it off.
3. **Meaning after the answer.** Feedback and back of the card explain instead of only marking:
   - the correct option lists all its translations (primary and synonyms, `|` in the CSV) and the gloss
     (`terms.note` of the main word): *сталий, екологічний, довготривалий – про розвиток, ресурси*;
   - a wrong chosen option says what it really means in the target language: *суворий = streng*. The distractor is a
     concept, so its target term is known; learning from the confusion costs no extra data;
   - the back gets a block "Bedeutung" (translations, gloss, bridge term) above the example sentences.

**Which words get hints.** Setting `hints` = `off` | `hard` | `always` (default `hard`). A concept is *hard* when
- it carries the tag `schwer` (set by the deck author in the CSV `tags` column), or the user marked it with
  "Übersetzung unklar" (below), or
- it is in the failed list (the card is a repetition), or
- it has at least 3 answers and an error rate of at least 40 %.

The explanation after the answer (part 3) comes with every translation card while `hints` is not `off` and the
switch `explain_answers` ("Nach der Antwort erklären", default on) is on (`Card.Explain`); parts 1 and 2 only for
hard words (or every card with `always`), never on image cards. The two extras can be switched off separately
(decided 26.12.2026): `hint_lang` = none hides the bridge word, `explain_answers` = off the explanation.

**Implementation.** `quiz.HintsFor(candidate, inFailedList, hints)` decides; `quiz.SplitContext` finds the
inflected word in the sentence (`nachhaltige`) by the stem of the prompt's main word, without article, `sich` and
the preposition. `quiz.Repository.HintData` (store: shortest sentence, word in `hint_lang`, gloss) is asked only
for the card's options. The card gets `Card.Context` (`before`/`word`/`after`), `Option.Hint` and `Card.Explain`;
`POST /api/card/answer` adds `correctTerms`, `correctNote`, `correctHint` and, after a wrong answer,
`chosenMeaning`. The card window grows by the context line and one line per option row (`cardHeight`). The second
line of an option exists before the answer only for the bridge word; without one, the room goes to the prompt and
the line is added after the answer only where it says something (no empty lines under the options). After the
answer the second line of the right option shows its other translations, that of the wrong choice `= streng`; the
"?" turns the card to "Bedeutung" and the sentences. Grading, failed list and selection stay unchanged.

**"Übersetzung unklar".** On the back a small button (and key `u`) tags the concept `unklar`
(`PUT /api/concepts/{id}/unclear`). Settings → Wörter shows the badge "unklar" and, while words are marked, a filter
"Nur unklare (n)": the user opens the term sheet and fixes the word (synonyms, gloss "Erklärung", a better
sentence). The sheet of a marked word has a switch "Als unklar markiert"; saving with it off removes the mark. The
mark also counts as *hard*, so the word gets hints until it is fixed, and importing a deck again keeps it. This
turns a vague feeling into a to-do list instead of a guess on every card.

**Starter decks.** The `advanced` deck has the columns `tags` and `note_uk`: 18 abstract words carry the tag
`schwer`, synonyms in the `uk` column (`сталий|екологічний|довготривалий`) and a gloss, among them `nachhaltig`, `die Einstellung` (ставлення, also "setting"), `die Maßnahme` (захід, also "west"/"event"),
`die Förderung`, `der Aufwand`, `der Ansatz`, `die Abstimmung`, `die Rücksicht`, `belastbar`, `umständlich`. Still
open: the same review for B1 words of `basics`.

```
┌─────────────────────────────────────────────┐
│ DE → UK                              ✕ Esc  │
│                 nachhaltig                  │
│   „Das Unternehmen setzt auf nachhaltige    │
│    Verpackungen.“                           │
│  [1] сталий             [2] суворий         │
│      sustainable            strict          │
│  [3] зрозумілий         [4] цілеспрямований │
│      understandable         determined      │
└─────────────────────────────────────────────┘
```

**Steps.**
1. ✓ Without a migration: `hints` and `hint_lang` settings (Lernen → Schwere Wörter), context line (at most two
   lines), bridge line, meaning of the chosen distractor and all translations in the answer.
2. ✓ "Übersetzung unklar" (tag, filter in Wörter, switch in the term sheet), gloss "Erklärung" in the term sheet,
   CSV column `note_<lang>`, starter-deck review of `advanced`.
3. Later: a dedicated collocation field per concept (new migration) instead of the shortest sentence; distractors
   for hard words from another meaning field (needs data, not decided).

Open points: question 10 in §11.

### Card states

```mermaid
stateDiagram-v2
    state "Waiting" as Idle
    state "Card visible" as Visible
    state "Feedback correct" as Correct
    state "Feedback wrong" as Wrong

    [*] --> Idle
    Idle --> Visible: interval elapsed / "Show card now" (developer mode only)
    Visible --> Correct: correct option
    Visible --> Wrong: wrong option
    Visible --> Idle: Esc / timeout
    Correct --> Idle: after approx. 0.4 s
    Wrong --> Idle: after approx. 2 s, click or Esc (concept goes into failed list)
    Correct --> Back: "?" (only with example sentences)
    Wrong --> Back: "?" (only with example sentences)
    Back --> Idle: ✕ / Esc on the front / after 5 min.
```

## 5. Learning logic

### 5.1 Choosing the next card

Order of priorities:

1. **Due failed card** – the oldest due card from the failed list.
   *Changed 26.12.2026:* a due card that was among the last X cards (X = `retry_after`) waits. Esc and timeout leave
   a due card due (§5.2), so a dismissed card used to come back after a single other card, again and again.
2. **New concept** – never shown before, as long as the daily limit for new words (default 10) has not been reached
   (beyond it only as in step 4).
   New concepts come in deck order. If known concepts also exist, a new one is chosen with only 1/3 probability,
   so that repetition and new material mix.
   **Preposition share** (decided 25.12.2026): when verbs with a preposition (tag `praeposition`) and other words
   can both be asked, the kind is drawn first – verbs with a preposition with the chance `preposition_share_percent`
   (default 30 %) – and steps 2 to 5 then only look at that kind. If only one kind is available, the share is
   ignored. Due failed cards (step 1) always come first.
   *Refined 25.12.2026:* the kind is drawn from every eligible concept (after level and category filters), not only
   from those selectable right now, so at 100 % a verb with a preposition is asked even while they are all recent
   or waiting in the failed list (step 5 then picks one of that kind). Only when the drawn kind has nothing to ask
   at all (e.g. all new and the daily limit reached) does a word of the other kind come.
   *Changed 26.12.2026 (recent buffer before kind):* below 100 % (and above 0 %) the drawn kind no longer falls back
   to a recent concept while the other kind still has a fresh one. Steps 2 and 3 are tried for the drawn kind, then
   for the other kind; only then do steps 4 and 5 come. Reason: the few known verbs
   with a preposition came back after a few cards once the daily limit was reached. At exactly 100 % or 0 % the
   kind stays strict as described above.
3. **Known concept** – weighted random: `weight = (1 + 4 × error rate) × (1 + days since last shown)`,
   days capped at 7. Higher error rate and longer since last shown → higher chance.
   Steps 2 and 3 skip the last 15 shown concepts (`quiz.DefaultRecentBuffer`; *raised from 5 on 26.12.2026*, because
   the few known words of a young deck came back after only six cards).
4. **New concept beyond the daily limit** (*decided 26.12.2026*) – if every known concept was among the last 15 shown
   (a failed one outside them that is not due yet still counts as not recent), a new concept comes even though the
   daily limit is reached: a new word beats a repetition. Deck order, drawn kind first; at a share of 0 or 100 % only
   the known concepts of that kind count. The limit so only gives way while fewer known words exist than the recent
   buffer holds (a young deck, many cards per day). It holds with `new_per_day` = 0 and while no concept is known
   yet (then `quiz.ErrDailyLimit`). Reason: with the default of 10 new words and a card every 15 minutes, the same
   10 words filled a whole day.
5. **Fallback** – if none of these applies (e.g. a very small deck), everything except the most recently shown concept is allowed.
   *Changed 26.12.2026:* the fallback prefers what was shown longest ago – concepts outside the recent list, else the
   older half of it (weighted pick within) – and, below 100 % and above 0 % preposition share, looks at both kinds at
   once. Reason: once the daily limit for new words was reached, the few known words came back after one or two
   cards, and a single known verb with a preposition every time its kind was drawn.
   If that is empty too, no card appears.
   *Decided 26.12.2026:* "no card" is never silent. The quiz names the reason (`quiz.ErrDailyLimit`: the words left
   are new and the daily limit is reached; `quiz.ErrTooFewConcepts`: pair plus level and category filters leave too
   few words). The menu bar shows it under the status line ("Keine Karte: …", also "pausiert" when "Show card now"
   meets a pause) for the rest of the day, until a card is shown or the settings change. The Learning tab checks
   the current settings (`noCard` in the settings view) and explains limit or filter below the answer settings.
   The selection itself is unchanged.

Additionally:

- The same concept does not appear twice in a row (buffer of the last ~5 concepts).
- Only concepts that are complete for the active language pair are eligible
  (word in both languages; in image mode: word in the target language + image).

### 5.2 Failed list and repetition after X

Instead of counting down a counter in every failed card, there is a global counter
`answered_seq` (number of all **answered** cards):

- Wrong answer → entry in `failed_queue` with `due_seq = answered_seq + X` (default X = 5).
- A failed card is due when `answered_seq >= due_seq`.
- If it is answered **correctly** on repetition → removed from the failed list
  (configurable: only after N correct answers in a row, default N = 1).
  A correct answer **before** the card is due (it can come early through the fallback or the preposition share,
  §5.1) is not the repetition: the entry stays unchanged (decided 25.12.2026).
- If it is answered **wrong** again → `due_seq` is set anew.
- **Esc and timeout** do not count as answered and do not increase `answered_seq` (assumption, see §11).
  A dismissed due card stays due but skips the next X cards (§5.1, step 1).
- A repeated card can be subtly marked as "repetition".

### 5.3 Distractors (wrong options)

- Default: 4 options (configurable 2–6), of which 1 is correct.
- Distractors preferably come from the same deck and with the same part of speech (`pos`), if known.
- Before that, distractors are of the same kind as the asked word: a verb with a preposition (tag `praeposition`)
  gets other verbs with a preposition, any other word no verb with a preposition. The other kind is only used when
  too few candidates of the same kind are left.
- No duplicate texts (or images) among the options; no synonym of the correct answer.
- Order of the options is random.
- If there are too few candidates, the number of options is reduced (minimum 2), otherwise the card type is skipped.

### 5.4 Card types

| Type (`mode`) | Prompt | Options | MVP |
|---|---|---|---|
| `translate` | Word in target language | Words in translation language | yes |
| `image` | Word in target language | Images | yes (M3) |
| `reverse` | Word in translation language | Words in target language | later |
| `image_reverse` | Image | Words in target language | later |

Selectable in the settings: translation only, image only, or mix (with ratio).

## 6. Languages

- Languages are stored as ISO 639-1 codes (`de`, `en`, `uk`, `pl`, …).
- Data is organized **per concept** (a concept has words in many languages). This way
  a deck works for every language pair for which words exist, and switching is trivial.
- Learning progress is stored **per language pair and card type**. Switching from `de → uk`
  to `en → uk` therefore starts with its own progress; the old one is preserved.
- In the settings window: selection of target and translation language, a "Swap" button, and a display of
  how many concepts are available for the selected pair.
- The language of the app UI is independent of this (see §11).

## 7. Settings window

| Area | Settings (default value) |
|---|---|
| **Languages** | Target language, translation language, swap |
| **Schedule** | Interval min./max. (10–20 min., random in between), quiet hours (22:00–08:00), active weekdays, card timeout (30 s) |
| **Learning** | Card types or mix, number of options (4), X = repeat after (5), correct answers to leave the failed list (1), new words per day (10), share of verbs with a preposition (30 %) |
| **Card** | Position (top right / center / …), size (Small / Medium / Large), duration of the error feedback (2 s) |
| **Words** | Decks, CSV import, add/edit/delete concept, assign image, view/clear failed list |
| **Statistics** | shown / correct / wrong, cards per day (correct / wrong / not answered), current failed list, streak (days in a row), per deck and per word: how many words were shown and how often (correct / wrong / not answered) |
| **System** | Autostart at login, hide settings window when switching to another app (default on), database location, backup/export, updates: check automatically (default off), "Nach Updates suchen …" (Check for updates …) (§8.8), look up words on verben.de (default off, §8.10) |

All settings live in the SQLite database (table `settings`), not in a separate file.

**Implementation** (as of 20.12.2026): `frontend/settings/`, opened via "Einstellungen …" (Settings …) in the menu bar. It is a
working settings window: every change is saved immediately (`PUT /api/settings`, validation in Go) and takes effect
without a restart; a new schedule reschedules the next card. Decisions compared to the table above:

- Toolbar with one button per area instead of a sidebar – the usual macOS pattern for settings windows.
- The window closes (is hidden) as soon as the user switches to another app: without a Dock icon and Cmd+Tab it
  could otherwise only be found again behind other windows through the menu bar. GlossPop's own dialogs
  (e.g. the update check) leave it open. The next time it opens, it shows the pane that was visible last.
- **Theme** is dropped from the UI: card and window follow the macOS appearance (HIG "Dark Mode").
  The key `theme` remains in `settings` for now but is not used.
- The switch "Nachts keine Karten zeigen" (Show no cards at night) = quiet hours on/off (off saves `quiet_from`/`quiet_to` empty).
- New setting `card_size` (`small`/`medium`/`large`, default `medium`).
- New setting `dev_mode` (area System → Developer), see §4.
- "Beim Anmelden starten" (Start at login) creates a LaunchAgent (`~/Library/LaunchAgents/<bundle ID>.plist`), only in the
  installed `GlossPop.app`, not in the development build.
- "Verb hinzufügen …" (Add verb …) in Wörter adds verbs with prepositions (§8.10); "Nachschlagen" in the term sheet
  looks up any German word on verben.de (§8.10).
- "Fehlerliste leeren …" (Clear failed list …) empties the failed list of the active pair after a confirmation;
  progress and the answer log are kept.
- Wörter lists every deck with its number of concepts; "Entfernen …" (Remove …) deletes a deck with its words and
  learning data after a confirmation (`DELETE /api/decks/{id}`). A removed starter deck is not imported again, so
  removing every deck leaves the database empty.
- **Starter decks stay current** (decided 25.12.2026): `meta.starter_decks` records a SHA-256 per starter deck file.
  At start a new starter deck is imported, and a changed one is imported again if the deck still exists (new words
  added, changed words updated – including edits the user made to starter words –, progress kept). A database that
  had words before its first start gets none of the starter decks present at that time. Databases from before this
  change count `basics` and `prepositions` as known; a missing `prepositions` deck is still imported once if the
  oldest deck of the database is older than that deck (21.12.2026), because such a database was seeded before it
  existed and never got it. When a starter verb gains a case notation
  (`warten auf` → `warten auf (+Akk.)`), its import key is renamed first, so progress is kept and nothing is duplicated.
- **Starter decks** (`assets/decks/`): `basics` (everyday words, A1/A2 by our own
  estimate so the level filter can hide them; until 25.12.2026 they had no level and showed under every filter),
  `prepositions` (verbs with a fixed preposition and case, tag `praeposition`) and `advanced` (nouns, adjectives and verbs at B2 and above). The levels
  were meant to come from www.verben.de (Netzverb, CC BY-SA 4.0); it rate-limited the batch download (HTTP 429)
  after a few dozen pages, so 34 verb levels and one noun level come from there and the rest are our own estimate
  (Profile Deutsch / Goethe word lists). The deck headers say so; the translations are our own. The app does not ask
  verben.de for them.
- "Anteil Verben mit Präposition" (Share of verbs with a preposition) in Lernen sets `preposition_share_percent` (§5.1).
  The slider is disabled (with a tooltip) when no verb with a preposition exists or the category filter leaves none
  of them; `prepositionCategories` in `GET /api/settings` lists the categories that hold them.
- "Backup exportieren …" (Export backup …) opens the native save panel (the webview cannot download) and writes a
  consistent copy of the database there (`VACUUM INTO`, includes the WAL). There is no restore in the UI yet: quit
  GlossPop and replace `glosspop.db` with the copy.
- "CSV importieren …" (Import CSV …) opens the file-open panel; the page sends the file text to
  `POST /api/decks/import?name=<file name without extension>` (format §8.6, max. 8 MB). Importing the same file again
  updates the deck. The toast warns when the file has no column for a language of the active pair.
- "Begriff hinzufügen …" (Add term …) and a click on a row of the word table open a sheet for the words of the active
  pair's two languages (several separated by commas, the first is the main word), part of speech, category, level and
  deck. New terms go to the deck `Meine Wörter` unless another deck is chosen; other languages of a concept are kept.
  When the main word of the import key's language changes, the key follows it, so re-importing the corrected CSV file
  updates the concept instead of duplicating it. API: `GET/PUT/DELETE /api/concepts/{id}`, `POST /api/concepts`.
- Statistik shows the current and the longest streak (days in a row with at least one answered card, over all pairs;
  without an answer today the streak counts up to yesterday) and a stacked bar chart of the last 14 days for the active
  pair with three segments per day: correct (green, at the baseline), wrong (red) and not answered (grey, on top: cards
  closed with Esc or by timeout), with legend, hover tooltip and table view; the y-axis maximum counts all three. Days are
  local calendar days. Unanswered cards only appear in the chart: they are no answers (§5.2), so they never count
  towards the streak or the answered counts.
  **Decision (24.12.2026):** removing a deck or a term does not shorten the streak or the chart. Both read
  `answer_history` (migration 0006: one row per correct or wrong answer, without a concept reference, filled from
  `answer_log` on upgrade), because `answer_log` rows are deleted with their concept. The grey segment reads
  `unanswered_history` (migration 0008, 25.12.2026: one row per dismissed or timed-out card, also without a concept
  reference, filled from `answer_log` on upgrade); it is a table of its own so that `answer_history` keeps only answers.
  No placeholders are left in the settings window.
- **Statistics per deck and per word** (25.12.2026): below the chart, Statistik lists every deck with "Gezeigt: N von
  M" (words of the active pair shown at least once), a bar for that share and the cards from the deck (correct / wrong /
  not answered); with more than one deck an "Alle Decks" row adds them up. A word table shows every word of the pair
  with its deck and its counts, sortable by every column (default: most shown first), searchable, filtered by deck and
  by shown / never shown; never shown words are grey. Counts are per pair over all card types and come from `progress`
  (`times_shown` − correct − wrong = not answered), so they go with a removed term or deck – unlike the chart and the
  streak. API: `wordStats` and `deckStats` in `GET /api/settings`. When a word was shown (first, last, every showing
  with time, result and response time) follows in M4.
- **Word statistics as CSV** (26.12.2026): "CSV exportieren …" next to the filters of the word table saves the words of
  the active pair that were shown at least once (filters do not apply) through the native save panel, as the backup
  does. Columns: `<target>,<source>,deck,shown,correct,wrong,unanswered` (language codes as in §8.6), UTF-8 with a BOM
  so spreadsheet apps read umlauts, comma as separator. The button is disabled while no word was shown.
- **Week plan, calendar and own blocks** (decided 25.12.2026): Zeitplan shows a "Wochenplan" with one bar per day
  for seven days (week by week back and forward). Colors say when cards may appear and why not – calendar event,
  own block, quiet hours, inactive weekday, pause – with the current time and the next planned card; the precedence
  for overlaps is pause > weekday > quiet hours > own block > calendar. The backend computes the segments
  (`scheduler.Config.Timeline`, `GET /api/schedule/preview?from=YYYY-MM-DD&days=7`); the page only draws them.
  A click on an event ignores that occurrence or its whole series (by ICS `UID`), and the calendar list has a switch
  per series; ignores are kept per UID and survive a re-import. "Kalender entfernen …" deletes events and ignores.
  Own blocks ("Eigene Sperrzeiten") are weekly (weekdays plus a time span; an end before the start runs into the
  next day) or one-off (date plus time span). Event titles are stored locally to show them, never logged.
  Recurring events are still expanded one year from the import. Exceptions count (25.12.2026): `EXDATE` removes an
  occurrence (an all-day `EXDATE` every occurrence on that date), a `RECURRENCE-ID` event replaces its occurrence
  (moved: blocks only the new time; `STATUS:CANCELLED`: blocks nothing), and cancelled events are skipped.
- Switching the language pair takes effect at once: the next card uses the new pair (the quiz config is replaced on
  save), progress and failed list stay per pair (§6). The settings view carries `pairCounts` for every pair, so
  "N Begriffe sind für … verfügbar" is shown while choosing, before the change is saved. Word list, failed list and overall statistics show real data.

## 8. Technology

### 8.1 Stack

| Area | Choice | Rationale |
|---|---|---|
| Language | Go (current stable version) | Requirement; one binary per OS |
| GUI | **Wails v3** (v3.1.0, stable since 01.11.2026; prototype in `spike/wails-card/`) | Tray/menu bar, multiple windows, frameless always-on-top windows, non-activating panel on macOS, UI in HTML/CSS → nice cards easy to build, uses the system WebView |
| Frontend | Vanilla TypeScript + CSS (Svelte, if the settings become complex) | few dependencies |
| Database | SQLite via `modernc.org/sqlite` | pure Go, no cgo for the DB → simpler builds for Windows/Linux |
| Migrations | embedded SQL files (`embed`), version via `PRAGMA user_version` | no additional library needed |
| Logging | `log/slog` | standard library |
| Tests | `testing`, table-driven, fake clock | core logic testable without GUI |

#### GUI alternatives (confirm decision in M0)

| Option | Pros | Cons |
|---|---|---|
| **Wails v3** | Tray, multi-window, frameless, always-on-top, window position, `NSPanel` (non-activating); web UI; plain HTML without a Node build possible | `/wails/runtime.js` is loaded for `ExecJS`/events (comes from the Go module, no npm); returning focus to the previous app needs its own cgo addition |
| Wails v2 | stable | only one window, no tray → poor fit |
| Fyne | pure Go, one codebase, simple | always-on-top and window positioning (as far as currently known) not provided → popup card difficult |
| Gio | pure Go, very flexible | very low-level, lots of manual work for tray and windows |
| Native per OS (cgo/Objective-C) | best integration | separate code per operating system |

Important: the core logic (selection, failed list, scheduler, database) does not know the GUI. This keeps
switching the GUI framework possible.

### 8.2 Architecture

```
┌──────────────────────────────────────────────────────────────┐
│ UI (Wails): menu bar · card window · settings window          │
│             frontend (HTML/CSS/TS) only displays, never grades │
└───────────────────────────┬──────────────────────────────────┘
                            │ service methods (bindings)
┌───────────────────────────▼──────────────────────────────────┐
│ internal/app – connects scheduler, quiz, store; lifecycle     │
└──────┬──────────────────────┬─────────────────────┬──────────┘
       │                      │                     │
┌──────▼───────┐   ┌──────────▼─────────┐   ┌───────▼────────┐
│ scheduler    │   │ quiz               │   │ settings       │
│ when comes   │   │ selection, distrac-│   │ typed          │
│ the next     │   │ tors, grading,     │   │ struct +       │
│ card (Clock) │   │ failed list        │   │ defaults       │
└──────────────┘   └──────────┬─────────┘   └───────┬────────┘
                              │ interfaces           │
                   ┌──────────▼──────────────────────▼────────┐
                   │ store – SQLite, migrations, repositories  │
                   └──────────────────────────────────────────┘
```

Flow of a card:

1. `scheduler` reports "due" → `app.ShowNextCard()`.
2. `quiz.Next()` chooses concept and distractors → returns a `Card` DTO
   (`id`, `mode`, `prompt`, `options[]`, `isRepeat`) – **without** marking the correct answer.
3. The card window is shown.
4. Click → `app.Answer(cardID, optionID)` → `quiz.Evaluate()` → result `{correct, correctOptionID}`;
   `store` updates progress, failed list, and log.
5. Frontend shows feedback and closes the card; `scheduler` plans the next interval.

### 8.3 Package structure

✓ = exists since M0; everything else is planned.

```
glosspop/
├── cmd/
│   ├── glosspop/          # Desktop app (main) – from M1
│   └── glosspop-cli/      # ✓ CLI: import, quiz in the terminal, statistics, settings
├── internal/
│   ├── app/               # ✓ card flow (controller), HTTP API for the pages, starter deck – without Wails
│   ├── quiz/              # ✓ pure learning logic, no I/O
│   ├── scheduler/         # ✓ intervals, quiet hours, weekdays, pause, wake-up
│   ├── settings/          # ✓ settings struct, defaults, validation
│   ├── store/             # ✓ SQLite access
│   │   └── migrations/    # ✓ 0001_init.sql
│   ├── importer/          # ✓ CSV/TSV import
│   └── platform/          # ✓ autostart (LaunchAgent) – *_darwin.go, stub for other OSes
├── frontend/              # ✓ settings/ (settings window), card/ (card), embed.go
├── assets/
│   ├── decks/             # ✓ starter decks basics, prepositions, advanced (de/uk/en, §7)
│   └── icons/
├── spike/wails-card/      # ✓ Wails prototype (own Go module, not shipped)
├── build/                 # Info.plist, .icns, Windows resources – from M4
├── Makefile               # ✓
├── idea.md
├── AGENTS.md
└── CLAUDE.md
```

### 8.4 Database schema

`internal/store/migrations/` is authoritative (currently up to `0007_schedule_blocks.sql`). Overview:

```sql
-- Timestamps: Unix seconds (UTC) as INTEGER. Language codes: ISO 639-1.

CREATE TABLE decks (
  id         INTEGER PRIMARY KEY,
  name       TEXT NOT NULL UNIQUE,
  created_at INTEGER NOT NULL
);

CREATE TABLE concepts (
  id         INTEGER PRIMARY KEY,
  deck_id    INTEGER NOT NULL REFERENCES decks(id) ON DELETE CASCADE,
  import_key TEXT NOT NULL,       -- "<language>:<main word>" of the first language column; UNIQUE(deck_id, import_key)
  image_path TEXT,                -- relative to the images folder
  pos        TEXT,                -- part of speech (noun, verb, …) for matching distractors
  tags       TEXT,
  created_at INTEGER NOT NULL
);

CREATE TABLE terms (
  id         INTEGER PRIMARY KEY,
  concept_id INTEGER NOT NULL REFERENCES concepts(id) ON DELETE CASCADE,
  lang       TEXT NOT NULL,
  text       TEXT NOT NULL,
  is_primary INTEGER NOT NULL DEFAULT 1,  -- 0 = synonym
  note       TEXT,                         -- gloss of the main word (CSV note_<lang>, "Erklärung"); kept when words change
  UNIQUE (concept_id, lang, text)
);
CREATE INDEX idx_terms_lang ON terms(lang, concept_id);

CREATE TABLE progress (
  concept_id    INTEGER NOT NULL REFERENCES concepts(id) ON DELETE CASCADE,
  target_lang   TEXT NOT NULL,
  source_lang   TEXT NOT NULL,
  mode          TEXT NOT NULL,     -- translate | image | …
  times_shown   INTEGER NOT NULL DEFAULT 0,
  times_correct INTEGER NOT NULL DEFAULT 0,
  times_wrong   INTEGER NOT NULL DEFAULT 0,
  first_shown_at INTEGER,          -- for the daily limit of new words
  last_shown_at INTEGER,
  PRIMARY KEY (concept_id, target_lang, source_lang, mode)
);

CREATE TABLE failed_queue (
  concept_id     INTEGER NOT NULL REFERENCES concepts(id) ON DELETE CASCADE,
  target_lang    TEXT NOT NULL,
  source_lang    TEXT NOT NULL,
  mode           TEXT NOT NULL,
  due_seq        INTEGER NOT NULL,  -- due when answered_seq >= due_seq
  correct_streak INTEGER NOT NULL DEFAULT 0,
  added_at       INTEGER NOT NULL,
  PRIMARY KEY (concept_id, target_lang, source_lang, mode)
);

CREATE TABLE answer_log (
  id                INTEGER PRIMARY KEY,
  concept_id        INTEGER NOT NULL REFERENCES concepts(id) ON DELETE CASCADE,
  target_lang       TEXT NOT NULL,
  source_lang       TEXT NOT NULL,
  mode              TEXT NOT NULL,
  result            TEXT NOT NULL,   -- correct | wrong | dismissed | timeout
  chosen_concept_id INTEGER,
  response_ms       INTEGER,
  shown_at          INTEGER NOT NULL
);

-- Answers without a concept reference: they survive removing a deck or term,
-- so the streak and the daily chart do not shrink (migration 0006).
CREATE TABLE answer_history (
  id          INTEGER PRIMARY KEY,
  target_lang TEXT NOT NULL,
  source_lang TEXT NOT NULL,
  correct     INTEGER NOT NULL,      -- 1 correct, 0 wrong
  shown_at    INTEGER NOT NULL
);

-- Cards closed without an answer, likewise without a concept reference: the
-- grey "not answered" segment of the daily chart (migration 0008). Kept apart
-- from answer_history so they never count towards the streak (§5.2).
CREATE TABLE unanswered_history (
  id          INTEGER PRIMARY KEY,
  target_lang TEXT NOT NULL,
  source_lang TEXT NOT NULL,
  result      TEXT NOT NULL,         -- dismissed | timeout
  shown_at    INTEGER NOT NULL
);

-- Calendar import (migrations 0004, 0007): one row per occurrence, expanded a year ahead.
CREATE TABLE calendar_events (
  id       INTEGER PRIMARY KEY,
  start_at INTEGER NOT NULL,
  end_at   INTEGER NOT NULL,
  uid      TEXT NOT NULL DEFAULT '',  -- ICS UID: identifies the series
  title    TEXT NOT NULL DEFAULT ''   -- ICS SUMMARY, shown in the settings window, never logged
);
CREATE TABLE calendar_ignores (
  uid      TEXT NOT NULL,
  start_at INTEGER NOT NULL,          -- ignored occurrence; 0 = the whole series
  PRIMARY KEY (uid, start_at)
);
-- Own times without cards: weekly (weekdays bitmask, minutes since midnight) or one-off (start/end).
CREATE TABLE schedule_blocks (
  id INTEGER PRIMARY KEY, weekdays INTEGER NOT NULL DEFAULT 0, from_min INTEGER NOT NULL DEFAULT 0,
  to_min INTEGER NOT NULL DEFAULT 0, start_at INTEGER NOT NULL DEFAULT 0, end_at INTEGER NOT NULL DEFAULT 0,
  label TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL
);

-- Example sentences per concept (migration 0009): one language per sentence, translations beside it.
CREATE TABLE examples (
  id INTEGER PRIMARY KEY, concept_id INTEGER NOT NULL REFERENCES concepts(id) ON DELETE CASCADE,
  position INTEGER NOT NULL, lang TEXT NOT NULL, text TEXT NOT NULL,
  cefr_level TEXT,                 -- optional
  source TEXT                      -- 'verben.de' (licence note), 'import' (CSV/starter deck); NULL = typed by the user
);
CREATE TABLE example_translations (
  example_id INTEGER NOT NULL REFERENCES examples(id) ON DELETE CASCADE,
  lang TEXT NOT NULL, text TEXT NOT NULL, PRIMARY KEY (example_id, lang)
);

CREATE TABLE settings (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL              -- JSON-encoded
);

CREATE TABLE meta (
  key   TEXT PRIMARY KEY,          -- e.g. answered_seq
  value TEXT NOT NULL
);
```

Connection: `PRAGMA foreign_keys = ON`, `PRAGMA journal_mode = WAL`.

### 8.5 Data location

Via `os.UserConfigDir()` + `GlossPop/`:

- macOS: `~/Library/Application Support/GlossPop/glosspop.db`, images in `…/GlossPop/images/`
- Windows: `%AppData%\GlossPop\`
- Linux: `~/.config/GlossPop/`

Images are served to the frontend from this folder via a dedicated asset handler (`/images/…`).

### 8.6 Import format (CSV/TSV)

UTF-8, separator `,` `;` or tab (detected automatically). Header row = language codes plus optional columns
`image`, `pos`, `tags`. Separate synonyms with `|` – the first word is the main word.

```csv
de,uk,en,image,pos,tags
der Hund,собака|пес,dog,images/dog.png,noun,tiere
die Katze,кішка|кіт,cat,images/cat.png,noun,tiere
laufen,бігти,to run,,verb,bewegung
```

One deck per file (file name = deck name, changeable). Re-importing updates instead of duplicating.

**Glosses** (26.12.2026, §4 "Hard words"): a column `note_<lang>` (needs the language column `lang`) holds a short
explanation of the main word in that language, at most 120 characters; the card shows it after the answer. Importing
a file with the column sets it (an empty cell removes it); a file without it keeps the stored gloss. A tag `schwer`
in `tags` gives the word hints; the user's mark `unklar` survives a new import of the tags column.

**Example sentences** (decided 26.12.2026): columns `example_<lang>` (e.g. `example_de`, `example_uk`, `example_en`)
and optionally `example_level`. The first `example_` column holds the sentences, the others their translations;
several sentences are separated with `|` and matched by position (`A.|B.` ↔ `А.|Б.`; an empty part means no
translation for that sentence). `example_level` gives each sentence a level, empty means the word's `cefr_level`.
At most 10 sentences per word and 300 characters per sentence (as in the term sheet). Imported sentences carry the
source `import`: re-importing a file with example columns replaces them (an empty cell removes them) and keeps the
user's own sentences in front; a file without example columns leaves all sentences alone.

```csv
de,uk,en,cefr_level,example_de,example_uk,example_en
warten auf (+Akk.),чекати на,to wait for,A1,Ich warte auf den Bus.,Я чекаю на автобус.,I am waiting for the bus.
```

`pos` uses the short names of the settings window: `noun`, `verb`, `adj`, `adv`, `phrase`. `adjective` and `adverb`
are accepted and stored as `adj` and `adv` (decided 25.12.2026: the `advanced` starter deck used `adjective`, so
adjectives showed up as two categories). A saved category filter with `adjective` or `adverb` is read as `adj`/`adv`.

### 8.7 Build and distribution

- **macOS** (first): `darwin/arm64` and `darwin/amd64`, merged with `lipo` into a
  universal binary in an `.app` bundle. `Info.plist` with `LSUIElement = true` (menu bar only, no Dock icon).
  - Ad-hoc signing is enough for your own machine.
  - For distribution: signing with a Developer ID and notarization (Apple Developer account), otherwise
    Gatekeeper blocks the launch.
- **Windows**: `.exe` (installer later). Requires the WebView2 runtime (preinstalled on Windows 11).
  **Implemented (25.12.2026):** `scripts/build-windows-exe.sh VERSION` (`make release-win`) cross-compiles
  `GlossPop-VERSION-windows-amd64.exe` on the Mac: Wails v3 needs no cgo on Windows (WebView2 via go-webview2).
  `go tool go-winres` (Go tool dependency in `go.mod`, only used at build time) adds a manifest (common controls v6
  for the Wails dialogs with own button labels, per-monitor DPI) and the version resource; no icon yet, as on macOS.
  `-H windowsgui`: no console window. The exe is not code-signed: SmartScreen warns on the first start of a copy
  downloaded in the browser ("Weitere Informationen" → "Trotzdem ausführen"). `scripts/install-windows.ps1`
  (attached to every release) avoids that: it checks the SHA-256, copies the exe to
  `%LOCALAPPDATA%\Programs\GlossPop\` (writable for the user, so the updater works), removes the Mark of the Web
  (`Unblock-File`), adds a Start menu entry and starts the app. Only x64 is built; Windows 11 on ARM runs it
  emulated.
- **Linux**: binary or AppImage; requires WebKitGTK.
- Cross-compiling is cumbersome with cgo (WebView) → build each OS natively, later via a CI matrix
  (e.g. GitHub Actions with macOS, Windows and Linux runners). Exception: Windows needs no cgo and is
  cross-compiled on the Mac.
- Version via `-ldflags "-X main.version=…"`.
- **Implemented for macOS** (as of 18.12.2026): `scripts/build-macos-app.sh VERSION` builds both architectures,
  merges them with `lipo`, creates `GlossPop.app` (bundle ID `io.github.mykytaserdiuk.glosspop`,
  `LSUIElement`, from macOS 12), signs ad-hoc and uses `hdiutil` to create the disk image `GlossPop-VERSION-macos-universal.dmg`
  (app + link to `/Applications`, HFS+, zlib-compressed) + SHA-256.
  `.github/workflows/release-macos.yml` (commented out) turned a tag `v*.*.*` into a GitHub release
  (tags with a hyphen as pre-release); now disabled, releases are local via `make release VERSION=…`
  (`scripts/release.sh`, since 25.12.2026 with the Windows exe). Until M1 the prototype is packaged.
- **Without an Apple Developer ID** (question 9, §11): releases remain ad-hoc signed and not notarized. Gatekeeper
  therefore blocks every copy downloaded in the browser, because the browser marks it with `com.apple.quarantine`.
  Two ways:
  - `scripts/install-macos.sh` (attached to every release): installs/updates from the DMG to `/Applications`,
    checks the SHA-256, removes the quarantine marker and starts the app. With `gh` it downloads the release
    itself; `curl` works only for a public repository. Files downloaded via curl/gh carry no
    quarantine marker, and `bash script.sh` does not check them for scripts.
  - By hand: "Dennoch öffnen" (Open Anyway) in System Settings → Privacy & Security, or `xattr -dr
    com.apple.quarantine`. The instructions are in the DMG as "Falls GlossPop nicht startet.txt" (If GlossPop does not start.txt).
- **Updates** afterwards: the in-app updater (§8.8) downloads without a browser and thus without a quarantine marker.

### 8.8 Auto-update

Implemented on 19.12.2026 in `internal/updater` and in the prototype (`spike/wails-card/update.go`). Models are GoLand
and Claude Code: the app asks for a new version itself, but installs it only after a click.

- **Feed:** every release contains `update.json` (`version`, `release_url`, `min_macos`,
  `archive{url, sha256, size}`) and the update archive `GlossPop-VERSION-macos-universal.zip`. Since 25.12.2026
  also `archives{"windows-amd64": {url, sha256, size}}`, pointing at the Windows exe of the release. `archive` stays
  the macOS entry, so apps from before Windows support keep updating. The app picks its entry by `GOOS-GOARCH`
  (`Manifest.ArchiveFor`); a release without an entry for the platform is reported as an error, not as "current". The app queries
  `https://github.com/mykytaserdiuk/glosspop/releases/latest/download/update.json`. Pre-releases are never
  "latest" and are not offered. The address is passed into the build via `-ldflags -X main.updateFeedURL=…`.
  Without it (dev build) there is no update check.
- **Setting:** `update_check` (`settings.UpdateCheck`), **default off**: the app stays offline until you switch
  the check on. When on, it checks 10 s after start and then every 24 h. A find only marks the menu
  ("GP ↑", menu item "Update auf X installieren …" (Install update to X …)). "Nach Updates suchen …" (Check for updates …) always works, even with
  the automatic check switched off.
- **Installing** (only after a click): download to `~/Library/Caches/GlossPop/updates`, verify size and SHA-256,
  unpack with `ditto` next to the installed bundle. Then verify bundle ID, version (`CFBundleShortVersionString`)
  and code signature (`codesign --verify --strict --deep`). Only then is it swapped: old bundle →
  `.GlossPop.app.old`, new one into its place. A detached shell process waits until the old instance has quit,
  starts the new one with `open` and deletes the backup. On an error the old version stays unchanged.
- **Security:** the feed is not signed (decision 19.12.2026: HTTPS is enough). http is allowed only for
  loopback addresses for testing purposes. The SHA-256 from the feed protects against corrupted downloads, not against
  a compromised GitHub account. An Ed25519 key could be added later.
- **Limits:** if the app runs from the DMG (read-only) or from a folder without write permission, the
  updater reports `ErrNotWritable` with the hint to drag the app to "Applications" first. Not verified is whether the
  macOS "App Management" protection (from macOS 13) accompanies replacing in `/Applications` with a prompt for an
  ad-hoc signed app. The end-to-end test ran in a temporary folder.
- **Windows (25.12.2026):** the update file is the new `GlossPop.exe` itself, downloaded to
  `%LOCALAPPDATA%\GlossPop\updates`. Before anything is replaced it must be a PE file for the running CPU, built by
  Go from `glosspop/cmd/glosspop` for windows (build info). The version cannot be read from the exe (`-trimpath`
  keeps `-ldflags` out of the build info); the SHA-256 from the feed ties the file to the release. Windows does not
  let a running exe be overwritten, but renamed: `GlossPop.exe` → `.GlossPop.exe.old`, the new exe (copied next to
  it first) takes its place; on an error the old one is put back. `Relaunch` starts the new exe detached with
  `GLOSSPOP_RELAUNCH_AFTER=<pid>`; it waits in `updater.WaitForPrevious` (at most 60 s) until the old instance has
  quit, and `Cleanup` removes the old exe at start. In a folder without write access (e.g. `C:\Program Files`)
  the updater reports `ErrNotWritable` with the hint to install via `install-windows.ps1`.
- **Linux:** `Install`/`Relaunch` return `ErrUnsupported`. Feed and download are platform-independent.

### 8.9 Debug logging (agent-readable)

Goal: the app writes structured logs that a coding agent (Claude Code, Codex, …) can read
autonomously when debugging – without asking the user to reproduce a bug, copy-paste output
or explain what happened. The agent finds the log file, reads the relevant window, and has
enough context to diagnose the problem.

**Implemented (24.12.2026)** in `internal/logging` and `cmd/glosspop`, with these deviations from the design below:
the record key for the timestamp is slog's `time` (not `ts`); the level comes from the setting `log_level` (also in
System → Entwickler → Protokoll) and changes at runtime via a `slog.LevelVar` when saved there (a value set with
`glosspop-cli` applies at the next start), while `GLOSSPOP_LOG_LEVEL` /
`GLOSSPOP_DEBUG` override it for one run; the cycle ID is a counter per app run, not a UUID; stderr gets text only
when it is a terminal. Rotation happens at start, when the UTC day changes and above 10 MB, by the writer itself (no
ticker). Not logged (yet): SQL queries and distractor selection at debug level. The log path and `jq` one-liners are
in AGENTS.md.

#### Design principles

1. **Always on, low cost.** The log file is written in every build (not only dev mode).
   The default level is `info`; `debug` is enabled via the setting `log_level` or the
   environment variable `GLOSSPOP_LOG_LEVEL=debug`. No recompilation needed.
2. **Structured JSON, one object per line (JSON Lines / `.jsonl`).** Agents parse structured
   data reliably; humans can still pipe through `jq`. Each line contains at minimum:
   `ts` (RFC 3339 with milliseconds), `level`, `msg`, `component`.
3. **Component tag on every message.** Each package/subsystem sets a `component` attribute
   on its logger (e.g. `scheduler`, `quiz`, `store`, `app`, `updater`, `api`, `tray`).
   An agent can filter by component to narrow the search.
4. **Correlation IDs.** Every card-show cycle gets a `card_id` (the concept ID) and a
   `cycle_id` (UUID or monotonic counter). Logged on: schedule fires → card shown →
   answer received → grading → failed-list update. An agent searching for "why was card X
   not shown" can grep for the cycle or concept ID.
5. **State snapshots at key moments.** At `info` level the app logs a snapshot when:
   - the app starts (settings summary, DB path, version, OS, dev mode on/off),
   - a card cycle completes (concept ID, correct/wrong/escaped/timeout, failed-list length),
   - settings change (old value → new value),
   - the scheduler wakes up or enters quiet hours,
   - an error occurs (with full context, not just the message).
   At `debug` level additionally: HTTP request/response on `/api/*`, distractor selection,
   SQL queries (without row data), timer ticks.
6. **No sensitive data.** Logs never contain the user's words/translations (only concept IDs),
   no file system paths outside the app's own directories, no environment variables beyond
   `GLOSSPOP_*`.

#### File location and rotation

| Item | Value |
|---|---|
| Path | `<data_dir>/logs/glosspop.log` (data dir = `~/Library/Application Support/GlossPop/` on macOS) |
| Format | JSON Lines (`.log`, not `.jsonl`, so `Console.app` picks it up too) |
| Rotation | rename to `glosspop-<date>.log` daily at midnight UTC; keep the last **7 files**, delete older ones on startup |
| Max size | if a single file exceeds **10 MB**, rotate early |
| Agent convention | the agent reads the current `glosspop.log` first; if it needs older context, it lists `glosspop-*.log` sorted by name |

#### Implementation (slog)

The app already uses `log/slog`. The only addition is a second handler:

```
file handler  →  slog.JSONHandler  →  glosspop.log   (always active)
stderr handler → slog.TextHandler  →  terminal        (only when launched from a terminal)
```

A thin `internal/logging` package provides:
- `Setup(dataDir, level) (*slog.Logger, func())` – opens the file, returns the logger and
  a close function.
- `Rotate(dataDir)` – called on startup and by a daily ticker.
- `WithComponent(logger, name) *slog.Logger` – adds `component=name` to every record.
- `WithCycle(logger, cycleID) *slog.Logger` – adds `cycle_id` for a card cycle.

No external dependencies (no `lumberjack`); rotation is a simple rename + reopen.

#### How an agent uses the logs

1. **Find the log:** `~/Library/Application Support/GlossPop/logs/glosspop.log`
   (or `$GLOSSPOP_DATA_DIR/logs/glosspop.log`).
2. **Read the tail:** `tail -200 glosspop.log | jq .` – the last 200 events are usually
   enough for a single bug.
3. **Filter by component:** `jq 'select(.component=="scheduler")' glosspop.log`.
4. **Filter by cycle:** `jq 'select(.cycle_id=="<id>")' glosspop.log` to follow one
   card from schedule to grading.
5. **Search for errors:** `jq 'select(.level=="ERROR")' glosspop.log`.
6. **Enable debug level** if more detail is needed:
   `glosspop-cli settings set log_level debug` (takes effect on next app start or via
   the settings API at runtime).

No user interaction required at any step.

#### What the agent should document in AGENTS.md

The log path and the `jq` one-liners above belong in AGENTS.md so every agent finds them
without reading this section first. Add them when implementing §8.9.

### 8.10 Verbs with prepositions and word lookup (verben.de)

Decided on 24.12.2026. Verbs are learned together with their fixed preposition, one card per preposition:
`warten auf (+Akk.)` → `чекати на`. The case is part of the German text because many verbs take the same
preposition with different cases (`warten auf + Dat./Akk.`).

- **Adding:** settings window → Wörter → "Verb hinzufügen …". Enter a verb (`warten`, `sich freuen`), tick the
  prepositions, type the translation per card. Optionally also the verb on its own. Cards are stored as concepts in the
  deck `Meine Verben` (`pos = verb`, tag `praeposition`, CEFR level), via the same upsert as the CSV import: adding
  the same verb again updates it, learning progress is kept.
- **Online lookup (optional):** with the setting `verb_lookup` (System → Wörterbuch, **default off**) the dialog asks
  `https://www.verben.de/verben/<verb>.htm` for the prepositions with case, the CEFR level and the translations
  (shown as suggestions; verben.de lists translations per verb, not per preposition, so the user picks or edits them).
  Only the typed verb is sent. Package `internal/verben` (parser + client), API `GET /api/verbs/lookup?verb=…`
  (403 while the setting is off) and `POST /api/verbs`.
- **Licence:** Netzverb content is CC BY-SA 4.0; the dialog shows the source note `verben.Attribution`.
- Without the lookup everything works offline: prepositions and translations are typed by hand.
- **Any word (decided 25.12.2026):** the same setting adds "Nachschlagen" (Look up) next to the German word in
  "Begriff hinzufügen …" / "Begriff bearbeiten" (shown only when the active pair has German). It looks up nouns
  (`/substantive/<Wort>.htm`, with the article from the page), adjectives (`/adjektive/<wort>.htm`) and verbs
  (`/verben/<verb>.htm`). A capitalized word or one after der/die/das is tried as a noun first, a lower-case word as
  a verb, then an adjective, then a noun (at most three requests, a 404 moves on, any other error stops). The
  lookup fills the German word (`das Haus`, `sich freuen`), part of speech, level and, if empty, the first
  translation; the other translations of the pair's language are suggestions. When editing, a part of speech or
  level already set is kept. A verb with fixed prepositions offers "Mit Präpositionen hinzufügen …", which opens
  "Verb hinzufügen …" with the verb. Only the first typed German word is sent. API `GET /api/words/lookup?word=…`
  (403 while the setting is off).
- **Example sentences (decided 25.12.2026):** the same page has a list "Beispielsätze"; the lookup reads it
  (`verben.Entry.Examples`, at most 20, German with the translations the page gives, usually only English) and
  suggests three for the card back (§4 "Card back") – no extra request. They fill the sheet's example list when it is
  empty or still holds the previous lookup's suggestions, only when the target language is German.

## 9. macOS specifics and risks

The prototype `spike/wails-card/` (Wails v3.1.0) covers points 1–3. It compiles, its tests run, and it
starts without errors. **The actual behavior has not yet been observed** – for that there is the checklist in
`spike/wails-card/README.md` (`make spike`, then start `spike/wails-card/build/wailscard`).

1. **Focus vs. disruption** – A card that takes keyboard focus interrupts typing; key presses
   could accidentally trigger an answer. Without focus, however, Esc does not work.
   The prototype has four variants for comparison: normal window or non-activating `NSPanel`
   (`MacWindowClassPanel` + `NonActivating`), each with and without `Focus()`; plus an input lock of 0.5 s for
   the digit keys. According to the Wails source, `Focus()` activates the app for a normal window
   (`activateIgnoringOtherApps`), whereas for the panel it only does `makeKeyWindow` without app activation – the panel is
   therefore the favorite. Wails cannot return focus to the previous app; that would need a
   small cgo addition.
2. **Show above full-screen apps and on all Spaces** – in the prototype via
   `MacWindowCollectionBehaviorCanJoinAllSpaces | MacWindowCollectionBehaviorFullScreenAuxiliary` and
   `MacWindowLevelFloating`; without custom cgo code.
3. **Menu bar only, no Dock icon** – in the prototype via `ActivationPolicyAccessory`. In the real `.app` bundle
   additionally set `LSUIElement` and check again.
4. **Autostart** – `SMAppService` (from macOS 13) requires a signed app; alternative: LaunchAgent plist
   in `~/Library/LaunchAgents`.
5. **Sleep** – after waking up, do not immediately catch up on several cards; restart the interval.
6. **Energy** – timers instead of polling; the app should use practically no CPU when idle.

### Windows specifics (25.12.2026)

The same functions as on macOS, with these differences (built and tested by unit tests and cross-compilation only;
**not yet observed on a Windows machine**):

- **Tray:** icon in the notification area (Wails default icons, light/dark); the menu opens on left and right click.
  There is no text next to the icon, so an available update shows in the tooltip.
- **Card:** frameless, always on top, `HiddenOnTaskbar` (tool window, no taskbar button). Whether it takes the
  keyboard focus with and without "Fokus übernehmen" follows the foreground rules of Windows – to be checked
  together with question 6 (§11).
- **Settings window:** a normal window with a taskbar button; "Beim Wechsel zu einer anderen App ausblenden" does
  not apply and is hidden (`settingsView.platform`).
- **Autostart:** value `GlossPop` in `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` with the path of the
  exe in quotes (`internal/platform/autostart_windows.go`).
- **Card sound:** `MessageBeep(MB_ICONASTERISK)`; **"Im Explorer zeigen"** via `explorer.exe /select,"…"`.
- **Texts:** `frontend/i18n/de.windows.json` replaces the texts that name macOS things (Finder, Menüleiste, Mac,
  DMG) via `i18n.LoadFor(…, runtime.GOOS)`; an overlay may only replace existing keys with the same placeholders.
- **Data:** `%AppData%\GlossPop\glosspop.db`, logs in `%AppData%\GlossPop\logs\` (§8.5, §8.9).

## 10. Roadmap

| Milestone | Content |
|---|---|
| **M0 – Foundation** ✓ | Go module and package structure; `store` with migrations; CSV import; `quiz` logic with tests; `glosspop-cli` for playing through in the terminal. **Spike:** Wails v3 – menu bar + frameless always-on-top window on macOS. *Done except for the manual test of the prototype (§9), after which panel or window is decided.* |
| **M1 – MVP macOS** | Menu bar app, scheduler with quiet hours/pause, card in `translate` mode, Esc/timeout, failed list, one starter deck. *Implemented (20.12.2026), plus developer mode and a settings window that saves all settings; the manual test in the running app is still open (§9).* |
| **M2 – Settings** | Settings window complete, switch language pair, word management, statistics. |
| **M3 – Image mode** | Images per concept, cards in `image` mode, starter images. |
| **M4 – Distribution** | `.app` bundle, autostart, Windows and Linux builds. *Pulled forward and done: macOS release in CI (DMG), installer, auto-update (§8.7, §8.8). Notarization is dropped (question 9). Windows exe with installer script and auto-update since 25.12.2026 (§8.7, §8.8, §9); Linux open.* |

## 11. Open questions

Until resolved, the stated **assumption** applies in each case.

1. **When is the correct answer shown?** Assumption: immediately after the wrong click (approx. 2 s), then the card
   disappears. Alternative: only on repetition.
2. **Where do the words come from?** Own input + CSV import are settled. Open: which starter decks
   (e.g. `de ↔ uk`, `en ↔ uk`)? Automatic translation when adding (DeepL, LibreTranslate – API key, privacy)?
   *Partly decided (24.12.2026):* for verbs an optional, opt-in lookup on verben.de (no API key, only the verb is
   sent) suggests prepositions and translations (§8.10); since 25.12.2026 also nouns (with article) and adjectives
   when adding a term. General machine translation remains open.
   *Decided (25.12.2026):* the starter decks are `basics`, `prepositions` and `advanced` (de/uk/en, §7); their CEFR
   levels come partly from verben.de, partly from our own estimate, and changed starter decks reach existing databases.
3. **Where do the images come from?** Options: own images; **emoji as image** (available immediately, no license questions,
   good for concrete nouns); free image sets (observe license and attribution); online search (API key).
4. **Do Esc and timeout count towards X?** Assumption: no, only answered cards count.
5. **When does a concept leave the failed list?** Assumption: after 1 correct answer (configurable).
6. **Keyboard focus of the card** – focus (Esc and 1–4 work) or mouse operation only? To be decided after the manual
   test of the prototype (§9). Favorite: non-activating panel with `Focus()`.
7. **Language of the app UI** – German, Ukrainian, English? Assumption: i18n-capable from the start, one language first.
   *Status (24.12.2026):* the assumption is implemented – all UI texts come from `frontend/i18n/de.json`
   (`internal/i18n`, `i18n.DefaultLang`). Still open: which further languages, and whether the UI language follows
   the system, a setting or the language pair.
8. ~~**Final GUI framework**~~ – **Decided: Wails v3** (v3.1.0 is stable, the prototype compiles and starts).
   Only the panel vs. window variant remains open (question 6).
9. ~~**Distribution**~~ – **Decided (18.12.2026): no Apple Developer account.** Releases remain ad-hoc signed,
   without notarization. The first launch is enabled by `scripts/install-macos.sh` or "Dennoch öffnen" (§8.7),
   updates by the in-app updater (§8.8).
10. **Hints for hard words** (§4 "Hard words", proposal 26.12.2026) – default of `hints` (`hard` or `off`)? Does a
    correct answer with hints count fully, or does it keep the word in the failed list? Bridge language fixed to
    English or selectable? Assumption until decided: `hard`, counts fully, `en`.

## 12. Ideas for later

- Spaced repetition (Leitner boxes, SM-2 or FSRS) instead of a simple failed list.
- Pronunciation via text-to-speech (macOS `AVSpeechSynthesizer`/`say`, Web Speech API in the WebView).
- Reverse direction, typing mode (type the word instead of choosing), article training (der/die/das).
- ~~Example sentences per concept~~ – done 25.12.2026, see §4 "Card back" (CSV columns and starter-deck sentences still open).
- Import from Anki (`.apkg`) and export.
- Global hotkey "Show card now".
- Detect "Do Not Disturb": system Focus mode, full screen/presentation, screen sharing, inactivity.
- Several language pairs in rotation.
- Streaks, daily goals, light gamification.
- Synchronization between devices.
