# Start the WeboniumOS graphical session when the "webonium" user logs in on tty1.
# Set WEBONIUM_NO_SESSION=1 (or log in on another console) to get a plain shell.
if [ "$(id -un)" = "webonium" ] && [ "$(tty 2>/dev/null)" = "/dev/tty1" ] \
   && [ -z "$WAYLAND_DISPLAY" ] && [ -z "$WEBONIUM_NO_SESSION" ]; then
  exec labwc
fi
