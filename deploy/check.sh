#!/usr/bin/env bash
#
# Check a Pi is actually ready, before trusting it with hardware.
# Read-only: drives nothing, claims nothing, changes nothing.
#
#   sudo ./deploy/check.sh
set -uo pipefail

PASS=0; FAIL=0; WARN=0
ok()   { printf '  \033[32mok\033[0m    %s\n' "$*"; PASS=$((PASS+1)); }
bad()  { printf '  \033[31mFAIL\033[0m  %s\n' "$*"; FAIL=$((FAIL+1)); }
warn() { printf '  \033[33mwarn\033[0m  %s\n' "$*"; WARN=$((WARN+1)); }
head_() { printf '\n%s\n' "$*"; }

head_ "Board"
MODEL="$(tr -d '\0' < /proc/device-tree/model 2>/dev/null || echo unknown)"
printf '  %s\n' "$MODEL"

head_ "GPIO"
if [ -e /dev/gpiochip0 ]; then ok "/dev/gpiochip0 exists"; else bad "/dev/gpiochip0 missing"; fi
if command -v gpioinfo >/dev/null 2>&1; then
  BUSY="$(gpioinfo 2>/dev/null | grep -c 'used' || true)"
  printf '  %s lines currently claimed by something\n' "${BUSY:-0}"
else
  warn "gpioinfo not installed (apt install gpiod) — cannot show who holds what"
fi

head_ "PWM (pump amplitude)"
if [ -d /sys/class/pwm ]; then
  CHIPS=$(ls -d /sys/class/pwm/pwmchip* 2>/dev/null || true)
  if [ -z "$CHIPS" ]; then
    bad "no pwmchip — dtoverlay=pwm missing from config.txt, or not rebooted since"
  else
    N=0
    for c in $CHIPS; do
      N=$((N+1)); printf '  %s  npwm=%s\n' "$c" "$(cat "$c/npwm" 2>/dev/null || echo ?)"
    done
    [ "$N" -eq 1 ] && ok "exactly one pwmchip — it will be detected automatically" \
                   || warn "$N pwmchips: the code refuses to guess. Set PUMP_PWM_CHIP in the unit"
    # Writable by the service, not just by root?
    EX=/sys/class/pwm/pwmchip0/export
    if [ -e "$EX" ]; then
      PERM=$(stat -c '%A %G' "$EX")
      case "$PERM" in
        *gpio*) ok "export is group-writable by gpio ($PERM)" ;;
        *) warn "export is $PERM — a non-root service cannot export. Is 99-vacuum-pwm.rules installed?" ;;
      esac
    fi
  fi
else
  bad "/sys/class/pwm missing entirely"
fi

head_ "SPI (pressure sensing, needed by estop)"
if ls /dev/spidev* >/dev/null 2>&1; then ok "$(ls /dev/spidev* | tr '\n' ' ')"
else bad "no /dev/spidev* — dtparam=spi=on missing, or not rebooted. estop WILL NOT START"; fi

head_ "Binaries"
for b in /usr/local/bin/estop /usr/local/bin/vacuum-chat; do
  [ -x "$b" ] && ok "$b" || bad "$b missing"
done

head_ "Services"
for u in estop.service vacuum-chat.service; do
  if systemctl list-unit-files "$u" >/dev/null 2>&1 && systemctl cat "$u" >/dev/null 2>&1; then
    printf '  %-22s %s\n' "$u" "$(systemctl is-active "$u" 2>/dev/null)/$(systemctl is-enabled "$u" 2>/dev/null)"
  else
    bad "$u not installed"
  fi
done
if systemctl is-active --quiet estop 2>/dev/null && systemctl is-active --quiet vacuum-chat 2>/dev/null; then
  warn "estop AND vacuum-chat are both running. estop claims every GPIO line exclusively,
        so chat cannot be driving hardware — it will have fallen back to dry-run."
fi

head_ "Vent path"
if [ -x /usr/local/bin/estop ]; then
  if grep -q 'ExecStopPost' /etc/systemd/system/vacuum-chat.service 2>/dev/null; then
    ok "vacuum-chat.service has ExecStopPost — a killed process still vents"
  else
    bad "vacuum-chat.service has no ExecStopPost: SIGKILL would leave the pump running"
  fi
fi

printf '\n  %d ok, %d warn, %d FAIL\n\n' "$PASS" "$WARN" "$FAIL"
if [ "$FAIL" -gt 0 ]; then
  printf '  Not ready. Fix the FAIL lines above.\n\n'; exit 1
fi
printf '  Ready. Nothing here proves the WIRING is right — only that the Pi is.\n'
printf '  Before trusting it: sudo estop -vent-once, and watch the solenoids.\n\n'
