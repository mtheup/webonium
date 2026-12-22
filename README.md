# WeboniumOS

**English** · [Português](#português)

A Debian-based Linux distribution whose interface is a web app, in the spirit of
ChromeOS. Apps are plain HTML/CSS/JS packaged as `.appw` files that you install,
update and remove like programs on Windows.

License: GPL-3.0 (the `sdk/` folder is MIT so apps can use any license).
Target: x86_64, English and Brazilian Portuguese.

## Status

Early development. What works today and is tested (`make test`):

- `.appw` format: pack, inspect, safe extract, install, update, uninstall
- Install from a file or an `https://` address, with optional SHA-256 check
- `webonium-daemon`: local API with per-app tokens and permissions
- Install prompt: any app can ask, the user approves in the shell
- Each app on its own origin with a strict CSP
- `webonium` CLI, JavaScript SDK, launcher UI with install/remove dialogs

Milestone M2 (written, partly tested): `.deb` packages (built and installed in
a test, smoke test passes), a live-build configuration and a GitHub Actions
workflow (`.github/workflows/iso.yml`) that builds the bootable ISO. The ISO
itself has **not been booted yet**; expect to fix things after the first test.
See [iso/README.md](iso/README.md).

Not done yet: installer (Calamares), the GTK shell host (an untested prototype
is in `shell-host/`), Wi-Fi / audio / power API modules, package signing, the
Settings and Files apps.

## Try it

```sh
make build sdk
./bin/webonium-daemon -shell shell-ui -sdk sdk/dist/webonium-sdk.js
# in another terminal
./bin/webonium app pack examples/hello
./bin/webonium app install org.webonium.hello-1.0.0.appw
./bin/webonium app list
```

Open <http://127.0.0.1:7071/> in Chromium to see the launcher. Launching an app
needs `chromium` installed.

Read [docs/appw.md](docs/appw.md) to build your own app.

## Layout

| Folder | What |
|---|---|
| `daemon/`, `internal/` | `webonium-daemon` (Go, standard library only) |
| `cli/` | the `webonium` command |
| `sdk/` | `webonium-sdk` (TypeScript to JS) |
| `shell-ui/` | the launcher |
| `shell-host/` | experimental GTK window for the shell |
| `examples/` | sample apps |
| `packaging/` | scripts that build the `.deb` packages and the smoke test |
| `iso/` | live-build configuration of the ISO |

---

## Português

Uma distribuição Linux baseada em Debian cuja interface é um app web, no estilo
do ChromeOS. Os apps são HTML/CSS/JS comuns empacotados em arquivos `.appw`, que
você instala, atualiza e remove como programas no Windows.

Licença: GPL-3.0 (a pasta `sdk/` é MIT, para que os apps usem qualquer licença).
Alvo: x86_64, inglês e português do Brasil.

### Estado

Em desenvolvimento inicial. Já funciona e tem teste (`make test`): formato
`.appw` (empacotar, inspecionar, extrair com segurança, instalar, atualizar,
remover), instalação por arquivo ou endereço `https://` com SHA-256 opcional,
daemon com API local e permissões por app, pedido de instalação aprovado pelo
usuário na shell, cada app em sua própria origem com CSP rígida, CLI `webonium`,
SDK JavaScript e launcher.

Marco M2 (escrito, testado em parte): pacotes `.deb` (gerados e instalados em
teste, o smoke test passa), configuração do live-build e workflow do GitHub
Actions (`.github/workflows/iso.yml`) que gera a ISO. **A ISO ainda não foi
iniciada (boot) em lugar nenhum**: espere ajustes depois do primeiro teste.
Veja [iso/README.md](iso/README.md).

Versão 0.2: módulos de sistema na API (Wi-Fi, volume, brilho, bateria e
energia, notificações) com permissões por app, e um painel de configurações
rápidas na shell. O painel ainda não foi testado em hardware real nem num
navegador de verdade.

Ainda não existe: instalador (Calamares), o host GTK da shell (há um protótipo
não testado), módulos de Wi-Fi, áudio e energia, assinatura de pacotes, apps de
Configurações e Arquivos.

### Testar

Use os comandos da seção "Try it" acima e abra <http://127.0.0.1:7071/> no
Chromium. A documentação do formato está em
[docs/appw.md](docs/appw.md).
