# Starts the WeboniumOS graphical session when the "webonium" user logs in on tty1.
# Skipped when: WEBONIUM_NO_SESSION is set, or the kernel command line has
# "webonium.nosession" (the fail-safe boot entry uses it to give you a text console).
if [ "$(id -un)" = "webonium" ] && [ "$(tty 2>/dev/null)" = "/dev/tty1" ] \
   && [ -z "$WAYLAND_DISPLAY" ] && [ -z "$WEBONIUM_NO_SESSION" ] \
   && ! grep -qw webonium.nosession /proc/cmdline 2>/dev/null; then
  # Software rendering works everywhere, including virtual machines.
  export WLR_RENDERER=pixman WLR_RENDERER_ALLOW_SOFTWARE=1 WLR_NO_HARDWARE_CURSORS=1
  # No "exec": if the session crashes you get a prompt and a log, not an endless restart loop.
  labwc > "$HOME/webonium-session.log" 2>&1
  echo
  echo "WeboniumOS: a sessao grafica terminou / the graphical session ended."
  echo "Log: ~/webonium-session.log  ~/webonium-shell.log   |   Tentar de novo / try again: labwc"
fi
