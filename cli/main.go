// webonium: command line tool to create, package and manage .appw apps.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"weboniumos/internal/appw"
	"weboniumos/internal/paths"
)

const usage = `webonium app <command>

  new <dir>               create a starter app
  pack <dir> [-o file]    build <id>-<version>.appw from a folder
  info <file.appw|id>     show what an app is and what it may do
  install <file|url>      install an app (use --sha256 to verify a download)
  list                    list installed apps
  update <id> <file|url>  update an installed app
  remove <id>             uninstall an app (--keep-data keeps its data)
  launch <id>             open an app (needs webonium-daemon running)
`

func die(err error) {
	fmt.Fprintln(os.Stderr, "webonium:", err)
	os.Exit(1)
}

func main() {
	if len(os.Args) < 3 || os.Args[1] != "app" {
		fmt.Print(usage)
		os.Exit(2)
	}
	cmd, args := os.Args[2], os.Args[3:]
	store := appw.NewStore(appw.DefaultRoot(), appw.DefaultDesktopDir())
	lang := strings.SplitN(os.Getenv("LANG"), ".", 2)[0]
	lang = strings.ReplaceAll(lang, "_", "-")

	switch cmd {
	case "new":
		fs := flag.NewFlagSet("new", flag.ExitOnError)
		fs.Parse(args)
		if fs.NArg() != 1 {
			die(fmt.Errorf("usage: webonium app new <dir>"))
		}
		die2(scaffold(fs.Arg(0)))
	case "pack":
		fs := flag.NewFlagSet("pack", flag.ExitOnError)
		out := fs.String("o", "", "output file")
		dir := ""
		if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
			dir, args = args[0], args[1:]
		}
		fs.Parse(args)
		if dir == "" {
			dir = fs.Arg(0)
		}
		if dir == "" {
			die(fmt.Errorf("usage: webonium app pack <dir> [-o file]"))
		}
		tmp := filepath.Join(os.TempDir(), "webonium-pack.appw")
		m, err := appw.Pack(dir, tmp)
		if err != nil {
			die(err)
		}
		if *out == "" {
			*out = m.ID + "-" + m.Version + ".appw"
		}
		if err := os.Rename(tmp, *out); err != nil {
			data, _ := os.ReadFile(tmp)
			if err := os.WriteFile(*out, data, 0o644); err != nil {
				die(err)
			}
			os.Remove(tmp)
		}
		fmt.Printf("created %s (%s %s)\n", *out, m.Name.Get(lang), m.Version)
	case "info":
		if len(args) != 1 {
			die(fmt.Errorf("usage: webonium app info <file.appw|id>"))
		}
		var m *appw.Manifest
		var err error
		if _, statErr := os.Stat(args[0]); statErr == nil {
			m, err = appw.Inspect(args[0])
		} else {
			m, err = store.Manifest(args[0])
		}
		if err != nil {
			die(err)
		}
		fmt.Printf("%s  %s\n%s\n", m.Name.Get(lang), m.Version, m.ID)
		if d := m.Description.Get(lang); d != "" {
			fmt.Println(d)
		}
		fmt.Println("Permissions:")
		if len(m.Permissions) == 0 {
			fmt.Println("  none")
		}
		for _, p := range m.Permissions {
			fmt.Printf("  %-15s %s\n", p, appw.Permissions[p])
		}
	case "install", "update":
		fs := flag.NewFlagSet(cmd, flag.ExitOnError)
		sha := fs.String("sha256", "", "expected SHA-256 of the download")
		id := ""
		if cmd == "update" && len(args) > 0 {
			id, args = args[0], args[1:]
		}
		fs.Parse(args)
		if fs.NArg() != 1 || (cmd == "update" && id == "") {
			die(fmt.Errorf("see: webonium app"))
		}
		rec, err := install(store, fs.Arg(0), *sha, id)
		if err != nil {
			die(err)
		}
		fmt.Printf("installed %s %s\n", rec.Name.Get(lang), rec.Version)
	case "list":
		recs, err := store.List()
		if err != nil {
			die(err)
		}
		for _, r := range recs {
			fmt.Printf("%3d  %-34s %-10s %s\n", r.Seq, r.ID, r.Version, r.Name.Get(lang))
		}
	case "remove":
		fs := flag.NewFlagSet("remove", flag.ExitOnError)
		keep := fs.Bool("keep-data", false, "keep the app's data")
		if len(args) == 0 {
			die(fmt.Errorf("usage: webonium app remove <id> [--keep-data]"))
		}
		id := args[0]
		fs.Parse(args[1:])
		if err := store.Uninstall(id, *keep); err != nil {
			die(err)
		}
		fmt.Println("removed", id)
	case "launch":
		if len(args) != 1 {
			die(fmt.Errorf("usage: webonium app launch <id>"))
		}
		if _, err := callAPI("POST", "/v1/apps/"+args[0]+"/launch", nil); err != nil {
			die(err)
		}
	default:
		fmt.Print(usage)
		os.Exit(2)
	}
}

func die2(err error) {
	if err != nil {
		die(err)
	}
}

func isURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != ""
}

// install uses the running daemon when there is one (so the launcher updates
// live) and falls back to installing directly into the user's data folder.
func install(store *appw.Store, src, sha, updateID string) (*appw.Record, error) {
	body := map[string]string{}
	if isURL(src) {
		body["url"] = src
	} else {
		abs, err := filepath.Abs(src)
		if err != nil {
			return nil, err
		}
		body["path"] = abs
	}
	if sha != "" {
		body["sha256"] = sha
	}
	path := "/v1/apps/install"
	if updateID != "" {
		path = "/v1/apps/" + updateID + "/update"
	}
	if out, err := callAPI("POST", path, body); err == nil {
		var rec appw.Record
		if json.Unmarshal(out, &rec) == nil && rec.ID != "" {
			return &rec, nil
		}
	} else if !isOffline(err) {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	if isURL(src) {
		return store.InstallURL(ctx, src, sha)
	}
	return store.InstallFile(src, src, sha)
}

type offlineErr struct{ error }

func isOffline(err error) bool { _, ok := err.(offlineErr); return ok }

func callAPI(method, path string, body any) ([]byte, error) {
	tok, err := os.ReadFile(filepath.Join(paths.RuntimeDir(), "cli.token"))
	if err != nil {
		return nil, offlineErr{fmt.Errorf("webonium-daemon is not running")}
	}
	base := os.Getenv("WEBONIUM_API")
	if base == "" {
		base = "http://127.0.0.1:7071"
	}
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, base+path, rd)
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(tok)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 11 * time.Minute}).Do(req)
	if err != nil {
		return nil, offlineErr{fmt.Errorf("webonium-daemon is not running")}
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		var e struct {
			Message string `json:"message"`
		}
		json.Unmarshal(data, &e)
		if e.Message == "" {
			e.Message = resp.Status
		}
		return nil, fmt.Errorf("%s", e.Message)
	}
	return data, nil
}
