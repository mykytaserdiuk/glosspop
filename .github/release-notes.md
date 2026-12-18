> **Vorschau:** Bis die Desktop-App (Meilenstein M1) fertig ist, enthält das Release den Wails-Prototyp der
> Lernkarte. Er zeigt eine Beispielkarte und das Mockup des Einstellungsfensters, aber noch keinen Zeitplan.

## Installation (macOS 12 oder neuer, Apple Silicon und Intel)

1. `GlossPop-…-macos-universal.zip` unten herunterladen und per Doppelklick entpacken.
2. `GlossPop.app` in den Ordner **Programme** ziehen.
3. GlossPop öffnen. Die App ist nicht von Apple notarisiert, deshalb blockiert macOS den ersten Start.
   Meldung schließen, dann **Systemeinstellungen → Datenschutz & Sicherheit → „Dennoch öffnen“** wählen.
   Alternativ im Terminal: `xattr -dr com.apple.quarantine /Applications/GlossPop.app`
4. GlossPop läuft nur in der Menüleiste („GP“), nicht im Dock. Auf MacBooks mit Notch kann der Eintrag
   hinter der Notch verschwinden. Dann hilft ein Klick auf den Schreibtisch.

Prüfsumme kontrollieren (im Ordner mit beiden Dateien):

```bash
shasum -a 256 -c GlossPop-*-macos-universal.zip.sha256
```
