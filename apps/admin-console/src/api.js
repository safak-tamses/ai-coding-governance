// Control-plane API client for the admin console.
const API = import.meta.env?.VITE_API ?? "http://localhost:8080";
// Admin key by default so write screens work in dev; override via VITE_API_KEY.
const KEY = import.meta.env?.VITE_API_KEY ?? "dev-admin-key";
function headers(json = false) {
    const h = { "X-API-Key": KEY };
    if (json)
        h["Content-Type"] = "application/json";
    return h;
}
export async function getJSON(path) {
    const r = await fetch(`${API}${path}`, { headers: headers() });
    if (!r.ok)
        throw new Error(`${r.status} ${await r.text()}`);
    return r.json();
}
export async function postJSON(path, body) {
    const r = await fetch(`${API}${path}`, {
        method: "POST",
        headers: headers(true),
        body: typeof body === "string" ? body : JSON.stringify(body),
    });
    if (!r.ok)
        throw new Error(`${r.status} ${await r.text()}`);
    const t = await r.text();
    return t ? JSON.parse(t) : {};
}
export async function postText(path) {
    const r = await fetch(`${API}${path}`, { method: "POST", headers: headers() });
    if (!r.ok)
        throw new Error(`${r.status} ${await r.text()}`);
    const t = await r.text();
    return t ? JSON.parse(t) : {};
}
export { API };
