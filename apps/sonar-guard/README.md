# Sonar Guard for Copilot

![Sonar Guard](media/hero.jpg)

Sonar Guard checks the code GitHub Copilot writes (inline suggestions, Chat, Agent/Edits, or any other assistant) against **your company's SonarQube rules** and fixes the findings automatically, without sending the rule set to a model.

> 🇹🇷 Türkçe açıklama aşağıda.

## How it works

```
Copilot writes code
  → Sonar Guard sees which lines changed
  → SonarQube for IDE analyzes them with your server's Quality Profile ..... 0 tokens
  → Sonar's own quick fixes are applied in one batch ......................... 0 tokens
  → Findings left? Your choice:  Off  |  Local LLM (e.g. GLM)  |  Copilot model
      single shot, only "rule + line + message + code excerpt" is sent, never twice
```

- **Rules stay on the server.** The model never receives your rule catalog, only the findings it has to fix.
- **No feedback loop.** A model is called at most once per run (configurable 0–2), and a finding is never sent twice.
- **Only changed code.** Legacy code is left alone. Changed lines come from the editor, or from `git diff` for files written by an agent.

## Setup (3 steps, all in the Sonar Guard sidebar)

1. **SonarQube server**: enter the URL, project key and a User Token, then click **Save & test**. You'll see the server version, the project, and the Quality Gate status.
2. **SonarQube for IDE**: Sonar Guard installs the version that works with your server and binds the project.

   | Your SonarQube | SonarQube for IDE to use |
   |---|---|
   | Server 2025.1+ / Community Build 25.1+ | latest |
   | 9.9 LTA, 10.x, Community Build 24.x | **5.5.0** (turn off its auto-update) |

3. **Fixer**: choose **Off** (quick fixes only, 0 tokens), **Local LLM** (any OpenAI-compatible endpoint, with an API key, auth header, internal CA, and **Test connection**), or **Copilot**.

## Status & logs

- Status bar **Sonar Guard** shows live state; click it for options.
- The sidebar lists recent runs: found, quick-fixed, and left; model calls and approximate tokens.
- **Output → Sonar Guard** shows every trigger and wait step.

## Requirements

- VS Code 1.90+
- [SonarQube for IDE](https://marketplace.visualstudio.com/items?itemName=SonarSource.sonarlint-vscode) (Sonar Guard helps install the right version)
- Java projects: *Extension Pack for Java*. JS/TS: Node.js 18+.

---

## 🇹🇷 Türkçe

Sonar Guard, GitHub Copilot'un yazdığı kodu **şirketinizin SonarQube kurallarına** göre kontrol eder ve bulguları otomatik düzeltir. Bu, inline öneriler, Chat ve Agent/Edits için geçerlidir. Kural listesi hiçbir modele gönderilmez.

**Akış:**
1. Copilot kod yazar. Sonar Guard değişen satırları belirler.
2. SonarQube for IDE bu satırları sunucunuzdaki Quality Profile ile analiz eder (0 token).
3. Sonar'ın kendi quick-fix'leri tek seferde uygulanır (0 token).
4. Kalan bulgular için seçtiğiniz yöntem devreye girer: **Kapalı**, **Yerel LLM** (ör. GLM) veya **Copilot modeli**. Model en fazla 1 kez çağrılır. Bir bulgu ikinci kez gönderilmez.

**Kurulum (kenar çubuğundaki Sonar Guard panelinden):**
1. **SonarQube sunucusu**: URL, proje anahtarı ve User Token girin → **Save & test**.
2. **SonarQube for IDE**: Sunucunuz 9.9 veya 10.x ise **5.5.0** sürümünü kurun ve otomatik güncellemesini kapatın. Kurulum düğmesi doğru sürümü kendisi seçer. Ardından **Bind project**.
3. **Fixer**: Kapalı / Yerel LLM (URL, model, API key, header türü, **Test connection**) / Copilot.

Sonuçları kenar çubuğundaki **Recent runs** listesinden ve **Output → Sonar Guard** kanalından izleyebilirsiniz.

---

*Sonar Guard is an independent project and is not affiliated with or endorsed by SonarSource. SonarQube is a trademark of SonarSource SA.*
