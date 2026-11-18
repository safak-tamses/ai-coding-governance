import { useEffect, useState, type ReactNode } from "react";
import { HashRouter, Routes, Route, NavLink } from "react-router-dom";
import { getJSON, postJSON, postText, API } from "./api";

// Enterprise Control Plane admin console (master plan §11.2). Every screen below
// is a real route; the data screens call the live control-plane API.

const NAV: { path: string; title: string }[] = [
  { path: "/", title: "Dashboard" },
  { path: "/org", title: "Organization / Tenant" },
  { path: "/users", title: "User & Group Management" },
  { path: "/agents", title: "Agent Inventory" },
  { path: "/devices", title: "Device Inventory" },
  { path: "/projects", title: "Project & Repository" },
  { path: "/policy-builder", title: "Policy Builder" },
  { path: "/policies", title: "Policy Registry / History" },
  { path: "/simulate", title: "Policy Simulation" },
  { path: "/rollout", title: "Rollout & Rollback" },
  { path: "/plugins", title: "Plugin Registry" },
  { path: "/integrations", title: "Integration Management" },
  { path: "/audit", title: "Audit Explorer" },
  { path: "/violations", title: "Violation Analytics" },
  { path: "/health", title: "System Health" },
];

function Panel({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section>
      <h2 style={{ marginTop: 0 }}>{title}</h2>
      {children}
    </section>
  );
}

function useFetch<T>(fn: () => Promise<T>, deps: any[] = []) {
  const [data, setData] = useState<T | null>(null);
  const [err, setErr] = useState("");
  useEffect(() => {
    fn().then(setData).catch((e) => setErr(String(e)));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, deps);
  return { data, err };
}

const th: React.CSSProperties = { textAlign: "left", borderBottom: "2px solid #ddd", padding: "6px 10px" };
const td: React.CSSProperties = { borderBottom: "1px solid #eee", padding: "6px 10px" };

function Dashboard() {
  const h = useFetch(() => getJSON("/healthz"));
  const a = useFetch(() => getJSON("/api/v1/agents/catalog"));
  const p = useFetch(() => getJSON("/api/v1/policies"));
  const d = useFetch(() => getJSON("/api/v1/devices"));
  return (
    <Panel title="Dashboard">
      <div style={{ display: "flex", gap: 16, flexWrap: "wrap" }}>
        <Stat label="Control plane" value={(h.data as any)?.status ?? "…"} />
        <Stat label="Agents" value={(a.data as any)?.agents?.length ?? "…"} />
        <Stat label="Policies" value={(p.data as any)?.policies?.length ?? 0} />
        <Stat label="Devices" value={(d.data as any)?.devices?.length ?? 0} />
      </div>
      <p style={{ color: "#888" }}>API: {API}</p>
    </Panel>
  );
}

function Stat({ label, value }: { label: string; value: any }) {
  return (
    <div style={{ border: "1px solid #e5e5e5", borderRadius: 8, padding: 16, minWidth: 140 }}>
      <div style={{ fontSize: 28, fontWeight: 700 }}>{value}</div>
      <div style={{ color: "#666" }}>{label}</div>
    </div>
  );
}

function Agents() {
  const { data, err } = useFetch(() => getJSON("/api/v1/agents/catalog"));
  const agents = (data as any)?.agents ?? [];
  return (
    <Panel title="Agent Inventory">
      {err && <Err e={err} />}
      <table style={{ borderCollapse: "collapse", width: "100%" }}>
        <thead><tr><th style={th}>Adapter</th><th style={th}>Enforcement</th><th style={th}>file_write</th><th style={th}>shell</th></tr></thead>
        <tbody>{agents.map((x: any) => (
          <tr key={x.id}><td style={td}>{x.id}</td><td style={td}>{x.enforcement_level}</td><td style={td}>{x.coverage?.file_write ?? "—"}</td><td style={td}>{x.coverage?.shell_execution ?? "—"}</td></tr>
        ))}</tbody>
      </table>
    </Panel>
  );
}

function Devices() {
  const [refresh, setRefresh] = useState(0);
  const { data, err } = useFetch(() => getJSON("/api/v1/devices"), [refresh]);
  const devices = (data as any)?.devices ?? [];
  const enroll = async () => {
    await postJSON("/api/v1/devices/enroll", { organization: "acme", enrollment_token: "ui-token" });
    setRefresh((n) => n + 1);
  };
  return (
    <Panel title="Device Inventory">
      {err && <Err e={err} />}
      <button onClick={enroll}>Enroll demo device</button>
      <table style={{ borderCollapse: "collapse", width: "100%", marginTop: 12 }}>
        <thead><tr><th style={th}>Device</th><th style={th}>Org</th><th style={th}>Status</th></tr></thead>
        <tbody>{devices.map((d: any) => (
          <tr key={d.device_id}><td style={td}>{d.device_id}</td><td style={td}>{d.organization_id}</td><td style={td}>{d.status}</td></tr>
        ))}</tbody>
      </table>
    </Panel>
  );
}

function Users() {
  const [refresh, setRefresh] = useState(0);
  const [name, setName] = useState("");
  const { data, err } = useFetch(() => getJSON("/scim/v2/Users"), [refresh]);
  const users = (data as any)?.Resources ?? [];
  const add = async () => {
    if (!name) return;
    await postJSON("/scim/v2/Users", { userName: name });
    setName("");
    setRefresh((n) => n + 1);
  };
  return (
    <Panel title="User & Group Management (SCIM)">
      {err && <Err e={err} />}
      <input value={name} onChange={(e) => setName(e.target.value)} placeholder="userName" />
      <button onClick={add}>Provision user</button>
      <ul>{users.map((u: any) => <li key={u.id}>{u.userName} — {u.active ? "active" : "inactive"}</li>)}</ul>
    </Panel>
  );
}

function PolicyRegistry() {
  const { data, err } = useFetch(() => getJSON("/api/v1/policies"));
  const pols = (data as any)?.policies ?? [];
  return (
    <Panel title="Policy Registry / History">
      {err && <Err e={err} />}
      <table style={{ borderCollapse: "collapse", width: "100%" }}>
        <thead><tr><th style={th}>Policy</th><th style={th}>Versions</th><th style={th}>Published idx</th></tr></thead>
        <tbody>{pols.map((p: any) => (
          <tr key={p.id}><td style={td}>{p.id}</td><td style={td}>{p.versions}</td><td style={td}>{p.published}</td></tr>
        ))}</tbody>
      </table>
    </Panel>
  );
}

function Rollout() {
  const [refresh, setRefresh] = useState(0);
  const { data } = useFetch(() => getJSON("/api/v1/policies"), [refresh]);
  const pols = (data as any)?.policies ?? [];
  const act = async (id: string, what: "publish" | "rollback") => {
    await postText(`/api/v1/policies/${id}/${what}`);
    setRefresh((n) => n + 1);
  };
  return (
    <Panel title="Rollout & Rollback">
      {pols.map((p: any) => (
        <div key={p.id} style={{ marginBottom: 8 }}>
          <strong>{p.id}</strong> (published idx {p.published}){" "}
          <button onClick={() => act(p.id, "publish")}>Publish latest</button>{" "}
          <button onClick={() => act(p.id, "rollback")}>Rollback</button>
        </div>
      ))}
      {pols.length === 0 && <p>No policies yet. Create one in Policy Builder.</p>}
    </Panel>
  );
}

function PolicyBuilder() {
  const [id, setId] = useState("demo-policy");
  const [out, setOut] = useState("");
  const create = async () => {
    const policy = {
      apiVersion: "aigateway.io/v1", kind: "Policy",
      metadata: { id, version: "1.0.0", owner: "admin-console" },
      spec: {
        scope: { languages: ["java"] },
        rules: [{
          id: "no-field-injection", trigger: "before_tool_execution", operation: "workspace.apply_patch",
          severity: "CRITICAL", validator: { type: "ast", engine: "java" },
          action: { decision: "DENY", feedback: "Use constructor injection." },
        }],
      },
    };
    try {
      const r = await postJSON("/api/v1/policies", policy);
      setOut("Created: " + JSON.stringify(r));
    } catch (e) { setOut(String(e)); }
  };
  return (
    <Panel title="Policy Builder">
      <p>Generates a canonical policy (no-field-injection) and stores it via the API.</p>
      <input value={id} onChange={(e) => setId(e.target.value)} />
      <button onClick={create}>Create policy</button>
      <pre>{out}</pre>
    </Panel>
  );
}

function Simulate() {
  const [content, setContent] = useState("public class P {\n  @Autowired\n  private Repo r;\n}");
  const [out, setOut] = useState("");
  const run = async () => {
    const reqs = [{ request_id: "ui", operation: "workspace.apply_patch", resource: "src/P.java", arguments: { content } }];
    try {
      const r = await postJSON("/api/v1/policies/x/simulate", reqs);
      setOut(JSON.stringify(r.results, null, 2));
    } catch (e) { setOut(String(e)); }
  };
  return (
    <Panel title="Policy Simulation">
      <p>Evaluates a sample change against the published policies (no live effect).</p>
      <textarea value={content} onChange={(e) => setContent(e.target.value)} rows={5} style={{ width: "100%" }} />
      <button onClick={run}>Simulate</button>
      <pre>{out}</pre>
    </Panel>
  );
}

function Health() {
  const { data, err } = useFetch(() => getJSON("/healthz"));
  return (
    <Panel title="System Health">
      {err && <Err e={err} />}
      <pre>{JSON.stringify(data, null, 2)}</pre>
    </Panel>
  );
}

function LiveJSON({ title, path, note }: { title: string; path: string; note?: string }) {
  const { data, err } = useFetch(() => getJSON(path));
  return (
    <Panel title={title}>
      {note && <p style={{ color: "#666" }}>{note}</p>}
      {err && <Err e={err} />}
      <pre style={{ background: "#f7f7f8", padding: 12, borderRadius: 6, overflowX: "auto" }}>
        {data ? JSON.stringify(data, null, 2) : "…"}
      </pre>
    </Panel>
  );
}

function Err({ e }: { e: string }) {
  return <p style={{ color: "#dc2626" }}>Error: {e} — is the control-plane running on {API}?</p>;
}

export function App() {
  return (
    <HashRouter>
      <div style={{ display: "flex", minHeight: "100vh", fontFamily: "system-ui, sans-serif" }}>
        <nav style={{ width: 230, borderRight: "1px solid #eee", padding: 16 }}>
          <h3 style={{ marginTop: 0 }}>AIGW</h3>
          {NAV.map((n) => (
            <div key={n.path}>
              <NavLink to={n.path} style={({ isActive }) => ({ display: "block", padding: "4px 0", color: isActive ? "#2563eb" : "#333", textDecoration: "none" })}>
                {n.title}
              </NavLink>
            </div>
          ))}
        </nav>
        <main style={{ flex: 1, padding: 24, maxWidth: 900 }}>
          <Routes>
            <Route path="/" element={<Dashboard />} />
            <Route path="/org" element={<LiveJSON title="Organization / Tenant" path="/api/v1/organization" note="Multi-tenant isolation is enforced at every API/audit query (master plan §11.4)." />} />
            <Route path="/users" element={<Users />} />
            <Route path="/agents" element={<Agents />} />
            <Route path="/devices" element={<Devices />} />
            <Route path="/projects" element={<LiveJSON title="Project & Repository" path="/api/v1/projects" note="Populated from enrolled devices' organizations/repositories." />} />
            <Route path="/policy-builder" element={<PolicyBuilder />} />
            <Route path="/policies" element={<PolicyRegistry />} />
            <Route path="/simulate" element={<Simulate />} />
            <Route path="/rollout" element={<Rollout />} />
            <Route path="/plugins" element={<LiveJSON title="Plugin Registry" path="/api/v1/plugins" note="Signed WASM/subprocess validators (master plan §10)." />} />
            <Route path="/integrations" element={<LiveJSON title="Integration Management" path="/api/v1/integrations/catalog" />} />
            <Route path="/audit" element={<LiveJSON title="Audit Explorer" path="/api/v1/audit/stats" note="Source/prompt data is minimized by default (master plan §13.2)." />} />
            <Route path="/violations" element={<LiveJSON title="Violation Analytics" path="/api/v1/audit/stats" note="Derived from ingested audit events (master plan §13.4)." />} />
            <Route path="/health" element={<Health />} />
          </Routes>
        </main>
      </div>
    </HashRouter>
  );
}
