#!/usr/bin/env python3
# EXPERIMENTAL / UNTESTED (M0 prototype): a GTK4 window that shows the web shell
# full screen. Needs: python3-gi gir1.2-gtk-4.0 gir1.2-webkit-6.0
# Later this becomes a layer-shell surface (gtk4-layer-shell) for the shelf.
import gi, os, sys
gi.require_version("Gtk", "4.0")
gi.require_version("WebKit", "6.0")
from gi.repository import Gtk, WebKit

URL = os.environ.get("WEBONIUM_SHELL_URL", "http://127.0.0.1:7071/shell/")

def on_activate(app):
    win = Gtk.ApplicationWindow(application=app, title="WeboniumOS")
    view = WebKit.WebView()
    view.load_uri(URL)
    win.set_child(view)
    win.fullscreen()
    win.present()

app = Gtk.Application(application_id="org.webonium.ShellHost")
app.connect("activate", on_activate)
sys.exit(app.run(sys.argv))
