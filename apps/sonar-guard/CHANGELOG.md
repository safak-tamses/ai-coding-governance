# Changelog

## 1.0.0

First standalone release, split out of the AIGW governance extension.

- Checks code written by Copilot (inline, Chat, Agent/Edits) or by agents that write to disk, using SonarQube for IDE and your server's Quality Profile.
- Applies Sonar quick fixes automatically in one batch (0 tokens).
- Optional single-shot fixer for remaining findings: Off / local OpenAI-compatible LLM / Copilot model. A finding is never sent twice.
- Sidebar setup:
  - SonarQube server: URL, project key, and token in secret storage. The test reports server version, project, and Quality Gate.
  - SonarQube for IDE: version compatibility check, with 5.5.0 pinned for servers older than 2025.1, then one-click install and bind.
  - Fixer: local LLM with API key, auth header, internal CA, and connection test.
  - Recent runs, with tokens used.
- Changed-line scope from editor edits or `git diff`. Forces a Sonar analysis when it is late.
