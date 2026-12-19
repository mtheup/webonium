import webonium from "/__webonium/sdk.js";

const pt = webonium.language.toLowerCase().startsWith("pt");
const L = pt
  ? { h: "Obter apps", lbl: "Endereço do arquivo .appw", go: "Instalar", h2: "Instalados", wait: "Aguardando sua resposta na tela de instalação…",
      ok: (n) => n + " instalado.", no: "Instalação cancelada." }
  : { h: "Get apps", lbl: "Address of the .appw file", go: "Install", h2: "Installed", wait: "Waiting for your answer in the install prompt…",
      ok: (n) => n + " installed.", no: "Install cancelled." };
const $ = (id) => document.getElementById(id);
$("h").textContent = L.h; $("lbl").textContent = L.lbl; $("go").textContent = L.go; $("h2").textContent = L.h2;

async function refresh() {
  const list = $("list");
  list.replaceChildren();
  for (const a of await webonium.apps.list()) {
    const li = document.createElement("li");
    li.textContent = (a.name[webonium.language] || a.name.en || Object.values(a.name)[0]) + " " + a.version;
    list.append(li);
  }
}

$("go").addEventListener("click", async () => {
  const url = $("url").value.trim();
  if (!url) return;
  $("go").disabled = true;
  $("status").textContent = L.wait;
  try {
    // The shell asks the user to approve; this app needs no install permission.
    const r = await webonium.apps.requestInstall({ url });
    $("status").textContent = r.status === "installed" ? L.ok(r.app.name.en || r.app.id) : L.no;
  } catch (e) {
    $("status").textContent = e.message;
  } finally { $("go").disabled = false; }
});

webonium.apps.onChange(refresh);
refresh();
