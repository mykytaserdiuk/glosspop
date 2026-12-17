# CLAUDE.md

Die gemeinsamen Regeln für alle Coding-Agenten stehen in AGENTS.md und werden hier eingebunden:

@AGENTS.md

## Ergänzungen für Claude Code

- Vor jeder Arbeit an Features **idea.md** lesen (mindestens die betroffenen Abschnitte und §11 „Offene Fragen“).
- Größere Schritte (neues Paket, Schemaänderung, GUI-Spike, neue Abhängigkeit) erst kurz planen und den Plan zeigen.
- Berührt eine Aufgabe eine offene Frage aus idea.md §11: nachfragen. Wenn weitergearbeitet werden soll,
  die dort genannte Annahme verwenden und im Code mit `// TODO(open-question #N): …` markieren.
- Nach Codeänderungen `make check` ausführen (Formatierung, `go vet`, Tests) und das Ergebnis berichten.
- `glosspop-cli` nur mit `-db` auf eine Wegwerf-Datenbank aufrufen, nie gegen die echte Datenbank des Nutzers.
- Die GUI lässt sich nicht immer automatisch prüfen: Logik über Tests und `glosspop-cli` verifizieren
  und klar sagen, was nur per Test und was in der laufenden App geprüft wurde.
- Kommunikation mit dem Team auf Deutsch.
