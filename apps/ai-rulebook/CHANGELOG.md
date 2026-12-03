# Changelog

## 1.0.0

First release, for VS Code and IntelliJ-based IDEs. Both use the same panel and produce the same files.

- **One-click setup.** Detects Java/Spring Boot, React, TypeScript and JavaScript modules and writes:
  - GitHub Copilot instructions: `.github/copilot-instructions.md`, plus `.github/instructions/*.instructions.md` scoped with `applyTo`.
  - Claude Code: a managed block in `CLAUDE.md`, plus skills in `.claude/skills/rulebook-*`.
- **Token optimizer.**
  - Only the most important general rules are sent with every request (configurable budget).
  - Language rules load only for matching files; the rest load on demand.
  - Formatting and lint rules stay in tools, at 0 tokens.
  - The panel shows the per-request cost compared with sending every rule.
- **Rule catalog** (about 60 rules) with on/off switches. Custom rules can be added, or imported from a company document: they are shortened, classified, de-duplicated and placed automatically.
- **IDE settings.** Turns on Copilot instruction files, avoids loading AGENTS.md twice, and turns off the Copilot agent's own auto-fix loop.
- **Report-only audit** of Claude Code edits (`.rulebook/audit/ai-edits.jsonl`). Nothing is sent back to the model.
- **Pre-commit check.** Runs the project's own Prettier, ESLint, Spotless and Checkstyle (auto-fix, then warn or block). Works with Husky and existing hooks.
- **SonarQube quality gate** for GitHub Actions, GitLab CI or Jenkins (scanner versions that work with SonarQube 9.9+).
- **Organization tab.** Copilot organization instructions, a managed `CLAUDE.md` for MDM, and rule-profile export and import.
- **Auto sync.** Files are updated when rules change and after `git pull`. Hand edits are detected and never overwritten without confirmation.
