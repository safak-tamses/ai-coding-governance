import { jsx as _jsx, jsxs as _jsxs } from "react/jsx-runtime";
import { useEffect, useState } from "react";
import { HashRouter, Routes, Route, NavLink } from "react-router-dom";
import { getJSON, postJSON, postText, API } from "./api";
// Enterprise Control Plane admin console (master plan §11.2). Every screen below
// is a real route; the data screens call the live control-plane API.
const NAV = [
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
function Panel({ title, children }) {
    return (_jsxs("section", { children: [_jsx("h2", { style: { marginTop: 0 }, children: title }), children] }));
}
function useFetch(fn, deps = []) {
    const [data, setData] = useState(null);
    const [err, setErr] = useState("");
    useEffect(() => {
        fn().then(setData).catch((e) => setErr(String(e)));
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, deps);
    return { data, err };
}
const th = { textAlign: "left", borderBottom: "2px solid #ddd", padding: "6px 10px" };
const td = { borderBottom: "1px solid #eee", padding: "6px 10px" };
function Dashboard() {
    const h = useFetch(() => getJSON("/healthz"));
    const a = useFetch(() => getJSON("/api/v1/agents/catalog"));
    const p = useFetch(() => getJSON("/api/v1/policies"));
    const d = useFetch(() => getJSON("/api/v1/devices"));
    return (_jsxs(Panel, { title: "Dashboard", children: [_jsxs("div", { style: { display: "flex", gap: 16, flexWrap: "wrap" }, children: [_jsx(Stat, { label: "Control plane", value: h.data?.status ?? "…" }), _jsx(Stat, { label: "Agents", value: a.data?.agents?.length ?? "…" }), _jsx(Stat, { label: "Policies", value: p.data?.policies?.length ?? 0 }), _jsx(Stat, { label: "Devices", value: d.data?.devices?.length ?? 0 })] }), _jsxs("p", { style: { color: "#888" }, children: ["API: ", API] })] }));
}
function Stat({ label, value }) {
    return (_jsxs("div", { style: { border: "1px solid #e5e5e5", borderRadius: 8, padding: 16, minWidth: 140 }, children: [_jsx("div", { style: { fontSize: 28, fontWeight: 700 }, children: value }), _jsx("div", { style: { color: "#666" }, children: label })] }));
}
function Agents() {
    const { data, err } = useFetch(() => getJSON("/api/v1/agents/catalog"));
    const agents = data?.agents ?? [];
    return (_jsxs(Panel, { title: "Agent Inventory", children: [err && _jsx(Err, { e: err }), _jsxs("table", { style: { borderCollapse: "collapse", width: "100%" }, children: [_jsx("thead", { children: _jsxs("tr", { children: [_jsx("th", { style: th, children: "Adapter" }), _jsx("th", { style: th, children: "Enforcement" }), _jsx("th", { style: th, children: "file_write" }), _jsx("th", { style: th, children: "shell" })] }) }), _jsx("tbody", { children: agents.map((x) => (_jsxs("tr", { children: [_jsx("td", { style: td, children: x.id }), _jsx("td", { style: td, children: x.enforcement_level }), _jsx("td", { style: td, children: x.coverage?.file_write ?? "—" }), _jsx("td", { style: td, children: x.coverage?.shell_execution ?? "—" })] }, x.id))) })] })] }));
}
function Devices() {
    const [refresh, setRefresh] = useState(0);
    const { data, err } = useFetch(() => getJSON("/api/v1/devices"), [refresh]);
    const devices = data?.devices ?? [];
    const enroll = async () => {
        await postJSON("/api/v1/devices/enroll", { organization: "acme", enrollment_token: "ui-token" });
        setRefresh((n) => n + 1);
    };
    return (_jsxs(Panel, { title: "Device Inventory", children: [err && _jsx(Err, { e: err }), _jsx("button", { onClick: enroll, children: "Enroll demo device" }), _jsxs("table", { style: { borderCollapse: "collapse", width: "100%", marginTop: 12 }, children: [_jsx("thead", { children: _jsxs("tr", { children: [_jsx("th", { style: th, children: "Device" }), _jsx("th", { style: th, children: "Org" }), _jsx("th", { style: th, children: "Status" })] }) }), _jsx("tbody", { children: devices.map((d) => (_jsxs("tr", { children: [_jsx("td", { style: td, children: d.device_id }), _jsx("td", { style: td, children: d.organization_id }), _jsx("td", { style: td, children: d.status })] }, d.device_id))) })] })] }));
}
function Users() {
    const [refresh, setRefresh] = useState(0);
    const [name, setName] = useState("");
    const { data, err } = useFetch(() => getJSON("/scim/v2/Users"), [refresh]);
    const users = data?.Resources ?? [];
    const add = async () => {
        if (!name)
            return;
        await postJSON("/scim/v2/Users", { userName: name });
        setName("");
        setRefresh((n) => n + 1);
    };
    return (_jsxs(Panel, { title: "User & Group Management (SCIM)", children: [err && _jsx(Err, { e: err }), _jsx("input", { value: name, onChange: (e) => setName(e.target.value), placeholder: "userName" }), _jsx("button", { onClick: add, children: "Provision user" }), _jsx("ul", { children: users.map((u) => _jsxs("li", { children: [u.userName, " \u2014 ", u.active ? "active" : "inactive"] }, u.id)) })] }));
}
function PolicyRegistry() {
    const { data, err } = useFetch(() => getJSON("/api/v1/policies"));
    const pols = data?.policies ?? [];
    return (_jsxs(Panel, { title: "Policy Registry / History", children: [err && _jsx(Err, { e: err }), _jsxs("table", { style: { borderCollapse: "collapse", width: "100%" }, children: [_jsx("thead", { children: _jsxs("tr", { children: [_jsx("th", { style: th, children: "Policy" }), _jsx("th", { style: th, children: "Versions" }), _jsx("th", { style: th, children: "Published idx" })] }) }), _jsx("tbody", { children: pols.map((p) => (_jsxs("tr", { children: [_jsx("td", { style: td, children: p.id }), _jsx("td", { style: td, children: p.versions }), _jsx("td", { style: td, children: p.published })] }, p.id))) })] })] }));
}
function Rollout() {
    const [refresh, setRefresh] = useState(0);
    const { data } = useFetch(() => getJSON("/api/v1/policies"), [refresh]);
    const pols = data?.policies ?? [];
    const act = async (id, what) => {
        await postText(`/api/v1/policies/${id}/${what}`);
        setRefresh((n) => n + 1);
    };
    return (_jsxs(Panel, { title: "Rollout & Rollback", children: [pols.map((p) => (_jsxs("div", { style: { marginBottom: 8 }, children: [_jsx("strong", { children: p.id }), " (published idx ", p.published, ")", " ", _jsx("button", { onClick: () => act(p.id, "publish"), children: "Publish latest" }), " ", _jsx("button", { onClick: () => act(p.id, "rollback"), children: "Rollback" })] }, p.id))), pols.length === 0 && _jsx("p", { children: "No policies yet. Create one in Policy Builder." })] }));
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
        }
        catch (e) {
            setOut(String(e));
        }
    };
    return (_jsxs(Panel, { title: "Policy Builder", children: [_jsx("p", { children: "Generates a canonical policy (no-field-injection) and stores it via the API." }), _jsx("input", { value: id, onChange: (e) => setId(e.target.value) }), _jsx("button", { onClick: create, children: "Create policy" }), _jsx("pre", { children: out })] }));
}
function Simulate() {
    const [content, setContent] = useState("public class P {\n  @Autowired\n  private Repo r;\n}");
    const [out, setOut] = useState("");
    const run = async () => {
        const reqs = [{ request_id: "ui", operation: "workspace.apply_patch", resource: "src/P.java", arguments: { content } }];
        try {
            const r = await postJSON("/api/v1/policies/x/simulate", reqs);
            setOut(JSON.stringify(r.results, null, 2));
        }
        catch (e) {
            setOut(String(e));
        }
    };
    return (_jsxs(Panel, { title: "Policy Simulation", children: [_jsx("p", { children: "Evaluates a sample change against the published policies (no live effect)." }), _jsx("textarea", { value: content, onChange: (e) => setContent(e.target.value), rows: 5, style: { width: "100%" } }), _jsx("button", { onClick: run, children: "Simulate" }), _jsx("pre", { children: out })] }));
}
function Health() {
    const { data, err } = useFetch(() => getJSON("/healthz"));
    return (_jsxs(Panel, { title: "System Health", children: [err && _jsx(Err, { e: err }), _jsx("pre", { children: JSON.stringify(data, null, 2) })] }));
}
function LiveJSON({ title, path, note }) {
    const { data, err } = useFetch(() => getJSON(path));
    return (_jsxs(Panel, { title: title, children: [note && _jsx("p", { style: { color: "#666" }, children: note }), err && _jsx(Err, { e: err }), _jsx("pre", { style: { background: "#f7f7f8", padding: 12, borderRadius: 6, overflowX: "auto" }, children: data ? JSON.stringify(data, null, 2) : "…" })] }));
}
function Err({ e }) {
    return _jsxs("p", { style: { color: "#dc2626" }, children: ["Error: ", e, " \u2014 is the control-plane running on ", API, "?"] });
}
export function App() {
    return (_jsx(HashRouter, { children: _jsxs("div", { style: { display: "flex", minHeight: "100vh", fontFamily: "system-ui, sans-serif" }, children: [_jsxs("nav", { style: { width: 230, borderRight: "1px solid #eee", padding: 16 }, children: [_jsx("h3", { style: { marginTop: 0 }, children: "AIGW" }), NAV.map((n) => (_jsx("div", { children: _jsx(NavLink, { to: n.path, style: ({ isActive }) => ({ display: "block", padding: "4px 0", color: isActive ? "#2563eb" : "#333", textDecoration: "none" }), children: n.title }) }, n.path)))] }), _jsx("main", { style: { flex: 1, padding: 24, maxWidth: 900 }, children: _jsxs(Routes, { children: [_jsx(Route, { path: "/", element: _jsx(Dashboard, {}) }), _jsx(Route, { path: "/org", element: _jsx(LiveJSON, { title: "Organization / Tenant", path: "/api/v1/organization", note: "Multi-tenant isolation is enforced at every API/audit query (master plan \u00A711.4)." }) }), _jsx(Route, { path: "/users", element: _jsx(Users, {}) }), _jsx(Route, { path: "/agents", element: _jsx(Agents, {}) }), _jsx(Route, { path: "/devices", element: _jsx(Devices, {}) }), _jsx(Route, { path: "/projects", element: _jsx(LiveJSON, { title: "Project & Repository", path: "/api/v1/projects", note: "Populated from enrolled devices' organizations/repositories." }) }), _jsx(Route, { path: "/policy-builder", element: _jsx(PolicyBuilder, {}) }), _jsx(Route, { path: "/policies", element: _jsx(PolicyRegistry, {}) }), _jsx(Route, { path: "/simulate", element: _jsx(Simulate, {}) }), _jsx(Route, { path: "/rollout", element: _jsx(Rollout, {}) }), _jsx(Route, { path: "/plugins", element: _jsx(LiveJSON, { title: "Plugin Registry", path: "/api/v1/plugins", note: "Signed WASM/subprocess validators (master plan \u00A710)." }) }), _jsx(Route, { path: "/integrations", element: _jsx(LiveJSON, { title: "Integration Management", path: "/api/v1/integrations/catalog" }) }), _jsx(Route, { path: "/audit", element: _jsx(LiveJSON, { title: "Audit Explorer", path: "/api/v1/audit/stats", note: "Source/prompt data is minimized by default (master plan \u00A713.2)." }) }), _jsx(Route, { path: "/violations", element: _jsx(LiveJSON, { title: "Violation Analytics", path: "/api/v1/audit/stats", note: "Derived from ingested audit events (master plan \u00A713.4)." }) }), _jsx(Route, { path: "/health", element: _jsx(Health, {}) })] }) })] }) }));
}
