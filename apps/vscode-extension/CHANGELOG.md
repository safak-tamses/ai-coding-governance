# Changelog

## 0.2.2

- Sonar Guard now reliably triggers on Copilot edits:
  - Detects small machine insertions. A single inserted line with code, such as an import added by Copilot Agent, triggers a check. A multi-part diff applied in one event also triggers. Plain typing and pressing Enter still don't.
  - On save, when no edits were tracked (for example, Copilot "Keep"), the changed lines are taken from `git diff HEAD`. An untracked file is checked as a whole.
  - Files written on disk outside an editor buffer are picked up: new files from Copilot Agent, CLI agents, and codegen.
  - If SonarQube for IDE has not analyzed within ~4 s, Sonar Guard runs its "Analyze current file" command and waits again.
- Token safety: a finding already sent to the fixer model is never sent again (same rule on the same line).
- The output channel logs each trigger and wait step for easier diagnosis.

## 0.2.1

- Sonar Guard → Local LLM:
  - **API key field** in the Control Panel form, stored in VS Code secret storage. A badge shows whether a key is stored, and there is a "Clear stored key" button.
  - **Test connection** checks `/models` (the model is served), then makes a tiny chat completion. Failures come back as actionable messages: wrong key or header, 404 (the base URL needs `/v1`), unknown model, connection refused, DNS, untrusted TLS.
  - Auth header choice: `Authorization: Bearer`, `api-key`, `x-api-key`, or none.
  - Option to allow self-signed / internal-CA TLS certificates.
  - A pasted `…/chat/completions` URL is normalized to the base URL.
  - New command: `AIGW: Sonar Guard — Test Local LLM Connection`.

## 0.2.0

- **Sonar Guard**: keeps AI-generated code (Copilot inline / Chat / Agent, any assistant) free of SonarQube findings.
  - Analysis by SonarQube for IDE in Connected Mode (your server's Quality Profile). Rules are never sent to a model.
  - Sonar's own quick fixes are applied automatically in one batch (0 tokens).
  - Optional, toggleable fixer for remaining findings: **Off**, **Local LLM** (any OpenAI-compatible endpoint, e.g. GLM) or **Copilot model**. The fixer runs single-shot: no feedback loop, only the findings plus a code excerpt are sent.
  - Only changed lines are checked by default. Each run is audited to `.aigw/sonar-guard.jsonl`.
  - Status-bar menu, commands, a Control Panel section, and a one-click "Bind SonarQube for IDE" action.

## 0.1.0

- Initial release.
- Activity-bar **AI Governance** view: gateway status, AI agents, recent decisions.
- Live **governance dashboard** (webview) with decision stream and counters.
- Start / stop the local gateway from inside VS Code.
- One-click **policy demo** (Java field injection → DENY).
- **Getting Started** walkthrough with branded illustrations.
- Workspace settings for gateway path, policies dir, audit path, provider, auto-start.
