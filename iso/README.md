# ISO

`auto/config` and `config/` are a [live-build](https://live-team.pages.debian.net/live-manual/)
tree for WeboniumOS (Debian 13 "trixie", amd64, live image only).
The GitHub Actions workflow `.github/workflows/iso.yml` builds the `.deb`
packages, copies them into `config/packages.chroot/`, and runs `lb build` inside
a Debian trixie container. The result is an artifact named `weboniumos-iso`.

## Boot flow

1. The live image creates the user `webonium` (boot option `username=webonium`)
   with language pt-BR, Brazilian keyboard and time zone America/Sao_Paulo.
2. `getty@tty1` logs that user in automatically (`autologin.conf`).
3. `/etc/profile.d/webonium-session.sh` (package `webonium-session`) starts `labwc`.
4. `labwc` runs `/etc/xdg/labwc/autostart`, which waits for `webonium-daemon`
   (a systemd user service) and opens the shell in Chromium, full screen.

To use English instead, edit the boot line (press `e` in the GRUB menu) and
change `locales=pt_BR.UTF-8` to `locales=en_US.UTF-8`.

## Trying the ISO in a virtual machine

```sh
qemu-system-x86_64 -m 4G -smp 2 -enable-kvm -cdrom weboniumos-amd64.hybrid.iso \
  -vga virtio -display gtk -nic user,model=virtio-net-pci
```

Press Ctrl+Alt+F2 for a text console. Remove `-enable-kvm` if your machine has
no KVM (it will be slow).

## Limits of this first version

- Live image only: there is no installer yet (Calamares is milestone M7).
- No Wi-Fi interface in the shell yet; wired networking works through NetworkManager.
- Not signed for Secure Boot.
- This configuration was written without being able to boot the result. Expect
  to fix things after the first boot test.
