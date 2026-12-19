> **Vorschau:** Bis die Desktop-App (Meilenstein M1) fertig ist, enthält das Release den Wails-Prototyp der
> Lernkarte. Er zeigt eine Beispielkarte und das Mockup des Einstellungsfensters, aber noch keinen Zeitplan.

## Installation (macOS 12 oder neuer, Apple Silicon und Intel)

GlossPop ist nicht von Apple notarisiert. Ein Doppelklick auf die heruntergeladene App endet deshalb mit
„GlossPop“ nicht geöffnet. So geht es ohne diese Sperre:

**Empfohlen – mit dem Installationsskript:** das DMG, seine `.sha256`-Datei und `install-macos.sh` unten
herunterladen, dann im Terminal (`VERSION` durch diese Version ersetzen):

```bash
bash ~/Downloads/install-macos.sh ~/Downloads/GlossPop-VERSION-macos-universal.dmg
```

Das Skript prüft die Prüfsumme, kopiert GlossPop nach „Programme“, entfernt die Quarantäne-Markierung und
startet die App. Ist das Repository öffentlich, geht es auch ohne Download in einem Schritt:

```bash
curl -fsSL https://github.com/mykytaserdiuk/glosspop/releases/latest/download/install-macos.sh | bash
```

**Per Hand:**

1. DMG öffnen, `GlossPop` auf **Programme** (Applications) ziehen, das Volume im Finder auswerfen.
2. GlossPop aus „Programme“ öffnen, die Meldung mit „Fertig“ schließen.
3. **Systemeinstellungen → Datenschutz & Sicherheit**, nach unten scrollen, **„Dennoch öffnen“** wählen.
   Oder im Terminal: `xattr -dr com.apple.quarantine /Applications/GlossPop.app`

GlossPop läuft nur in der Menüleiste („GP“), nicht im Dock. Auf MacBooks mit Notch kann der Eintrag hinter
der Notch verschwinden. Dann hilft ein Klick auf den Schreibtisch.

**Updates:** Ab dieser Version aktualisiert sich GlossPop selbst. Im Menü „GP“ → **„Nach Updates suchen …“**,
oder **„Automatisch nach Updates suchen“** einschalten (standardmäßig aus). Installiert wird erst nach einem Klick.
`GlossPop-…-macos-universal.zip` und `update.json` sind für den Updater bestimmt.

Prüfsumme kontrollieren (im Ordner mit beiden Dateien):

```bash
shasum -a 256 -c GlossPop-*-macos-universal.dmg.sha256
```
