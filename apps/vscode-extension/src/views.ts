import * as vscode from "vscode";
import { GatewayController } from "./gateway";
import { AgentInfo, AuditEvent } from "./types";

/** The catalogue of agents the platform governs, with default enforcement. */
export const AGENT_CATALOG: AgentInfo[] = [
  { id: "claude-code", label: "Claude Code", detected: false, enforcement: "E2" },
  { id: "copilot-cli", label: "GitHub Copilot", detected: false, enforcement: "E1" },
  { id: "cursor", label: "Cursor", detected: false, enforcement: "E2" },
  { id: "gemini-cli", label: "Gemini CLI", detected: false, enforcement: "E2" },
  { id: "cline", label: "Cline", detected: false, enforcement: "E1" },
  { id: "codex", label: "OpenAI Codex", detected: false, enforcement: "E2" },
  { id: "continue", label: "Continue", detected: false, enforcement: "E1" },
  { id: "aider", label: "Aider", detected: false, enforcement: "E3" },
  { id: "openhands", label: "OpenHands", detected: false, enforcement: "E1" },
  { id: "zed-acp", label: "Zed (ACP)", detected: false, enforcement: "E1" },
];

class Leaf extends vscode.TreeItem {
  constructor(
    label: string,
    description?: string,
    icon?: vscode.ThemeIcon,
    tooltip?: string
  ) {
    super(label, vscode.TreeItemCollapsibleState.None);
    this.description = description;
    this.iconPath = icon;
    this.tooltip = tooltip;
  }
}

export class StatusTree implements vscode.TreeDataProvider<vscode.TreeItem> {
  private readonly _onDidChange = new vscode.EventEmitter<void>();
  readonly onDidChangeTreeData = this._onDidChange.event;

  constructor(private readonly gw: GatewayController) {
    gw.onState(() => this._onDidChange.fire());
    gw.onDecision(() => this._onDidChange.fire());
  }

  refresh() {
    this._onDidChange.fire();
  }

  getTreeItem(e: vscode.TreeItem) {
    return e;
  }

  getChildren(): vscode.TreeItem[] {
    const s = this.gw.state;
    const stateIcon =
      s === "running"
        ? new vscode.ThemeIcon("pass-filled", new vscode.ThemeColor("charts.green"))
        : s === "error"
        ? new vscode.ThemeIcon("error", new vscode.ThemeColor("charts.red"))
        : new vscode.ThemeIcon("circle-slash");

    const decisions = this.gw.recentDecisions(500);
    const denied = decisions.filter((d) => d.decision === "DENY").length;

    return [
      new Leaf("Gateway", s, stateIcon, "Local governance runtime status"),
      new Leaf(
        "Enforced decisions",
        String(decisions.length),
        new vscode.ThemeIcon("law"),
        "Total ALLOW + DENY decisions recorded"
      ),
      new Leaf(
        "Blocked",
        String(denied),
        new vscode.ThemeIcon(
          "shield",
          new vscode.ThemeColor(denied ? "charts.red" : "foreground")
        ),
        "Policy violations the gateway blocked"
      ),
    ];
  }
}

export class AgentsTree implements vscode.TreeDataProvider<vscode.TreeItem> {
  private readonly _onDidChange = new vscode.EventEmitter<void>();
  readonly onDidChangeTreeData = this._onDidChange.event;

  refresh() {
    this._onDidChange.fire();
  }

  getTreeItem(e: vscode.TreeItem) {
    return e;
  }

  getChildren(): vscode.TreeItem[] {
    return AGENT_CATALOG.map((a) => {
      const item = new Leaf(
        a.label,
        a.enforcement,
        new vscode.ThemeIcon("robot"),
        `${a.id} — enforcement level ${a.enforcement}`
      );
      item.command = {
        command: "aigw.configureAgents",
        title: "Configure",
        arguments: [a.id],
      };
      return item;
    });
  }
}

export class DecisionsTree implements vscode.TreeDataProvider<vscode.TreeItem> {
  private readonly _onDidChange = new vscode.EventEmitter<void>();
  readonly onDidChangeTreeData = this._onDidChange.event;

  constructor(private readonly gw: GatewayController) {
    gw.onDecision(() => this._onDidChange.fire());
    gw.onState(() => this._onDidChange.fire());
  }

  refresh() {
    this._onDidChange.fire();
  }

  getTreeItem(e: vscode.TreeItem) {
    return e;
  }

  getChildren(): vscode.TreeItem[] {
    const items = this.gw.recentDecisions(50);
    if (items.length === 0) {
      return [new Leaf("No decisions yet", "", new vscode.ThemeIcon("history"))];
    }
    return items.map((e: AuditEvent) => {
      const deny = e.decision === "DENY";
      const item = new Leaf(
        e.resource || e.operation,
        deny ? `DENY · ${e.rule_id || e.severity}` : "ALLOW",
        new vscode.ThemeIcon(
          deny ? "circle-slash" : "check",
          new vscode.ThemeColor(deny ? "charts.red" : "charts.green")
        ),
        `${e.provider} · ${e.operation}\n${e.timestamp}`
      );
      return item;
    });
  }
}
