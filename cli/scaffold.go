package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func scaffold(dir string) error {
	if _, err := os.Stat(dir); err == nil {
		return fmt.Errorf("%s already exists", dir)
	}
	name := filepath.Base(dir)
	id := "com.example." + strings.ToLower(strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' {
			return r
		}
		return -1
	}, name))
	files := map[string]string{
		"manifest.json": `{
  "id": "` + id + `",
  "name": { "en": "` + name + `", "pt-BR": "` + name + `" },
  "version": "0.1.0",
  "entry": "index.html",
  "window": { "width": 800, "height": 560, "resizable": true },
  "permissions": ["notifications"],
  "minApiVersion": "1"
}
`,
		"index.html": `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>` + name + `</title>
  <script src="/__webonium/config.js"></script>
  <script type="module" src="app.js"></script>
</head>
<body>
  <h1>` + name + `</h1>
  <button id="hi">Say hello</button>
</body>
</html>
`,
		"app.js": `import webonium from "/__webonium/sdk.js";

document.getElementById("hi").addEventListener("click", () => {
  webonium.notifications.send({ title: "Hello", body: "Hello from WeboniumOS" });
});
`,
	}
	for n, c := range files {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, n), []byte(c), 0o644); err != nil {
			return err
		}
	}
	fmt.Printf("created %s\nnext: webonium app pack %s && webonium app install %s-0.1.0.appw\n", dir, dir, id)
	return nil
}
