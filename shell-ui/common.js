// Helpers shared by the shell's scripts.
export const cfg = window.__WEBONIUM__;
export const $ = (id) => document.getElementById(id);
export const lang = (cfg.language || navigator.language || "en").toLowerCase().startsWith("pt") ? "pt-BR" : "en";

export async function api(method, path, body) {
  const resp = await fetch(cfg.api + path, {
    method,
    headers: { Authorization: "Bearer " + cfg.token, ...(body ? { "Content-Type": "application/json" } : {}) },
    body: body ? JSON.stringify(body) : undefined,
  });
  if (resp.status === 204) return null;
  const data = await resp.json().catch(() => ({}));
  if (!resp.ok) throw new Error(data.message || resp.statusText);
  return data;
}

let toastTimer;
export function toast(msg) {
  const el = $("toast");
  el.textContent = msg;
  el.classList.add("show");
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => el.classList.remove("show"), 3200);
}
