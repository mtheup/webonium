import webonium from "/__webonium/sdk.js";

const pt = webonium.language.toLowerCase().startsWith("pt");
document.getElementById("hello").textContent = pt ? "Olá, mundo!" : "Hello, world!";

const info = await webonium.system.info();
document.getElementById("info").textContent =
  (pt ? "Rodando em " : "Running on ") + info.name + " " + info.version + " (" + webonium.appId + ")";
