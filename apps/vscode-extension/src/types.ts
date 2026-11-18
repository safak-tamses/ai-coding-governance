// Shared types for the AIGW VS Code extension.

export type Decision = "ALLOW" | "DENY";

/** One audit record as written by the gateway to audit.jsonl. */
export interface AuditEvent {
  event_id: string;
  provider: string;
  operation: string;
  resource: string;
  rule_id: string;
  decision: Decision;
  severity: string;
  timestamp: string;
}

/** A detected AI coding agent on this machine / workspace. */
export interface AgentInfo {
  id: string;
  label: string;
  detected: boolean;
  enforcement: string; // E1 | E2 | E3
}

export type GatewayState = "stopped" | "starting" | "running" | "error";
