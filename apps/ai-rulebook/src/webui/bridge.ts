// Turns the IDE host (VS Code webview API or IntelliJ JCEF query) into a Host object.
import { HOST_METHODS, type Host } from "../core/host";

type Pending = { resolve: (v: any) => void; reject: (e: Error) => void };

declare global {
  interface Window {
    acquireVsCodeApi?: () => { postMessage(msg: unknown): void };
    __rbPost?: (msg: string) => void;
    __rbReceive?: (msg: any) => void;
  }
}

export type HostEvent = { event: string; data?: any };

export function createBridge(onEvent: (e: HostEvent) => void): Promise<Host> {
  const pending = new Map<number, Pending>();
  let seq = 0;
  let send: (msg: unknown) => void;

  const receive = (msg: any) => {
    if (!msg || typeof msg !== "object") return;
    if (typeof msg.id === "number" && pending.has(msg.id)) {
      const p = pending.get(msg.id)!;
      pending.delete(msg.id);
      if (msg.error) p.reject(new Error(String(msg.error)));
      else p.resolve(msg.result);
    } else if (msg.event) {
      onEvent(msg as HostEvent);
    }
  };

  const make = (): Host => {
    const host: Record<string, unknown> = {};
    for (const m of HOST_METHODS) {
      host[m] = (...params: unknown[]) =>
        new Promise((resolve, reject) => {
          const id = ++seq;
          pending.set(id, { resolve, reject });
          send({ id, method: m, params });
        });
    }
    return host as unknown as Host;
  };

  return new Promise((resolve) => {
    if (typeof window.acquireVsCodeApi === "function") {
      const api = window.acquireVsCodeApi();
      send = (m) => api.postMessage(m);
      window.addEventListener("message", (e) => receive(e.data));
      resolve(make());
      return;
    }
    // IntelliJ injects window.__rbPost after the page loads.
    window.__rbReceive = receive;
    const ready = () => {
      if (typeof window.__rbPost === "function") {
        send = (m) => window.__rbPost!(JSON.stringify(m));
        resolve(make());
        return true;
      }
      return false;
    };
    if (ready()) return;
    const timer = setInterval(() => ready() && clearInterval(timer), 50);
  });
}
