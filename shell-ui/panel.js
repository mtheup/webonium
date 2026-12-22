// Quick settings: sound, brightness, Wi-Fi, notifications and power.
import { cfg, $, lang, api, toast } from "./common.js";

const T = {
  en: {
    open: "Quick settings", vol: "Volume", mute: "Mute", unmute: "Unmute", bright: "Brightness",
    wifi: "Wi-Fi", wifiOn: "Turn on", wifiOff: "Turn off", scan: "Refresh", noWifi: "No Wi-Fi networks found.",
    wifiOff_msg: "Wi-Fi is off.", wired: "Wired connection", offline: "Not connected", connected: "Connected",
    connect: "Connect", connecting: "Connecting\u2026", cancel: "Cancel", pass: "Password",
    connectTo: (n) => "Connect to " + n, connectedTo: (n) => "Connected to " + n, wrongPass: "Could not connect. Check the password.",
    notes: "Notifications", clear: "Clear", noNotes: "No notifications.", dismiss: "Dismiss",
    suspend: "Sleep", reboot: "Restart", off: "Shut down",
    confirmTitle: { reboot: "Restart now?", poweroff: "Shut down now?" },
    confirmText: "Unsaved work in open apps may be lost.", yes: { reboot: "Restart", poweroff: "Shut down" },
    battery: (p, c) => p + "%" + (c ? " \u26a1" : ""), signal: "signal",
  },
  "pt-BR": {
    open: "Configura\u00e7\u00f5es r\u00e1pidas", vol: "Volume", mute: "Silenciar", unmute: "Ativar som", bright: "Brilho",
    wifi: "Wi-Fi", wifiOn: "Ligar", wifiOff: "Desligar", scan: "Atualizar", noWifi: "Nenhuma rede Wi-Fi encontrada.",
    wifiOff_msg: "O Wi-Fi est\u00e1 desligado.", wired: "Conex\u00e3o a cabo", offline: "Sem conex\u00e3o", connected: "Conectado",
    connect: "Conectar", connecting: "Conectando\u2026", cancel: "Cancelar", pass: "Senha",
    connectTo: (n) => "Conectar a " + n, connectedTo: (n) => "Conectado a " + n, wrongPass: "N\u00e3o foi poss\u00edvel conectar. Confira a senha.",
    notes: "Notifica\u00e7\u00f5es", clear: "Limpar", noNotes: "Nenhuma notifica\u00e7\u00e3o.", dismiss: "Dispensar",
    suspend: "Suspender", reboot: "Reiniciar", off: "Desligar",
    confirmTitle: { reboot: "Reiniciar agora?", poweroff: "Desligar agora?" },
    confirmText: "Trabalho n\u00e3o salvo nos apps abertos pode ser perdido.", yes: { reboot: "Reiniciar", poweroff: "Desligar" },
    battery: (p, c) => p + "%" + (c ? " \u26a1" : ""), signal: "sinal",
  },
};
const t = T[lang];

const panel = $("panel");
const toggle = $("panel-toggle");
let state = { audio: null, display: null, net: null };

/* ---------- text ---------- */
toggle.setAttribute("aria-label", t.open);
$("l-vol").textContent = t.vol;
$("l-bright").textContent = t.bright;
$("h-wifi").textContent = t.wifi;
$("wifi-scan").textContent = t.scan;
$("h-notes").textContent = t.notes;
$("notes-clear").textContent = t.clear;
$("pw-suspend").textContent = t.suspend;
$("pw-reboot").textContent = t.reboot;
$("pw-off").textContent = t.off;
$("wf-cancel").textContent = t.cancel;
$("wf-ok").textContent = t.connect;
$("wf-pass-l").textContent = t.pass;
$("pwd-text").textContent = t.confirmText;
$("pwd-cancel").textContent = t.cancel;

/* ---------- open / close ---------- */
function setOpen(open) {
  panel.hidden = !open;
  toggle.setAttribute("aria-expanded", String(open));
  if (open) loadAll();
}
toggle.addEventListener("click", () => setOpen(panel.hidden));
document.addEventListener("keydown", (e) => { if (e.key === "Escape" && !panel.hidden) { setOpen(false); toggle.focus(); } });
document.addEventListener("click", (e) => {
  if (!panel.hidden && !panel.contains(e.target) && !toggle.contains(e.target) && !e.target.closest("dialog")) setOpen(false);
});

/* ---------- status icons in the shelf ---------- */
async function refreshStatus() {
  const [net, aud, pow] = await Promise.all([
    api("GET", "/v1/network").catch(() => null),
    api("GET", "/v1/audio").catch(() => null),
    api("GET", "/v1/power").catch(() => null),
  ]);
  state.net = net;
  state.audio = aud;
  $("st-wifi").textContent = net ? (net.online ? (net.type === "wifi" ? "Wi-Fi \u00b7 " + net.connection : t.wired) : t.offline) : "";
  $("st-vol").textContent = aud ? (aud.muted ? "\u00d7" : Math.round(aud.volume * 100) + "%") : "";
  const b = pow && pow.battery;
  $("st-bat").textContent = b && b.present ? t.battery(b.percent, b.charging) : "";
}
refreshStatus();
setInterval(refreshStatus, 30000);

/* ---------- sound and brightness ---------- */
function showAudio(a) {
  state.audio = a;
  $("row-vol").hidden = !a;
  if (!a) return;
  $("vol").value = Math.round(a.volume * 100);
  $("vol").setAttribute("aria-valuetext", Math.round(a.volume * 100) + "%");
  $("mute").textContent = a.muted ? t.unmute : t.mute;
}
$("vol").addEventListener("change", async (e) => {
  try { showAudio(await api("POST", "/v1/audio", { volume: Number(e.target.value) / 100 })); refreshStatus(); }
  catch (err) { toast(err.message); }
});
$("mute").addEventListener("click", async () => {
  try { showAudio(await api("POST", "/v1/audio", { muted: !(state.audio && state.audio.muted) })); refreshStatus(); }
  catch (err) { toast(err.message); }
});
$("bright").addEventListener("change", async (e) => {
  try { await api("POST", "/v1/display", { brightness: Number(e.target.value) }); }
  catch (err) { toast(err.message); }
});

/* ---------- Wi-Fi ---------- */
const wifiList = $("wifi-list");
function renderWifi(list) {
  wifiList.replaceChildren();
  const n = state.net;
  $("wifi-toggle").textContent = n && n.wifiEnabled ? t.wifiOff : t.wifiOn;
  $("wifi-scan").hidden = !(n && n.wifiEnabled);
  $("wifi-msg").textContent = !n ? "" : !n.wifiEnabled ? t.wifiOff_msg : list.length ? "" : t.noWifi;
  for (const w of list) {
    const li = document.createElement("li");
    const btn = document.createElement("button");
    btn.type = "button";
    const name = document.createElement("span");
    name.textContent = w.ssid + (w.secured ? " \ud83d\udd12" : "");
    const info = document.createElement("span");
    info.className = "meta";
    info.textContent = w.inUse ? t.connected : w.signal + "% " + t.signal;
    btn.append(name, info);
    btn.addEventListener("click", () => (w.secured && !w.inUse ? askPassword(w) : connect(w, "")));
    li.append(btn);
    wifiList.append(li);
  }
}
async function loadWifi() {
  try {
    state.net = await api("GET", "/v1/network");
    renderWifi(state.net.wifiEnabled ? await api("GET", "/v1/network/wifi") : []);
  } catch (e) { $("wifi-msg").textContent = e.message; wifiList.replaceChildren(); }
}
$("wifi-scan").addEventListener("click", loadWifi);
$("wifi-toggle").addEventListener("click", async () => {
  try { await api("POST", "/v1/network/wifi/radio", { enabled: !(state.net && state.net.wifiEnabled) }); setTimeout(loadWifi, 1500); }
  catch (e) { toast(e.message); }
});

const dlgWifi = $("dlg-wifi");
let target = null;
function askPassword(w) {
  target = w;
  $("wf-title").textContent = t.connectTo(w.ssid);
  $("wf-pass").value = "";
  $("wf-error").hidden = true;
  dlgWifi.showModal();
  $("wf-pass").focus();
}
$("wf-cancel").addEventListener("click", () => dlgWifi.close());
$("form-wifi").addEventListener("submit", async (ev) => {
  ev.preventDefault();
  const pass = $("wf-pass").value;
  $("wf-ok").disabled = true;
  try { await connect(target, pass, true); dlgWifi.close(); }
  catch { $("wf-error").textContent = t.wrongPass; $("wf-error").hidden = false; }
  finally { $("wf-ok").disabled = false; $("wf-pass").value = ""; }
});
async function connect(w, password, rethrow) {
  toast(t.connecting);
  try {
    await api("POST", "/v1/network/wifi/connect", { ssid: w.ssid, ...(password ? { password } : {}) });
    toast(t.connectedTo(w.ssid));
    loadWifi();
    refreshStatus();
  } catch (e) {
    if (rethrow) throw e;
    toast(e.message);
  }
}

/* ---------- notifications ---------- */
const noteList = $("notes");
function renderNotes(items) {
  noteList.replaceChildren();
  $("notes-clear").hidden = items.length === 0;
  if (!items.length) {
    const li = document.createElement("li");
    li.className = "meta";
    li.textContent = t.noNotes;
    noteList.append(li);
    return;
  }
  for (const n of items) {
    const li = document.createElement("li");
    const txt = document.createElement("div");
    const b = document.createElement("b");
    b.textContent = n.title;
    txt.append(b);
    if (n.body) { const p = document.createElement("div"); p.className = "meta"; p.textContent = n.body; txt.append(p); }
    const x = document.createElement("button");
    x.type = "button";
    x.textContent = "\u2715";
    x.setAttribute("aria-label", t.dismiss);
    x.addEventListener("click", async () => { await api("DELETE", "/v1/notifications/" + n.id).catch(() => {}); loadNotes(); });
    li.append(txt, x);
    noteList.append(li);
  }
}
async function loadNotes() { renderNotes(await api("GET", "/v1/notifications").catch(() => [])); }
$("notes-clear").addEventListener("click", async () => { await api("DELETE", "/v1/notifications").catch(() => {}); loadNotes(); });
{
  const es = new EventSource("/v1/events?token=" + encodeURIComponent(cfg.token));
  es.addEventListener("notification", (ev) => {
    const n = JSON.parse(ev.data);
    toast(n.title + (n.body ? " \u2014 " + n.body : ""));
    if (!panel.hidden) loadNotes();
  });
}

/* ---------- power ---------- */
const dlgPower = $("dlg-power");
let pending = null;
function confirmPower(action) {
  pending = action;
  $("pwd-title").textContent = t.confirmTitle[action];
  $("pwd-ok").textContent = t.yes[action];
  dlgPower.showModal();
}
$("pw-reboot").addEventListener("click", () => confirmPower("reboot"));
$("pw-off").addEventListener("click", () => confirmPower("poweroff"));
$("pw-suspend").addEventListener("click", async () => {
  setOpen(false);
  try { await api("POST", "/v1/power/suspend"); } catch (e) { toast(e.message); }
});
$("pwd-cancel").addEventListener("click", () => dlgPower.close());
$("pwd-ok").addEventListener("click", async () => {
  dlgPower.close();
  try { await api("POST", "/v1/power/" + pending); } catch (e) { toast(e.message); }
});

/* ---------- load everything when the panel opens ---------- */
async function loadAll() {
  api("GET", "/v1/audio").then(showAudio).catch(() => showAudio(null));
  api("GET", "/v1/display").then((d) => { $("row-bright").hidden = !d.available; if (d.available) $("bright").value = d.brightness; })
    .catch(() => { $("row-bright").hidden = true; });
  loadWifi();
  loadNotes();
}
