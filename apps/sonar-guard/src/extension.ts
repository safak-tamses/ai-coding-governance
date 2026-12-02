import * as vscode from "vscode";
import { SonarGuard } from "./guard";
import { SidebarProvider } from "./sidebar";
import { SERVER_TOKEN_SECRET, bindProject, installSonarIde, serverConfig, testServer } from "./sonar";

export function activate(context: vscode.ExtensionContext) {
  const guard = new SonarGuard(context);
  const sidebar = new SidebarProvider(context, guard);

  context.subscriptions.push(
    guard,
    vscode.window.registerWebviewViewProvider(SidebarProvider.viewId, sidebar, {
      webviewOptions: { retainContextWhenHidden: true },
    }),

    vscode.commands.registerCommand("sonarGuard.openPanel", () =>
      vscode.commands.executeCommand("workbench.view.extension.sonarGuard")
    ),
    vscode.commands.registerCommand("sonarGuard.menu", () => guard.showMenu()),
    vscode.commands.registerCommand("sonarGuard.checkNow", () => guard.checkActiveEditor()),
    vscode.commands.registerCommand("sonarGuard.toggle", () => guard.update("enabled", !guard.settings().enabled)),
    vscode.commands.registerCommand("sonarGuard.selectFixer", () => guard.pickFixer()),
    vscode.commands.registerCommand("sonarGuard.setLocalApiKey", () => guard.setLocalApiKey()),
    vscode.commands.registerCommand("sonarGuard.testLocalLlm", () => guard.testLocalConnection()),
    vscode.commands.registerCommand("sonarGuard.testServer", async () => {
      const r = await vscode.window.withProgress(
        { location: vscode.ProgressLocation.Notification, title: "Sonar Guard: testing SonarQube connection…" },
        async () => testServer(context, serverConfig(), (await context.secrets.get(SERVER_TOKEN_SECRET)) ?? "")
      );
      if (r.ok) {
        vscode.window.showInformationMessage(`Sonar Guard: ${r.text}`);
      } else {
        vscode.window.showErrorMessage(`Sonar Guard: ${r.text}`);
      }
    }),
    vscode.commands.registerCommand("sonarGuard.installSonarIde", () => installSonarIde(context)),
    vscode.commands.registerCommand("sonarGuard.bindProject", () => bindProject(serverConfig())),
    vscode.commands.registerCommand("sonarGuard.showLog", () => guard.showLog())
  );

  // First run in a workspace without a server configured: point to the setup.
  const cfg = serverConfig();
  const key = "sonarGuard.setupPrompted";
  if ((!cfg.url || !cfg.projectKey) && vscode.workspace.workspaceFolders?.length && !context.workspaceState.get(key)) {
    void context.workspaceState.update(key, true);
    void vscode.window
      .showInformationMessage("Sonar Guard: connect your SonarQube project to check Copilot's code against its rules.", "Set up")
      .then((c) => c === "Set up" && vscode.commands.executeCommand("sonarGuard.openPanel"));
  }
}

export function deactivate() {
  /* disposables handle cleanup */
}
