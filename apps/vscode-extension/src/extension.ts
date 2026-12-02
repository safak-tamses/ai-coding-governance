import * as vscode from "vscode";
import * as fs from "fs";
import * as path from "path";
import { GatewayController } from "./gateway";
import { Dashboard } from "./dashboard";
import { AGENT_CATALOG, AgentsTree, DecisionsTree, StatusTree } from "./views";
import { GatewayState } from "./types";
import { SonarGuard, bindSonarLint } from "./sonarGuard";

const FIELD_INJECTION_POLICY = {
  apiVersion: "aigateway.io/v1",
  kind: "Policy",
  metadata: { id: "no-field-injection", version: "1.0.0", owner: "workspace" },
  spec: {
    scope: { languages: ["java"] },
    rules: [
      {
        id: "no-field-injection",
        trigger: "before_tool_execution",
        operation: "workspace.apply_patch",
        severity: "CRITICAL",
        validator: { type: "ast", engine: "java" },
        action: { decision: "DENY", feedback: "Use constructor injection." },
      },
    ],
  },
};

export function activate(context: vscode.ExtensionContext) {
  const output = vscode.window.createOutputChannel("AI Governance");
  const gw = new GatewayController(output);
  context.subscriptions.push(output, gw);

  // --- Sonar Guard: keep AI-generated code free of Sonar findings ------------
  const guard = new SonarGuard(context);
  context.subscriptions.push(
    guard,
    vscode.commands.registerCommand("aigw.sonarGuard.menu", () => guard.showMenu()),
    vscode.commands.registerCommand("aigw.sonarGuard.checkNow", () => guard.checkActiveEditor()),
    vscode.commands.registerCommand("aigw.sonarGuard.toggle", () =>
      guard.update("enabled", !guard.settings().enabled)
    ),
    vscode.commands.registerCommand("aigw.sonarGuard.selectFixer", () => guard.pickFixer()),
    vscode.commands.registerCommand("aigw.sonarGuard.setLocalApiKey", () => guard.setLocalApiKey()),
    vscode.commands.registerCommand("aigw.sonarGuard.testLocalLlm", () => guard.testLocalConnection()),
    vscode.commands.registerCommand("aigw.sonarGuard.bindSonarLint", () => bindSonarLint())
  );

  // --- Tree views ------------------------------------------------------------
  const statusTree = new StatusTree(gw);
  const agentsTree = new AgentsTree();
  const decisionsTree = new DecisionsTree(gw);
  context.subscriptions.push(
    vscode.window.registerTreeDataProvider("aigw.status", statusTree),
    vscode.window.registerTreeDataProvider("aigw.agents", agentsTree),
    vscode.window.registerTreeDataProvider("aigw.decisions", decisionsTree)
  );

  // --- Status bar ------------------------------------------------------------
  const statusBar = vscode.window.createStatusBarItem(vscode.StatusBarAlignment.Left, 100);
  statusBar.command = "aigw.openDashboard";
  context.subscriptions.push(statusBar);

  const renderStatusBar = (state: GatewayState) => {
    const denied = gw.recentDecisions(500).filter((d) => d.decision === "DENY").length;
    if (state === "running") {
      statusBar.text = `$(shield) AIGW${denied ? `  $(circle-slash) ${denied}` : ""}`;
      statusBar.tooltip = "AI Coding Governance — gateway running. Click for dashboard.";
    } else if (state === "error") {
      statusBar.text = `$(shield) AIGW: error`;
      statusBar.tooltip = "AIGW gateway failed to start. Check the gatewayPath setting.";
    } else {
      statusBar.text = `$(shield) AIGW: off`;
      statusBar.tooltip = "AI Coding Governance — gateway stopped. Click for dashboard.";
    }
    statusBar.show();
  };
  renderStatusBar(gw.state);
  context.subscriptions.push(
    gw.onState(renderStatusBar),
    gw.onDecision(() => renderStatusBar(gw.state))
  );

  // --- Commands --------------------------------------------------------------
  context.subscriptions.push(
    vscode.commands.registerCommand("aigw.openDashboard", () => Dashboard.show(context, gw)),

    vscode.commands.registerCommand("aigw.managePolicies", () => Dashboard.show(context, gw, "policies")),

    vscode.commands.registerCommand("aigw.configureIntegrations", () => Dashboard.show(context, gw, "integrations")),

    vscode.commands.registerCommand("aigw.start", async () => {
      await ensureWorkspaceScaffold();
      await gw.start();
    }),

    vscode.commands.registerCommand("aigw.stop", () => gw.stop()),

    vscode.commands.registerCommand("aigw.runDemo", async () => {
      if (!vscode.workspace.workspaceFolders?.length) {
        vscode.window.showErrorMessage("AIGW: open a folder first, then run the demo.");
        return;
      }
      await ensureWorkspaceScaffold();
      await gw.start();
      if (gw.state !== "running") {
        // start() already surfaced an actionable message (e.g. binary missing).
        return;
      }
      await vscode.window.withProgress(
        { location: vscode.ProgressLocation.Notification, title: "AIGW: evaluating a field-injection edit…" },
        async () => {
          try {
            const { denied, feedback } = await gw.runDemo();
            if (denied) {
              vscode.window.showWarningMessage(
                `AIGW blocked the edit (as intended). Agent feedback: ${cleanFeedback(feedback)}`
              );
            } else {
              vscode.window.showInformationMessage(
                "AIGW allowed the edit. (Publish the no-field-injection policy to see a DENY.)"
              );
            }
            Dashboard.show(context, gw);
          } catch (e: any) {
            vscode.window.showErrorMessage(`AIGW demo failed: ${e.message}`);
          }
        }
      );
    }),

    vscode.commands.registerCommand("aigw.configureAgents", async (preselect?: string) => {
      await ensureWorkspaceScaffold();
      const pick =
        preselect ??
        (
          await vscode.window.showQuickPick(
            AGENT_CATALOG.map((a) => ({ label: a.label, description: `${a.id} · ${a.enforcement}`, id: a.id })),
            { title: "Which AI agent should this workspace govern?", placeHolder: "Select an agent provider" }
          )
        )?.id;
      if (!pick) {
        return;
      }
      await vscode.workspace.getConfiguration("aigw").update("provider", pick, vscode.ConfigurationTarget.Workspace);
      agentsTree.refresh();
      const openDocs = "How to connect";
      const choice = await vscode.window.showInformationMessage(
        `AIGW will govern "${pick}" in this workspace. Point the agent's MCP/tool runner at the gateway, then Start.`,
        "Start gateway",
        openDocs
      );
      if (choice === "Start gateway") {
        await gw.start();
      } else if (choice === openDocs) {
        const readme = vscode.Uri.joinPath(context.extensionUri, "README.md");
        void vscode.commands.executeCommand("markdown.showPreview", readme);
      }
    }),

    vscode.commands.registerCommand("aigw.openWalkthrough", () =>
      vscode.commands.executeCommand(
        "workbench.action.openWalkthrough",
        `${context.extension.id}#aigw.gettingStarted`,
        false
      )
    ),

    vscode.commands.registerCommand("aigw.openTutorial", () => {
      const tutorial = vscode.Uri.joinPath(context.extensionUri, "TUTORIAL.md");
      void vscode.commands.executeCommand("markdown.showPreview", tutorial);
    }),

    vscode.commands.registerCommand("aigw.refresh", () => {
      statusTree.refresh();
      agentsTree.refresh();
      decisionsTree.refresh();
    })
  );

  // --- Auto-start ------------------------------------------------------------
  const cfg = vscode.workspace.getConfiguration("aigw");
  const root = vscode.workspace.workspaceFolders?.[0]?.uri.fsPath;
  if (cfg.get<boolean>("autoStart") && root && fs.existsSync(path.join(root, ".aigw"))) {
    void gw.start();
  }

  output.appendLine("[aigw] extension activated");
}

export function deactivate() {
  /* subscriptions dispose the gateway */
}

/** Create .aigw/policies with the demo policy on first use, if absent. */
async function ensureWorkspaceScaffold(): Promise<void> {
  const root = vscode.workspace.workspaceFolders?.[0]?.uri.fsPath;
  if (!root) {
    return;
  }
  const policiesDir = path.join(
    root,
    vscode.workspace.getConfiguration("aigw").get<string>("policiesDir", ".aigw/policies")
  );
  const policyFile = path.join(policiesDir, "no-field-injection.json");
  try {
    fs.mkdirSync(policiesDir, { recursive: true });
    if (!fs.existsSync(policyFile)) {
      fs.writeFileSync(policyFile, JSON.stringify(FIELD_INJECTION_POLICY, null, 2));
    }
  } catch {
    /* best effort */
  }
}

function cleanFeedback(text: string): string {
  return text.replace(/\s+/g, " ").trim().slice(0, 240);
}
