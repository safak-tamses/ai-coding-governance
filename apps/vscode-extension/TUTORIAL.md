<div align="center">
  <img src="media/hero.png" alt="AIGW" width="100%" />
  <h1>AIGW — Tutorial</h1>
  <p><b>English</b> &nbsp;·&nbsp; <b>Türkçe</b> — the same guide, twice.</p>
  <a href="#-english">⬇ English</a> &nbsp;|&nbsp; <a href="#-türkçe">⬇ Türkçe</a>
</div>

---

# 🇬🇧 English

## What you're setting up

AIGW puts **one policy gateway in front of every AI coding agent**. When an agent
tries to edit a file or run a command, AIGW checks it against your rules and either
**ALLOWs** or **DENYs** it — and records every decision. This extension is the
control panel for that, inside VS Code.

## Step 0 — Prerequisite: build the gateway (one time)

The extension drives a small binary called **`gateway-agent`**. Build it once:

```bash
# from the repo root (ai-coding-governance/)
go build -o /usr/local/bin/gateway-agent ./apps/gateway-agent
```

> No Go installed? `brew install go` (macOS). Prefer a custom location?
> Build anywhere and set **`aigw.gatewayPath`** in Settings to that path.

Verify it's found:

```bash
which gateway-agent        # should print a path
```

If this prints nothing, the extension's **Start** button will show
*"gateway binary not found"* — that is the #1 reason a feature looks broken.

## Step 1 — Install the extension

- From a `.vsix`: **Extensions panel → ⋯ → Install from VSIX…** and pick
  `aigw-vscode-0.1.0.vsix`, **or** from a terminal:
  ```bash
  code --install-extension aigw-vscode-0.1.0.vsix
  ```
- **Reload VS Code** afterward (Command Palette → *Developer: Reload Window*).
  A freshly installed extension does not activate until reload — another common
  "nothing happens" cause.

## Step 2 — Open the panel

Click the **🛡 shield** icon in the Activity Bar (left edge) → **AI Governance**.
You'll see three sections:

| Section | What it shows |
|---------|----------------|
| **Governance** | gateway state + decision counters |
| **AI Agents** | the agents AIGW can govern (click one to select it) |
| **Recent Decisions** | live ALLOW / DENY feed |

## Step 3 — Start the gateway

1. **Open a folder** (File → Open Folder). The gateway is per-workspace.
2. Click **Start Gateway** (in the Governance section, or the dashboard toolbar).
3. The status pill turns **running** and the status bar shows `🛡 AIGW`.

On first start, the extension seeds `.aigw/policies/no-field-injection.json`
into your workspace so there's a rule to enforce.

## Step 4 — Run the demo (see a real DENY)

1. Command Palette (`Cmd/Ctrl+Shift+P`) → **AIGW: Run Policy Demo**.
2. The extension sends a Java `@Autowired` field-injection edit through the gateway.
3. You get: **DENY — "Use constructor injection."**
4. The decision appears in **Recent Decisions** and the dashboard stream.

Open `examples/demo/Good.java` to see the compliant version that is **allowed**.

## Step 5 — Open the dashboard

Command Palette → **AIGW: Open Governance Dashboard** (or click the status-bar
shield). The dashboard shows live counters and a decision stream that updates as
your agents work.

## Step 6 — Connect your real agents

Command Palette → **AIGW: Configure AI Agents for this Workspace** → pick your
agent (Claude Code, Copilot, Cursor, Gemini, Cline…). Point that agent's MCP /
tool runner at the gateway. One gateway governs them all.

## Edit policies from the UI (no YAML)

Open the **Control Panel → Policies** tab (or run **AIGW: Manage Policies**):

- See every policy in `.aigw/policies/` with its decision and severity.
- Fill the form — **name, language, severity, operation, decision, feedback** — and
  **Save policy**. The extension writes the canonical JSON for you.
- **Edit JSON** opens the file in the editor; **Delete** removes it.
- **Restart the gateway** (Stop → Start) to apply changes.

## Connect SonarQube

**Control Panel → Integrations** tab (or **AIGW: Configure Integrations**):

1. Enter your **Server URL** (e.g. `https://sonarcloud.io`), **Project key**, and **Token**.
2. **Save** → written to `.aigw/integrations.json` (gitignored — your token stays local).
3. **Test connection** → runs the real SonarQube Quality Gate and shows **PASS / FAIL**.
4. In CI, the same file drives the gate:
   ```bash
   aigw sonar test            # exit 0 = gate OK, exit 1 = gate failed
   ```

## Sonar Guard — keep Copilot-generated code free of Sonar findings

When Copilot (inline, Chat, Agent) or any assistant writes code, Sonar Guard:

1. Lets **SonarQube for IDE** (Connected Mode) analyze it with your server's Quality Profile. This costs 0 tokens.
2. Applies Sonar's own quick fixes in one batch. This also costs 0 tokens.
3. If findings remain and you turned it on, has a **local LLM** or the **Copilot model** fix them **once**. Only the findings and the affected code excerpt are sent: no rule catalog, no loop.

Setup:

1. Install **SonarQube for IDE** (`SonarSource.sonarlint-vscode`).
2. Integrations → save Sonar settings → **Bind SonarQube for IDE to this connection**. Enter the token in the SonarQube for IDE connection once if asked.
3. In **Sonar Guard**, choose a **Fixer**:
   - `Off` runs quick fixes only.
   - `Local LLM` needs a URL and model (e.g. `glm-5.3`); then click **Set local LLM API key**.
   - `Copilot model` uses Copilot; you can optionally set a model family.
   Keep **Scope = Changed lines only**: it leaves legacy code alone and is the cheapest option.
4. Click **Sonar Guard** in the status bar to toggle it, switch the fixer, or check the current file.
5. Every run is logged to `.aigw/sonar-guard.jsonl`: findings found, quick-fixed and remaining, model calls, and prompt size.

## Write your own policy (manually)

You can also drop a JSON file in `.aigw/policies/` directly and restart the gateway:

```jsonc
{
  "apiVersion": "aigateway.io/v1",
  "kind": "Policy",
  "metadata": { "id": "my-rule", "version": "1.0.0", "owner": "me" },
  "spec": {
    "scope": { "languages": ["java"] },
    "rules": [{
      "id": "my-rule",
      "trigger": "before_tool_execution",
      "operation": "workspace.apply_patch",
      "severity": "CRITICAL",
      "validator": { "type": "ast", "engine": "java" },
      "action": { "decision": "DENY", "feedback": "Explain the fix here." }
    }]
  }
}
```

## Troubleshooting

| Symptom | Cause | Fix |
|---------|-------|-----|
| "gateway binary not found" | `gateway-agent` not on PATH | Build it (Step 0) or set `aigw.gatewayPath` |
| Nothing happens after install | Extension not activated | *Developer: Reload Window* |
| "open a folder first" | No workspace open | File → Open Folder |
| Demo says "allowed" | No policy published | Make sure `.aigw/policies/` has a rule (seeded on Start) |
| No live decisions | Gateway not running | Click **Start Gateway**; check the "AI Governance" Output channel |

Logs: **View → Output → "AI Governance"**.

---

# 🇹🇷 Türkçe

## Ne kuruyorsun

AIGW, **her AI kodlama ajanının önüne tek bir politika geçidi (gateway)** koyar.
Bir ajan bir dosyayı düzenlemeye ya da komut çalıştırmaya kalktığında, AIGW bunu
senin kurallarına göre denetler ve ya **ALLOW (izin)** ya da **DENY (ret)** verir —
ve her kararı kaydeder. Bu eklenti, bunun VS Code içindeki kontrol panelidir.

## Adım 0 — Ön koşul: gateway'i derle (tek sefer)

Eklenti, **`gateway-agent`** adında küçük bir binary'yi çalıştırır. Bir kez derle:

```bash
# repo kök dizininde (ai-coding-governance/)
go build -o /usr/local/bin/gateway-agent ./apps/gateway-agent
```

> Go kurulu değil mi? `brew install go` (macOS). Farklı bir konum mu istiyorsun?
> İstediğin yere derleyip Ayarlar'dan **`aigw.gatewayPath`**'i o yola ayarla.

Bulunduğunu doğrula:

```bash
which gateway-agent        # bir yol yazdırmalı
```

Boş çıkarsa, eklentideki **Start** düğmesi *"gateway binary not found"* der —
bir özelliğin "çalışmıyor" görünmesinin **1 numaralı sebebi** budur.

## Adım 1 — Eklentiyi kur

- `.vsix` ile: **Extensions paneli → ⋯ → Install from VSIX…** ve
  `aigw-vscode-0.1.0.vsix`'i seç, **ya da** terminalden:
  ```bash
  code --install-extension aigw-vscode-0.1.0.vsix
  ```
- Sonra **VS Code'u yeniden yükle** (Komut Paleti → *Developer: Reload Window*).
  Yeni kurulan eklenti, yeniden yükleme yapılmadan etkinleşmez — "hiçbir şey
  olmuyor" şikayetinin bir diğer yaygın sebebi.

## Adım 2 — Paneli aç

Activity Bar'daki (sol kenar) **🛡 kalkan** ikonuna tıkla → **AI Governance**.
Üç bölüm göreceksin:

| Bölüm | Ne gösterir |
|-------|-------------|
| **Governance** | gateway durumu + karar sayaçları |
| **AI Agents** | AIGW'nin denetleyebileceği ajanlar (birine tıklayıp seç) |
| **Recent Decisions** | canlı ALLOW / DENY akışı |

## Adım 3 — Gateway'i başlat

1. **Bir klasör aç** (File → Open Folder). Gateway her çalışma alanına özeldir.
2. **Start Gateway**'e tıkla (Governance bölümünde veya dashboard araç çubuğunda).
3. Durum rozeti **running** olur ve durum çubuğunda `🛡 AIGW` görünür.

İlk başlatışta eklenti, çalışma alanına `.aigw/policies/no-field-injection.json`
dosyasını otomatik ekler ki uygulanacak bir kural olsun.

## Adım 4 — Demoyu çalıştır (gerçek bir DENY gör)

1. Komut Paleti (`Cmd/Ctrl+Shift+P`) → **AIGW: Run Policy Demo**.
2. Eklenti, gateway'e bir Java `@Autowired` field-injection düzenlemesi gönderir.
3. Sonuç: **DENY — "Use constructor injection."**
4. Karar, **Recent Decisions**'ta ve dashboard akışında belirir.

Uyumlu (izin verilen) sürümü görmek için `examples/demo/Good.java`'yı aç.

## Adım 5 — Dashboard'u aç

Komut Paleti → **AIGW: Open Governance Dashboard** (veya durum çubuğundaki
kalkana tıkla). Dashboard, ajanların çalışmasıyla güncellenen canlı sayaçları ve
karar akışını gösterir.

## Adım 6 — Gerçek ajanlarını bağla

Komut Paleti → **AIGW: Configure AI Agents for this Workspace** → ajanını seç
(Claude Code, Copilot, Cursor, Gemini, Cline…). O ajanın MCP / tool runner'ını
gateway'e yönlendir. Tek gateway hepsini denetler.

## Policy'yi arayüzden düzenle (YAML yok)

**Control Panel → Policies** sekmesini aç (veya **AIGW: Manage Policies**):

- `.aigw/policies/` içindeki her policy'yi kararı ve önem derecesiyle gör.
- Formu doldur — **ad, dil, önem, işlem, karar, feedback** — ve **Save policy**'e bas.
  Eklenti canonical JSON'u senin için yazar.
- **Edit JSON** dosyayı editörde açar; **Delete** siler.
- Değişikliğin uygulanması için **gateway'i yeniden başlat** (Stop → Start).

## SonarQube'u bağla

**Control Panel → Integrations** sekmesi (veya **AIGW: Configure Integrations**):

1. **Server URL** (ör. `https://sonarcloud.io`), **Project key** ve **Token** gir.
2. **Save** → `.aigw/integrations.json`'a yazılır (gitignore'lı — token'ın yerelde kalır).
3. **Test connection** → gerçek SonarQube Quality Gate'i çalıştırır ve **PASS / FAIL** gösterir.
4. CI'da aynı dosya gate'i besler:
   ```bash
   aigw sonar test            # exit 0 = gate OK, exit 1 = gate başarısız
   ```

## Sonar Guard — Copilot'un ürettiği kodu Sonar bulgusuz tut

Copilot (inline, Chat, Agent) veya başka bir asistan kod yazdığında Sonar Guard akışı şöyle işler:

1. **SonarQube for IDE** (Connected Mode) kodu sunucundaki Quality Profile ile analiz eder. Bu adım 0 token harcar.
2. Sonar'ın kendi quick-fix'leri tek seferde uygulanır. Bu adım da 0 token harcar.
3. Kalan bulgu varsa ve seçmişsen **yerel LLM** veya **Copilot modeli** bunları **bir kez** düzeltir. Modele yalnızca bulgular ve ilgili kod parçası gider. Kurallar gönderilmez ve döngü kurulmaz.

Kurulum:

1. **SonarQube for IDE** (`SonarSource.sonarlint-vscode`) eklentisini kur.
2. Integrations → Sonar bilgilerini kaydet → **Bind SonarQube for IDE to this connection**. İstenirse token'ı SonarQube for IDE bağlantısına bir kez gir.
3. **Sonar Guard** bölümünde ayarları yap:
   - **Fixer**: `Off` seçersen yalnızca quick-fix'ler çalışır. `Local LLM` seçersen URL ve model gir (ör. `glm-5.3`), ardından **Set local LLM API key**. `Copilot model` seçersen istersen model ailesini belirt.
   - **Scope**: `Changed lines only` önerilir. Eski koda dokunmaz ve en ucuz seçenektir.
4. Durum çubuğundaki **Sonar Guard** öğesine tıklayarak aç/kapat, fixer değiştir veya mevcut dosyayı elle kontrol et.
5. Her çalışma `.aigw/sonar-guard.jsonl` dosyasına kaydedilir: bulunan, otomatik düzeltilen ve kalan bulgular, model çağrısı sayısı, prompt boyutu.

GLM'in vLLM üzerinde "thinking" modunu kapatmak için `aigw.sonarGuard.localLlm.extraBody` ayarına
`{"chat_template_kwargs": {"enable_thinking": false}}` gir.

## Kendi politikanı elle yaz

`.aigw/policies/` içine doğrudan bir JSON dosyası da koyup gateway'i yeniden başlatabilirsin:

```jsonc
{
  "apiVersion": "aigateway.io/v1",
  "kind": "Policy",
  "metadata": { "id": "benim-kuralim", "version": "1.0.0", "owner": "ben" },
  "spec": {
    "scope": { "languages": ["java"] },
    "rules": [{
      "id": "benim-kuralim",
      "trigger": "before_tool_execution",
      "operation": "workspace.apply_patch",
      "severity": "CRITICAL",
      "validator": { "type": "ast", "engine": "java" },
      "action": { "decision": "DENY", "feedback": "Düzeltmeyi burada açıkla." }
    }]
  }
}
```

## Sorun giderme

| Belirti | Sebep | Çözüm |
|---------|-------|-------|
| "gateway binary not found" | `gateway-agent` PATH'te değil | Derle (Adım 0) veya `aigw.gatewayPath`'i ayarla |
| Kurulumdan sonra hiçbir şey olmuyor | Eklenti etkinleşmemiş | *Developer: Reload Window* |
| "open a folder first" | Açık çalışma alanı yok | File → Open Folder |
| Demo "allowed" diyor | Yayınlı politika yok | `.aigw/policies/` içinde kural olduğundan emin ol (Start'ta otomatik eklenir) |
| Canlı karar gelmiyor | Gateway çalışmıyor | **Start Gateway**'e bas; "AI Governance" Output kanalını kontrol et |

Loglar: **View → Output → "AI Governance"**.

---

<div align="center"><sub>AI Coding Governance Platform · Apache-2.0</sub></div>
