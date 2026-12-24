# Fresh Raspberry Pi install

From a blank Raspberry Pi OS card to a working controller.

## What you need

- A Raspberry Pi with Raspberry Pi OS (Bookworm or later), 64-bit.
- The controller board wired. **Without it, `estop` will not start** — it needs
  the MCP3008 on SPI. Chat still runs, in dry-run.
- Network access to the Pi.

## 1. Get the code and binaries onto the Pi

Either build on your workstation and copy:

```bash
make dist-pi                       # 64-bit Pi
# make dist-pi32                   # 32-bit Raspberry Pi OS
rsync -a --exclude .git ./ pi@raspberrypi.local:~/vacuum-harness/
```

Or just clone on the Pi and let the installer build — it does that
automatically if `dist/` is missing and Go is installed:

```bash
sudo apt install -y golang-go gpiod
git clone <this repo> ~/vacuum-harness
```

## 2. Install

```bash
cd ~/vacuum-harness
sudo ./deploy/install.sh
```

It is idempotent. It:

- enables `dtparam=spi=on` and `dtoverlay=pwm,pin=18,func=2` in `config.txt`
  (it finds the file at `/boot/firmware/` or `/boot/`),
- installs a udev rule so the `gpio` group can use sysfs PWM — **Raspberry Pi
  OS ships a rule for GPIO but not for PWM**, and without it pump amplitude
  silently never comes up for a non-root service,
- installs `estop` and `vacuum-chat` plus both systemd units,
- starts nothing, and writes no API key.

**Reboot if it tells you to.** The PWM overlay and SPI do not exist until you
do.

## 3. Check before trusting it

```bash
sudo ./deploy/check.sh
```

Read-only: it drives nothing. It checks the GPIO chip, the PWM chips, SPI, the
binaries, the units, and that the vent hook is in place. It prints `ok` /
`warn` / `FAIL` per item and exits non-zero if anything failed.

It cannot tell you the **wiring** is right. Only that the Pi is.

## 4. Prove the hardware before a session

```bash
sudo estop -vent-once
```

Drives the safe state once and exits. Watch the solenoids. If nothing moves,
stop and check wiring — do not go on to a live session.

## 5. Run it

```bash
sudo systemctl enable --now estop          # ALWAYS first
sudo systemctl enable --now vacuum-chat    # then http://<pi>:8099
```

Put the API key in place first:

```bash
sudo -u $USER tee /var/lib/vacuum-chat/settings.json >/dev/null <<'EOF'
{"mistral_api_key":"...","model":"mistral-small-latest"}
EOF
sudo chmod 600 /var/lib/vacuum-chat/settings.json
```

## Things that will catch you out

**estop and a live chat session cannot both run.** `estop` claims every GPIO
line exclusively, on purpose — one owner per line is the first safety rule
here. With `estop` running, chat falls back to dry-run. That is the safe
direction, but if you expected live hardware you will be confused. There is
no pressure supervision during a live chat session for the same reason.

**Chat is dry by default.** It drives hardware only with `HARDWARE_LIVE=1`,
which is commented out in `chat.service`. It never claims to be live when it
is not — check the log line at startup.

**The PWM chip index is not the same on every Pi.** A Pi 4 exposes the GPIO
PWM as `pwmchip0`; a Pi 5 drives it through the RP1 and exposes several, of
which the GPIO one is not index 0. The code detects it. If it finds more than
one it **refuses to guess** and tells you to set `PUMP_PWM_CHIP`, because
driving the wrong chip would drive the wrong peripheral. `check.sh` warns when
that will happen.

**Pump amplitude is Pi-only.** `dtoverlay=pwm` and the BCM pin numbering do
not carry to the ODROID.

**A killed process cannot vent itself.** Both units carry
`ExecStopPost=/usr/local/bin/estop -vent-once`, which systemd runs on every
stop including SIGKILL. Running either binary **outside** systemd has no such
cover — an exported PWM channel keeps producing its duty cycle after the
process is gone.

**Duty is unbounded.** `SetIntensity(1.0)` runs the pump flat out indefinitely
with nothing watching pressure.

## Not tested on hardware

None of the hardware path has run on a real Pi. There is no GPIO chip and no
PWM peripheral on the development machine, so every binding is exercised
against fakes. Step 4 exists because of that: prove it moves before you trust
it.
