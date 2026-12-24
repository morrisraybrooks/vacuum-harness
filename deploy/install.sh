#!/usr/bin/env bash
#
# Install the vacuum controller on a fresh Raspberry Pi OS.
#
# Run it on the Pi:
#   sudo ./install.sh
#
# It is idempotent: running it twice changes nothing the second time. It
# never starts a service that would drive hardware without being asked, and
# it never writes an API key into the repository.
set -euo pipefail

die()  { printf '\n  FAILED: %s\n\n' "$*" >&2; exit 1; }
note() { printf '  %s\n' "$*"; }
step() { printf '\n== %s\n' "$*"; }

[ "$(id -u)" -eq 0 ] || die "run with sudo"

BIN_DIR=/usr/local/bin
UNIT_DIR=/etc/systemd/system
SRC="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
RUN_USER="${SUDO_USER:-pi}"

# ---------------------------------------------------------------- board ----
step "Board"
MODEL="$(tr -d '\0' < /proc/device-tree/model 2>/dev/null || echo unknown)"
note "$MODEL"
case "$MODEL" in
  *"Raspberry Pi"*) ;;
  *) die "this is not a Raspberry Pi ($MODEL). The PWM pin map and config.txt
          path are Pi-specific; installing here would configure the wrong thing." ;;
esac

# Bookworm and later moved the boot partition.
if   [ -f /boot/firmware/config.txt ]; then CONFIG=/boot/firmware/config.txt
elif [ -f /boot/config.txt ];          then CONFIG=/boot/config.txt
else die "no config.txt at /boot/firmware/config.txt or /boot/config.txt"
fi
note "boot config: $CONFIG"

# ------------------------------------------------------------- binaries ----
step "Binaries"
if [ ! -x "$SRC/dist/chat" ] || [ ! -x "$SRC/dist/estop" ]; then
  if command -v go >/dev/null 2>&1; then
    note "no dist/ — building here with $(go version | cut -d' ' -f3)"
    ( cd "$SRC" && mkdir -p dist \
      && go build -trimpath -o dist/chat ./cmd/chat \
      && go build -trimpath -o dist/estop ./cmd/estop ) || die "build failed"
  else
    die "no $SRC/dist/ and no Go toolchain here.
          Either: make dist-pi on your workstation and copy dist/ across,
          or:     sudo apt install golang-go  and run this again."
  fi
fi
install -m 0755 "$SRC/dist/chat"  "$BIN_DIR/vacuum-chat"
install -m 0755 "$SRC/dist/estop" "$BIN_DIR/estop"
note "installed vacuum-chat and estop into $BIN_DIR"

# --------------------------------------------------------- boot overlays ----
step "Boot overlays"
add_line() {   # add_line <file> <line>   — idempotent
  grep -qxF "$2" "$1" || { printf '%s\n' "$2" >> "$1"; note "added: $2"; }
}
CHANGED_BOOT=0
before="$(sha1sum "$CONFIG" | cut -d' ' -f1)"
add_line "$CONFIG" "dtparam=spi=on"
# GPIO18 as PWM0. func=2 is ALT5 on GPIO18, which is where the pump sits.
add_line "$CONFIG" "dtoverlay=pwm,pin=18,func=2"
after="$(sha1sum "$CONFIG" | cut -d' ' -f1)"
[ "$before" = "$after" ] || CHANGED_BOOT=1

# ------------------------------------------------------------ permissions ----
step "Permissions"
getent group gpio >/dev/null || groupadd -r gpio
getent group spi  >/dev/null || groupadd -r spi
for g in gpio spi; do
  id -nG "$RUN_USER" | tr ' ' '\n' | grep -qx "$g" || { usermod -aG "$g" "$RUN_USER"; note "added $RUN_USER to $g"; }
done

# Raspberry Pi OS ships a udev rule for gpio but NOT for sysfs PWM, which is
# root-only by default. Without this the service cannot export a channel and
# pump amplitude silently never comes up.
cat > /etc/udev/rules.d/99-vacuum-pwm.rules <<'RULES'
SUBSYSTEM=="pwm", ACTION=="add", \
  RUN+="/bin/sh -c 'chgrp -R gpio /sys%p; chmod -R g=u /sys%p'"
SUBSYSTEM=="pwm", ACTION=="change", ENV{EXPORT}=="1", \
  RUN+="/bin/sh -c 'chgrp -R gpio /sys%p/pwm%n; chmod -R g=u /sys%p/pwm%n'"
RULES
note "wrote /etc/udev/rules.d/99-vacuum-pwm.rules"
udevadm control --reload-rules || true

# ----------------------------------------------------------------- units ----
step "Services"
install -m 0644 "$SRC/cmd/estop/estop.service" "$UNIT_DIR/estop.service"
install -m 0644 "$SRC/cmd/chat/chat.service"   "$UNIT_DIR/vacuum-chat.service"
install -d -m 0700 -o "$RUN_USER" -g "$RUN_USER" /var/lib/vacuum-chat
systemctl daemon-reload
note "installed estop.service and vacuum-chat.service (NOT started)"

# ------------------------------------------------------------------ next ----
step "What is left for you"
cat <<NEXT

  1. API key. Nothing here writes one.
       sudo -u $RUN_USER tee /var/lib/vacuum-chat/settings.json >/dev/null <<'EOF'
       {"mistral_api_key":"PASTE_IT_HERE","model":"mistral-small-latest"}
       EOF
       sudo chmod 600 /var/lib/vacuum-chat/settings.json
NEXT
if [ "$CHANGED_BOOT" -eq 1 ]; then
cat <<NEXT
  2. REBOOT. The PWM overlay and SPI were just enabled and neither exists
     until you do. Nothing below will work before the reboot.
       sudo reboot
NEXT
fi
cat <<'NEXT'
  3. Check the hardware is actually there, before trusting anything:
       sudo ./deploy/check.sh

  4. Start the emergency stop first, always:
       sudo systemctl enable --now estop

  5. Chat runs DRY by default. It drives hardware only with HARDWARE_LIVE=1,
     and only when estop is NOT running — estop claims every GPIO line
     exclusively, which is deliberate.
       sudo systemctl enable --now vacuum-chat
       # then http://<pi>:8099

NEXT
note "install complete"
