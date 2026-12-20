# CLAUDE.md

The shared rules for all coding agents live in AGENTS.md and are included here:

@AGENTS.md

## Additions for Claude Code

- Before any feature work, read **idea.md** (at least the affected sections and §11 "Open questions").
- Plan larger steps (new package, schema change, GUI spike, new dependency) briefly first and show the plan.
- If a task touches an open question from idea.md §11: ask. If work should continue anyway,
  use the assumption stated there and mark it in the code with `// TODO(open-question #N): …`.
- After code changes, run `make check` (formatting, `go vet`, tests) and report the result.
- Call `glosspop-cli` only with `-db` pointing at a throwaway database, never against the user's real database.
- The GUI cannot always be checked automatically: verify logic via tests and `glosspop-cli`,
  and state clearly what was checked only by test and what in the running app.
- Communicate with the team in German.
