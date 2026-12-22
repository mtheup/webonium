// webonium-daemon: the system service behind the Webonium API.
package main

import (
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"weboniumos/internal/api"
	"weboniumos/internal/appw"
	"weboniumos/internal/paths"
	"weboniumos/internal/runtime"
	"weboniumos/internal/system"
)

var version = "0.2.0-dev"

func main() {
	apiAddr := flag.String("api", "127.0.0.1:7071", "address of the system API and shell")
	appsAddr := flag.String("apps", "127.0.0.1:7070", "address that serves installed apps")
	root := flag.String("data", appw.DefaultRoot(), "where apps and data are stored")
	shellDir := flag.String("shell", "/usr/share/webonium/shell", "static files of the shell UI")
	sdk := flag.String("sdk", "/usr/share/webonium/sdk/webonium-sdk.js", "SDK file served to apps")
	lang := flag.String("lang", detectLang(), "default language (pt-BR or en)")
	flag.Parse()

	for _, a := range []string{*apiAddr, *appsAddr} {
		if h, _, _ := net.SplitHostPort(a); h != "127.0.0.1" && h != "localhost" && h != "::1" {
			log.Fatalf("refusing to listen on %s: the Webonium API only listens on the local machine", a)
		}
	}

	store := appw.NewStore(*root, appw.DefaultDesktopDir())
	auth := runtime.NewAuth()
	_, apiPort, _ := net.SplitHostPort(*apiAddr)
	origin := "http://127.0.0.1:" + apiPort

	srv := &api.Server{
		Store: store, Auth: auth, Events: api.NewBroker(), Sys: system.New(), APIOrigin: origin,
		AppsAddr: *appsAddr, ShellDir: *shellDir, Version: version, Language: *lang,
		AllowedHosts: []string{"127.0.0.1:" + apiPort, "localhost:" + apiPort},
	}
	apps := &runtime.AppServer{Store: store, Auth: auth, APIOrigin: origin, SDKFile: *sdk, Language: *lang}

	// The CLI proves who it is with a token in a file only this user can read.
	dir := paths.RuntimeDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		log.Fatal(err)
	}
	tokenFile := filepath.Join(dir, "cli.token")
	if err := os.WriteFile(tokenFile, []byte(auth.Issue("cli")), 0o600); err != nil {
		log.Fatal(err)
	}
	defer os.Remove(tokenFile)

	go func() { log.Fatal(http.ListenAndServe(*appsAddr, apps)) }()
	log.Printf("webonium-daemon %s: API on %s, apps on %s, data in %s", version, origin, *appsAddr, *root)
	log.Fatal(http.ListenAndServe(*apiAddr, srv.Handler()))
}

func detectLang() string {
	l := os.Getenv("LANG")
	if l == "" || strings.HasPrefix(l, "C") {
		return "en"
	}
	l = strings.SplitN(l, ".", 2)[0]
	return strings.ReplaceAll(l, "_", "-")
}
