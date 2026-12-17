# estop — vacuum controller emergency stop

Slice 0 of the Go port. This binary runs alone and owns the hardware that stops
the machine.

## What it does

- Watches the emergency stop button on **GPIO 21** (input, active-low, pull-up)
  at 20 ms intervals.
- Watches pressure on **MCP3008 channels 0, 1 and 2** at 200 Hz — outer
  V-seal, tank, and clitoral cylinder. An over-pressure in any chamber trips.
- On a press, an over-pressure, or a sensor it cannot trust, drives the machine
  to the **spec 5.5 full-vent safe state** and latches.
- Stays latched until a person clears it through the local socket.

## The safe state

In this order. The order is part of the contract, not an implementation detail.

1. Electrical stimulation off — TENS and urethral, enable, PWM and phase.
2. Pulser off, then pump off.
3. Vents **open**: SOL2 (outer chamber), SOL3 (tank), SOL5 (clitoral).
4. Vacuum feeds **closed**: SOL1 (outer), SOL4 (clitoral).

Electrical before pneumatic, and every vent opens before any feed closes, so the
chambers are never sealed at pressure even briefly. A write that fails does not
abandon the rest of the sequence — half a vent is worse than a reported error.

## What counts as a reason to stop

| Reason | Condition |
|---|---|
| `hardware_button` | rising edge on GPIO 21 |
| `over_pressure` | reading at or above 80.0 mmHg |
| `sensor_fault` | sensor pinned at the top rail, bottom-railed (disconnected), reading outside 0–200 mmHg, 3 consecutive failed reads, or no valid reading for 1000 ms |
| `shutdown` | the process is exiting, for any reason |

A failed read is never recorded as "not pressed" or "pressure fine". Both would
turn a fault into a false sense of safety. The bottom rail matters as much as
the top: the conversion clamps negative pressures to zero, so a disconnected
sensor would otherwise report 0.00 mmHg — the safest possible number — forever.

**A failed vent is not a terminal state.** The sequence retries internally, and
while the safe state remains unconfirmed the binary keeps re-attempting it and
logging loudly, rather than latching quietly over a chamber that is still
sealed. A reset is refused outright until a vent has been confirmed.

## Running it

```
estop --chip /dev/gpiochip0 --spi /dev/spidev0.0 \
      --socket /run/estop/estop.sock --channels 0,1,2
estop --simulate --socket /tmp/estop.sock   # fakes, no hardware
```

The socket must live inside `/run/estop/`, which the systemd unit creates with
`RuntimeDirectory=estop`. `ProtectSystem=strict` makes the rest of `/run`
read-only, so a socket placed directly in `/run` cannot be bound at all.

## Reset

A Unix socket at mode 0600. Not HTTP, and not reachable from the network.

```
$ printf 'status\n' | nc -U /run/estop/estop.sock
latched hardware_button "hardware emergency button pressed" since 2026-12-17T09:15:04Z

$ printf 'reset\n'  | nc -U /run/estop/estop.sock
refused: estop: emergency button is still held
```

A reset is refused while the button is held, while the pressure on **any**
watched channel is still at or above the trip, while a sensor is pinned, bottom
-railed or out of range, while a sensor cannot be read at all, while the safe
state has never been confirmed, and if anything trips again during the check
itself.

The condition check runs **without** the latch held. Holding it across a GPIO
read and an SPI transfer would mean a wedged bus silences the emergency button
for as long as the stall lasts.

The button polls every 20 ms. The C++ polled at 50 ms; this is faster on
purpose, because the critical-phase response budget is 25 ms. Do not "restore
fidelity" here.

## Before this runs on the Pi

**The C++ `VacuumController` must be stopped and disabled first.** libgpiod v2
line requests are exclusive. Two processes claiming GPIO 21 and the solenoid
lines is the one thing this design will not tolerate — one of them simply fails,
and if it is this one, the machine has no emergency stop.

## Known property: the 80 mmHg trip is not reachable by a normal reading

With the shipped sensor calibration (slope 16.67 mmHg/V, offset −3.33 V, a
20k/30k divider, and a rail threshold of raw 1020) the highest pressure channel
0 can report is **78.78 mmHg**. The emergency stop threshold is 80.0 mmHg.

So `pressure >= 80.0` never becomes true from a normal reading. The sensor pins
at the rail first and the conversion returns −1.0, which this binary treats as
`sensor_fault` and vents on.

**The machine still fails safe.** But the number does not do what its name
suggests, and the C++ this was ported from has the same property. Deciding
whether to recalibrate the sensor or move the threshold is a hardware question,
not a porting one, so nothing here was changed.
`TestDefaultCalibrationCannotReachTheTrip` fails loudly if recalibration ever
makes the comparison live.

## Hardware checkout — NOT YET RUN

**The solenoids vent when they lose power** (confirmed by the owner,
2026-12-17). So process death, a kernel stall, a released GPIO line and a power
cut all end the same way: the chambers vent. This binary does not have to
survive to keep the machine safe, which is the right place for that guarantee
to live. No hardware interlock is needed.

Blocked on:

1. **Drive polarity is unverified.** If the valves vent when de-energised, the
   vent valves are open when unpowered — yet this code drives SOL2/SOL3/SOL5
   High to open them, copying the C++ exactly. That is correct only if High
   energises the solenoid. If the driver stage is active-low, every level in
   the vent sequence is backwards and the emergency stop would **seal the
   chambers at pressure**. Nothing in the C++ tree, its docs, or the PCB notes
   records which it is. Measure before trusting this.
2. **The C++ e-stop must be disabled in the same deploy.**
3. **The PWM pins must be free.** This binary claims pins 12, 13 and 18 as
   plain GPIO lines, following the C++. If a `dtoverlay=pwm-2chan` is loaded,
   the pwm driver owns 12 and 18 and the claim fails, which stops the whole
   binary from starting. Check before the handover:
   `gpioinfo | grep -E "line *(12|13|18|21|17|22|23|24|25|27)"` — every one of
   those lines must be unused.

When unblocked, measure and record here:

- [ ] Button press: every pin reaches the levels in "The safe state", measured.
- [ ] Latch holds; a second press changes nothing.
- [ ] Reset refused while held; accepted once released.
- [ ] Pressure past the trip with the button untouched: it trips.
- [ ] **Polarity, first and before anything else:** `kill -9` the process and
      watch the valves — they should vent. Then drive one vent line High and
      watch again. If venting happens when the line is Low rather than High,
      the sequence in `hardware/actuator/actuator.go` is inverted and must be
      fixed before this binary is trusted with anything.
- [ ] Button-press to pins-settled latency. Budget is 25 ms. Record the number.
- [ ] SPI: confirm real MCP3008 readings track a reference gauge. The ioctl
      numbers and struct layout are unit-tested but have never driven real
      silicon.

Nothing here is to be reported as working on the strength of the test suite.
