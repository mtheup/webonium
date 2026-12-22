/*
 * Webonium SDK — talk to WeboniumOS from an app (.appw) or from the shell.
 * License: MIT. (The rest of WeboniumOS is GPL-3.0; apps that import this
 * SDK can use any license.)
 *
 * Inside an app, load the config first:
 *   <script src="/__webonium/config.js"></script>
 *   <script type="module"> import webonium from "/__webonium/sdk.js"; </script>
 */

export type Localized = Record<string, string>;

export interface SystemInfo {
  name: string;
  version: string;
  apiVersion: number;
  hostname: string;
  language: string;
}

export interface AppInfo {
  id: string;
  version: string;
  name: Localized;
  permissions: string[];
  source?: string;
  sha256: string;
  signed: boolean;
  installedAt: string;
  /** Install order: the "atomic number" shown in the launcher. */
  seq: number;
  url: string;
  iconUrl?: string;
}

export interface InstallSource {
  /** https:// address of the .appw (plain http only for localhost). */
  url: string;
  /** Optional SHA-256 of the file; the install fails if it does not match. */
  sha256?: string;
}

export type InstallStatus = "pending" | "installed" | "denied" | "failed";

export interface InstallRequest {
  id: string;
  status: InstallStatus;
  error?: string;
  requestedBy: string;
  source: string;
  update: boolean;
  created: string;
  app: {
    id: string;
    name: Localized;
    description?: Localized;
    version: string;
    publisher?: string;
    permissions: string[];
  };
}

export class WeboniumError extends Error {
  constructor(public code: string, message: string, public status: number) {
    super(message);
    this.name = "WeboniumError";
  }
}

interface Config {
  appId?: string;
  api: string;
  token: string;
  permissions?: string[];
  apiVersion: number;
  language?: string;
}

function config(): Config {
  const c = (globalThis as any).__WEBONIUM__ as Config | undefined;
  if (!c) {
    throw new WeboniumError(
      "not_in_webonium",
      'Webonium config not found. Add <script src="/__webonium/config.js"></script> before your app script.',
      0,
    );
  }
  return c;
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const c = config();
  let resp: Response;
  try {
    resp = await fetch(c.api + path, {
      method,
      headers: {
        Authorization: "Bearer " + c.token,
        ...(body !== undefined ? { "Content-Type": "application/json" } : {}),
      },
      body: body !== undefined ? JSON.stringify(body) : undefined,
    });
  } catch {
    throw new WeboniumError("unreachable", "Cannot reach the Webonium system service.", 0);
  }
  if (resp.status === 204) return undefined as T;
  const data = await resp.json().catch(() => ({}));
  if (!resp.ok) {
    throw new WeboniumError(data.error ?? "error", data.message ?? resp.statusText, resp.status);
  }
  return data as T;
}

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

const apps = {
  /** Installed apps, in install order. Needs "apps.list". */
  list: () => request<AppInfo[]>("GET", "/v1/apps"),

  get: (id: string) => request<AppInfo>("GET", "/v1/apps/" + encodeURIComponent(id)),

  /**
   * Ask the user to install an app from the internet, like a store or a
   * "Get this app" button on a web page. The package is downloaded and
   * checked, the user sees its name and permissions and decides, and the
   * promise resolves with the final request (status "installed" or "denied").
   * No permission needed: the user's approval is the permission.
   */
  async requestInstall(
    source: InstallSource,
    opts: { onPending?: (req: InstallRequest) => void; timeoutMs?: number } = {},
  ): Promise<InstallRequest> {
    let req = await request<InstallRequest>("POST", "/v1/installs", source);
    opts.onPending?.(req);
    const deadline = Date.now() + (opts.timeoutMs ?? 10 * 60_000);
    while (req.status === "pending") {
      if (Date.now() > deadline) throw new WeboniumError("timeout", "The user did not answer in time.", 0);
      await sleep(700);
      req = await request<InstallRequest>("GET", "/v1/installs/" + req.id);
    }
    if (req.status === "failed") throw new WeboniumError("install_failed", req.error ?? "Install failed", 0);
    return req;
  },

  /** Install without asking the user. Needs "apps.manage" (for trusted apps such as a store). */
  install: (source: InstallSource) => request<AppInfo>("POST", "/v1/apps/install", source),

  /** Update an installed app from a newer .appw. Needs "apps.manage". */
  update: (id: string, source: InstallSource) =>
    request<AppInfo>("POST", "/v1/apps/" + encodeURIComponent(id) + "/update", source),

  /** Uninstall. Needs "apps.manage". By default the app's data is deleted too. */
  uninstall: (id: string, opts: { keepData?: boolean } = {}) =>
    request<void>("DELETE", "/v1/apps/" + encodeURIComponent(id) + (opts.keepData ? "?keepData=1" : "")),

  /** Open an installed app in its own window. Needs "apps.manage". */
  launch: (id: string) => request<{ status: string }>("POST", "/v1/apps/" + encodeURIComponent(id) + "/launch"),

  /** Be told when apps are installed, updated or removed. Returns a function that stops listening. */
  onChange(cb: (e: { id: string; change: "installed" | "removed" }) => void): () => void {
    const c = config();
    const es = new EventSource(c.api + "/v1/events?token=" + encodeURIComponent(c.token));
    es.addEventListener("apps.changed", (ev) => cb(JSON.parse((ev as MessageEvent).data)));
    return () => es.close();
  },
};

export interface Audio { /** 0 to 1 */ volume: number; muted: boolean }
export interface Display { available: boolean; /** percent, 1 to 100 */ brightness: number }
export interface Battery { present: boolean; percent: number; status: string; charging: boolean }
export interface NetworkState { online: boolean; type?: "wifi" | "ethernet" | string; connection?: string; wifiEnabled: boolean }
export interface WifiNetwork { ssid: string; /** 0 to 100 */ signal: number; security: string; secured: boolean; inUse: boolean }

const system = {
  info: () => request<SystemInfo>("GET", "/v1/system/info"),
};

/** Output volume. Needs "audio". */
const audio = {
  get: () => request<Audio>("GET", "/v1/audio"),
  /** Set volume (0 to 1) and/or mute. */
  set: (change: { volume?: number; muted?: boolean }) => request<Audio>("POST", "/v1/audio", change),
};

/** Screen brightness. Needs "display". `available` is false on machines without a backlight. */
const display = {
  get: () => request<Display>("GET", "/v1/display"),
  setBrightness: (percent: number) => request<Display>("POST", "/v1/display", { brightness: percent }),
};

/** Battery and shutdown. Needs "power". */
const power = {
  battery: async () => (await request<{ battery: Battery }>("GET", "/v1/power")).battery,
  shutdown: () => request<void>("POST", "/v1/power/poweroff"),
  restart: () => request<void>("POST", "/v1/power/reboot"),
  suspend: () => request<void>("POST", "/v1/power/suspend"),
};

/** Wi-Fi and connection state. Needs "network.manage". */
const network = {
  status: () => request<NetworkState>("GET", "/v1/network"),
  wifiList: () => request<WifiNetwork[]>("GET", "/v1/network/wifi"),
  /** Join a network. Leave the password out for open or already saved networks. */
  wifiConnect: (ssid: string, password?: string) =>
    request<{ status: string }>("POST", "/v1/network/wifi/connect", { ssid, password }),
  wifiSetEnabled: (enabled: boolean) => request<{ enabled: boolean }>("POST", "/v1/network/wifi/radio", { enabled }),
};

/** Show a notification to the user. Needs "notifications". */
const notifications = {
  send: (n: { title: string; body?: string }) => request<{ id: string }>("POST", "/v1/notifications", n),
};

const webonium = {
  apiVersion: 1,
  /** The app's id (undefined in the shell). */
  get appId() { return config().appId; },
  /** Permissions the app declared in its manifest. */
  get permissions() { return config().permissions ?? []; },
  /** UI language of the system, e.g. "pt-BR". */
  get language() { return config().language || navigator.language; },
  me: () => request<{ subject: string; permissions: string[] }>("GET", "/v1/me"),
  system,
  apps,
  audio,
  display,
  power,
  network,
  notifications,
};

export default webonium;
export { webonium };
