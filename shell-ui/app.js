// WeboniumOS shell: the launcher and the dialogs for installing and removing apps.
const cfg = window.__WEBONIUM__;
const $ = (id) => document.getElementById(id);

const T = {
  en: {
    apps: "Apps", search: "Search apps", install: "Install app", installTitle: "Install an app",
    url: "Address of the .appw file", sha: "SHA-256 (verifies the download)", cancel: "Cancel", download: "Download",
    emptyTitle: "No apps yet. Install one from the internet, or from a file with: webonium app install file.appw",
    noMatch: "No app matches your search.", count: (n) => (n === 1 ? "1 app installed" : n + " apps installed"),
    approveInstall: (n) => "Install " + n + "?", approveUpdate: (n) => "Update " + n + "?",
    willAllow: "This app will be able to:", noPerms: "Nothing beyond running in its own window.",
    from: "From", by: "by", deny: "Don't install", ok: "Install", okUpdate: "Update",
    removeTitle: (n) => "Remove " + n + "?", removeText: "The app and its saved data will be deleted from this device.",
    remove: "Remove", removed: (n) => n + " removed", installed: (n) => n + " installed",
    denied: "Install cancelled", openFail: "Could not open the app: ", removeAria: (n) => "Remove " + n,
    perm: {
      storage: "Keep its own data on this device", notifications: "Show notifications",
      "files.read": "Read files you choose", "files.write": "Save files you choose",
      network: "Connect to the internet", "network.manage": "Change Wi-Fi and network settings",
      audio: "Change volume and audio devices", display: "Change brightness and display settings",
      power: "Shut down, restart and suspend", bluetooth: "Manage Bluetooth devices",
      clipboard: "Read and write the clipboard", "apps.list": "See which apps are installed",
      "apps.manage": "Install, update, remove and launch apps without asking",
    },
  },
  "pt-BR": {
    apps: "Aplicativos", search: "Buscar aplicativos", install: "Instalar app", installTitle: "Instalar um aplicativo",
    url: "Endereço do arquivo .appw", sha: "SHA-256 (confere o download)", cancel: "Cancelar", download: "Baixar",
    emptyTitle: "Nenhum app ainda. Instale um pela internet, ou de um arquivo com: webonium app install arquivo.appw",
    noMatch: "Nenhum app corresponde à busca.", count: (n) => (n === 1 ? "1 app instalado" : n + " apps instalados"),
    approveInstall: (n) => "Instalar " + n + "?", approveUpdate: (n) => "Atualizar " + n + "?",
    willAllow: "Este app poderá:", noPerms: "Nada além de rodar na própria janela.",
    from: "De", by: "por", deny: "Não instalar", ok: "Instalar", okUpdate: "Atualizar",
    removeTitle: (n) => "Remover " + n + "?", removeText: "O app e os dados salvos dele serão apagados deste dispositivo.",
    remove: "Remover", removed: (n) => n + " removido", installed: (n) => n + " instalado",
    denied: "Instalação cancelada", openFail: "Não foi possível abrir o app: ", removeAria: (n) => "Remover " + n,
    perm: {
      storage: "Guardar os próprios dados neste dispositivo", notifications: "Mostrar notificações",
      "files.read": "Ler arquivos que você escolher", "files.write": "Salvar arquivos que você escolher",
      network: "Conectar-se à internet", "network.manage": "Alterar Wi-Fi e configurações de rede",
      audio: "Alterar volume e dispositivos de áudio", display: "Alterar brilho e configurações de tela",
      power: "Desligar, reiniciar e suspender", bluetooth: "Gerenciar dispositivos Bluetooth",
      clipboard: "Ler e escrever na área de transferência", "apps.list": "Ver quais apps estão instalados",
      "apps.manage": "Instalar, atualizar, remover e abrir apps sem perguntar",
    },
  },
};
const lang = (cfg.language || navigator.language || "en").toLowerCase().startsWith("pt") ? "pt-BR" : "en";
const t = T[lang];
document.documentElement.lang = lang;

const pick = (loc) => {
  if (!loc) return "";
  if (loc[lang]) return loc[lang];
  const base = lang.split("-")[0];
  const k = Object.keys(loc).find((x) => x.toLowerCase().startsWith(base));
  return loc[k] || loc.en || Object.values(loc)[0] || "";
};

async function api(method, path, body) {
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
function toast(msg) {
  const el = $("toast");
  el.textContent = msg;
  el.classList.add("show");
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => el.classList.remove("show"), 3200);
}

/* ---------- launcher ---------- */
let apps = [];
const ACCENTS = ["#0b7a82", "#3f6fb5", "#7a5aa6", "#b5651d", "#4d8a3c", "#a3485a"];
const symbol = (name) => {
  const w = name.trim();
  return w ? w[0].toUpperCase() + (w.length > 1 ? w[1].toLowerCase() : "") : "?";
};
const accent = (id) => ACCENTS[[...id].reduce((a, c) => a + c.charCodeAt(0), 0) % ACCENTS.length];

function render() {
  const q = $("search").value.trim().toLowerCase();
  const shown = apps.filter((a) => !q || pick(a.name).toLowerCase().includes(q));
  const grid = $("grid");
  grid.replaceChildren();
  for (const a of shown) {
    const name = pick(a.name);
    const tile = document.createElement("div");
    tile.className = "tile";
    tile.setAttribute("role", "listitem");
    tile.style.setProperty("--accent", accent(a.id));

    const open = document.createElement("button");
    open.type = "button";
    open.className = "tile-open";
    open.style.cssText = "all:unset;position:absolute;inset:0;cursor:pointer;";
    open.setAttribute("aria-label", name);
    open.addEventListener("click", () => launch(a));

    const num = document.createElement("span");
    num.className = "num";
    num.textContent = a.seq;
    let mark;
    if (a.iconUrl) {
      mark = document.createElement("img");
      mark.src = a.iconUrl;
      mark.alt = "";
    } else {
      mark = document.createElement("span");
      mark.className = "sym";
      mark.textContent = symbol(name);
    }
    const nm = document.createElement("span");
    nm.className = "nm";
    nm.textContent = name;

    const rm = document.createElement("button");
    rm.type = "button";
    rm.className = "rm";
    rm.textContent = "\u2715";
    rm.setAttribute("aria-label", t.removeAria(name));
    rm.style.zIndex = 1;
    rm.addEventListener("click", () => askRemove(a));

    tile.append(open, num, mark, nm, rm);
    grid.append(tile);
  }
  const empty = $("empty");
  empty.hidden = shown.length > 0;
  empty.textContent = apps.length ? t.noMatch : t.emptyTitle;
  $("count").textContent = t.count(apps.length);
}

async function refresh() {
  apps = await api("GET", "/v1/apps");
  render();
}

async function launch(a) {
  try { await api("POST", "/v1/apps/" + encodeURIComponent(a.id) + "/launch"); }
  catch (e) { toast(t.openFail + e.message); }
}

/* ---------- install ---------- */
const dlgInstall = $("dlg-install");
$("open-install").addEventListener("click", () => {
  $("install-error").hidden = true;
  $("form-install").reset();
  dlgInstall.showModal();
  $("in-url").focus();
});
$("cancel-install").addEventListener("click", () => dlgInstall.close());
$("form-install").addEventListener("submit", async (ev) => {
  ev.preventDefault();
  const btn = $("go-install");
  btn.disabled = true;
  try {
    const sha = $("in-sha").value.trim();
    await api("POST", "/v1/installs", { url: $("in-url").value.trim(), ...(sha ? { sha256: sha } : {}) });
    dlgInstall.close(); // the approval dialog opens from the install.requested event
  } catch (e) {
    $("install-error").textContent = e.message;
    $("install-error").hidden = false;
  } finally { btn.disabled = false; }
});

// One dialog handles every install request, whoever asked for it.
const queue = [];
const dlgApprove = $("dlg-approve");
function showNextRequest() {
  if (dlgApprove.open || !queue.length) return;
  const req = queue[0];
  const name = pick(req.app.name);
  $("ap-title").textContent = (req.update ? t.approveUpdate : t.approveInstall)(name);
  $("ap-meta").textContent = req.app.version + (req.app.publisher ? " \u00b7 " + t.by + " " + req.app.publisher : "");
  $("ap-desc").textContent = pick(req.app.description);
  $("ap-perm-title").textContent = t.willAllow;
  const ul = $("ap-perms");
  ul.replaceChildren();
  const perms = req.app.permissions.length ? req.app.permissions.map((p) => t.perm[p] || p) : [t.noPerms];
  for (const p of perms) { const li = document.createElement("li"); li.textContent = p; ul.append(li); }
  $("ap-source").textContent = t.from + " " + req.source;
  $("ap-deny").textContent = t.deny;
  $("ap-ok").textContent = req.update ? t.okUpdate : t.ok;
  dlgApprove.showModal();
}
async function decide(approve) {
  const req = queue.shift();
  dlgApprove.close();
  try {
    await api("POST", "/v1/installs/" + req.id + (approve ? "/approve" : "/deny"));
    toast(approve ? t.installed(pick(req.app.name)) : t.denied);
  } catch (e) { toast(e.message); }
  showNextRequest();
}
$("ap-ok").addEventListener("click", () => decide(true));
$("ap-deny").addEventListener("click", () => decide(false));
dlgApprove.addEventListener("cancel", (e) => { e.preventDefault(); decide(false); });

/* ---------- remove ---------- */
const dlgRemove = $("dlg-remove");
let removing = null;
function askRemove(a) {
  removing = a;
  $("rm-title").textContent = t.removeTitle(pick(a.name));
  $("rm-text").textContent = t.removeText;
  dlgRemove.showModal();
}
$("rm-cancel").addEventListener("click", () => dlgRemove.close());
$("rm-ok").addEventListener("click", async () => {
  const a = removing;
  dlgRemove.close();
  try { await api("DELETE", "/v1/apps/" + encodeURIComponent(a.id)); toast(t.removed(pick(a.name))); }
  catch (e) { toast(e.message); }
});

/* ---------- static text, clock, events ---------- */
$("t-title").textContent = t.apps;
$("search").placeholder = t.search;
$("search").setAttribute("aria-label", t.search);
$("search").addEventListener("input", render);
$("open-install").textContent = t.install;
$("t-install-title").textContent = t.installTitle;
$("t-url").textContent = t.url;
$("t-sha").textContent = t.sha;
$("cancel-install").textContent = t.cancel;
$("go-install").textContent = t.download;
$("rm-cancel").textContent = t.cancel;
$("rm-ok").textContent = t.remove;

const tick = () => { $("clock").textContent = new Date().toLocaleTimeString(lang, { hour: "2-digit", minute: "2-digit" }); };
tick();
setInterval(tick, 15000);

function listen() {
  const es = new EventSource("/v1/events?token=" + encodeURIComponent(cfg.token));
  es.addEventListener("apps.changed", () => refresh().catch(() => {}));
  es.addEventListener("install.requested", (ev) => { queue.push(JSON.parse(ev.data)); showNextRequest(); });
}

(async () => {
  await refresh().catch((e) => toast(e.message));
  const pending = await api("GET", "/v1/installs").catch(() => []);
  queue.push(...pending);
  showNextRequest();
  listen();
})();
