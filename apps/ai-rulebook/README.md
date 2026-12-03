# AI Rulebook

Make **GitHub Copilot** and **Claude Code** write code that follows your company's standards, without pasting the rules into every prompt and without paying for the full rule set on every request.

> 🇹🇷 Türkçe açıklama aşağıda.

It works in VS Code and IntelliJ IDEA (and other JetBrains IDEs). Both show the same panel and write the same files.

## How it works

You pick or import rules in the panel. AI Rulebook places each rule where it costs the least and still works:

| Where | When the model sees it | Cost |
|---|---|---|
| `CLAUDE.md` and `.github/copilot-instructions.md` (short core) | every request | ≈ 250 tokens, cached |
| `.github/instructions/rulebook-<lang>.instructions.md` and `.claude/skills/rulebook-<lang>` | only for Java / React / TS / JS files | on demand |
| Linters and SonarQube | never (tools check them) | **0 tokens** |

Then it checks the result. None of these checks call an AI model:
- **Pre-commit**: the project's own Prettier, ESLint, Spotless and Checkstyle auto-fix staged files, then warn or block on what is left.
- **CI quality gate**: SonarQube fails the pipeline on non-compliant code, whoever wrote it.
- **Audit trail**: logs every file Claude Code edits. It is report-only, so nothing goes back to the model and no extra tokens are used.
- **No auto-fix loops**: the Copilot agent's self-fix loop is turned off, so no tokens are spent behind your back.

## Use

1. Open the **AI Rulebook** panel. In VS Code it is in the activity bar; in IntelliJ it is the tool window on the right.
2. Click **Set it up**. Languages, modules, linters and CI are detected automatically.
3. Optional: under **Rules**, switch rules on or off, add your own, or **import a company document**.
4. Commit `.rulebook/rules.json` and the generated files. Everyone on the team gets the same rules, and the panel keeps them in sync after `git pull`.

The **Organization** tab produces Copilot organization instructions and a managed `CLAUDE.md` for MDM, so the core rules apply even in repositories that don't use AI Rulebook.

## Files it writes

```
.rulebook/rules.json                        ← your rules (commit this)
.rulebook/state.json                        ← what was generated (commit this)
.github/copilot-instructions.md             ← managed block, your own text is kept
.github/instructions/rulebook-*.instructions.md
CLAUDE.md                                   ← managed block, your own text is kept
.claude/skills/rulebook-*/SKILL.md
.claude/settings.json                       ← audit hook (merged)
.vscode/settings.json                       ← 3 keys (merged, comments kept)
.rulebook/hooks/*.sh, .githooks/pre-commit  ← pre-commit check
.github/workflows/ai-rulebook-quality-gate.yml  (or GitLab / Jenkins)
```

If you edit a generated file by hand, AI Rulebook marks it as **edited by hand** and does not overwrite it until you confirm.

## Build

```bash
npm install
npm test                 # core self-test against a sample repository
npm run package          # → ai-rulebook-1.0.0.vsix
npm run package:intellij # → ai-rulebook-intellij-1.0.0.zip (compiles against a local IntelliJ install)
```

Install:
- **VS Code:** `code --install-extension ai-rulebook-1.0.0.vsix`
- **IntelliJ:** Settings → Plugins → ⚙ → *Install Plugin from Disk…* → `ai-rulebook-intellij-1.0.0.zip`

Requirements: VS Code 1.90+ / IntelliJ 2023.3+ (with JCEF, which is the default). Pre-commit hooks need `sh`; on Windows, Git Bash is enough.

---

## 🇹🇷 Türkçe

AI Rulebook, **GitHub Copilot** ve **Claude Code**'un şirket standartlarına uygun kod yazmasını sağlar. Kuralları her prompta yazmanız gerekmez; her istekte tüm kural setinin token maliyetini de ödemezsiniz. VS Code ve IntelliJ'de aynı panel ve aynı dosyalarla çalışır.

**Kurallar en ucuz yere yerleştirilir:**
- **Çekirdek:** En önemli genel kurallar her istekte gönderilir (≈250 token, cache'lenir).
- **Dile özel kurallar:** Yalnızca Java, React, TS veya JS dosyalarıyla çalışırken yüklenir.
- **Biçim ve lint kuralları:** Prompta hiç girmez. ESLint, Spotless, Checkstyle ve Sonar denetler (0 token).

**Sonuç denetlenir. Bu adımların hiçbiri yapay zekâ çağırmaz:**
- **Commit öncesi:** Projenin kendi araçlarıyla otomatik düzeltme yapılır. Kalan hata varsa uyarı verilir veya commit engellenir.
- **CI:** SonarQube Quality Gate, kurala uymayan kodun içeri girmesini engeller.
- **Denetim kaydı:** Claude Code'un değiştirdiği her dosya kaydedilir. Modele hiçbir şey geri gönderilmez.
- **Otomatik düzeltme döngüsü kapalı:** Copilot agent kendi kendine düzeltme döngüsüne girip token harcamaz.

**Kullanım:**
1. Paneli açın.
2. **Kurulumu başlat**'a tıklayın.
3. İsterseniz kuralları açıp kapatın veya şirket dokümanınızı içe aktarın.
4. `.rulebook/rules.json` dosyasını ve üretilen dosyaları commit edin. Ekipteki herkes aynı kuralları otomatik alır.
