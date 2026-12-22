# The .appw format / O formato .appw

## English

A `.appw` is a ZIP file with its own extension. It holds a web app (HTML, CSS,
JavaScript) that WeboniumOS installs and runs in its own window.

```
my-app.appw
├── manifest.json     required
├── index.html        the entry point (set by "entry")
├── icon.svg|png      optional
└── ...               your css, js, images, locales
```

### manifest.json

| Field | Required | Meaning |
|---|---|---|
| `id` | yes | Reverse-DNS, lowercase: `com.example.notes` |
| `name` | yes | Text or `{ "en": "Notes", "pt-BR": "Notas" }` |
| `version` | yes | `MAJOR.MINOR.PATCH` |
| `entry` | no | Start page, default `index.html` |
| `icon` | no | Path of the icon inside the package |
| `description`, `publisher` | no | Shown when the user is asked to install |
| `window` | no | `{ "width": 900, "height": 600, "resizable": true }` |
| `permissions` | no | See below. Default: none |
| `minApiVersion` | no | Lowest Webonium API version the app needs (now `1`) |

### Permissions

`storage`, `notifications`, `files.read`, `files.write`, `network`,
`network.manage`, `audio`, `display`, `power`, `bluetooth`, `clipboard`,
`apps.list`, `apps.manage`.

Every permission is enforced by the daemon (version 0.2). Without the permission
the API answers `403`.

| Permission | What the app can do | SDK |
|---|---|---|
| `network` | its page can reach the internet | (browser `fetch`) |
| `network.manage` | see and change Wi-Fi | `webonium.network.*` |
| `audio` | read and set volume, mute | `webonium.audio.*` |
| `display` | read and set brightness | `webonium.display.*` |
| `power` | battery level; shut down, restart, sleep | `webonium.power.*` |
| `notifications` | show a notification | `webonium.notifications.send()` |
| `apps.list`, `apps.manage` | see / install, update, remove, launch apps | `webonium.apps.*` |

Not implemented yet: `storage` (an app already has its own private browser
storage), `files.read`, `files.write`, `bluetooth`, `clipboard`.

### Installing, like on Windows

| Way | How |
|---|---|
| From a file | `webonium app install my-app.appw` |
| From the internet | `webonium app install https://example.com/my-app.appw --sha256 <hash>` |
| From the shell | **Install app** button, paste the address |
| From inside an app | `webonium.apps.requestInstall({ url })`: the user sees the name and permissions and decides |
| Update | `webonium app update <id> <file or url>` (older versions are refused) |
| Remove | `webonium app remove <id>` (`--keep-data` keeps the app's data) |

Installed apps get a launcher entry (`.desktop` file) and appear in the shell.
Downloads must use `https://` (plain `http://` only for localhost), are limited
to 256 MiB, and archives with unsafe paths or symlinks are rejected.

### How an app runs

Each app is served at `http://<app-id>.apps.localhost:7070/`, so apps have
separate storage and cannot read each other. The page gets a strict
Content-Security-Policy. To talk to the system, import the SDK:

```html
<script src="/__webonium/config.js"></script>
<script type="module">
  import webonium from "/__webonium/sdk.js";
  console.log(await webonium.system.info());
</script>
```

The daemon identifies the app by its token and answers `403` for anything
outside the permissions in its manifest.

### Not yet done

Package signing (Ed25519) is planned: today every install is recorded as
`signed: false`. Do not install `.appw` files you do not trust.

## Português (Brasil)

Um `.appw` é um arquivo ZIP com extensão própria. Ele contém um app web (HTML,
CSS, JavaScript) que o WeboniumOS instala e executa em janela própria.

A estrutura, os campos do `manifest.json` e as permissões são os mesmos da
seção em inglês acima. O que muda é só o jeito de usar:

| Ação | Como |
|---|---|
| Instalar de um arquivo | `webonium app install meu-app.appw` |
| Instalar da internet | `webonium app install https://exemplo.com/meu-app.appw --sha256 <hash>` |
| Pela shell | botão **Instalar app**, cole o endereço |
| De dentro de um app | `webonium.apps.requestInstall({ url })`: o usuário vê o nome e as permissões e decide |
| Atualizar | `webonium app update <id> <arquivo ou url>` (versões mais antigas são recusadas) |
| Remover | `webonium app remove <id>` (`--keep-data` mantém os dados do app) |

Na versão 0.2 o daemon aplica as permissões `network`, `network.manage`,
`audio`, `display`, `power`, `notifications`, `apps.list` e `apps.manage`
(sem a permissão a API responde `403`). Ainda não existem `files.read`,
`files.write`, `bluetooth` e `clipboard`. **A assinatura de pacotes ainda não
existe**: todo app é registrado como `signed: false`, então só instale `.appw`
de fontes em que você confia.
