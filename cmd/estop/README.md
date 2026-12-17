# estop — vacuum controller emergency stop

Slice 0 of the Go port. This binary runs alone and owns the hardware that stops
the machine.

## What it does

- Watches the emergency stop button on **GPIO 21** (input, active-low, pull-up)
  at 20 ms intervals.
- Watches pressure on **MCP3008 channel 0** at 200 Hz.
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
| `sensor_fault` | sensor pinned at the rail, reading outside 0–200 mmHg, or 3 consecutive failed reads |
| `shutdown` | the process is exiting, for any reason |

A failed read is never recorded as "not pressed" or "pressure fine". Both would
turn a fault into a false sense of safety.

## Running it

```
estop --chip /dev/gpiochip0 --spi /dev/spidev0.0 --socket /run/estop.sock
estop --simulate --socket /tmp/estop.sock   # fakes, no hardware
```

## Reset

A Unix socket at mode 0600. Not HTTP, and not reachable from the network.

```
$ printf 'status\n' | nc -U /run/estop.sock
latched hardware_button "hardware emergency button pressed" since 2026-12-17T09:15:04Z

$ printf 'reset\n'  | nc -U /run/estop.sock
refused: estop: emergency button is still held
```

A reset is refused while the button is held, while the pressure is still at or
above the trip, while a sensor is pinned or out of range, and while a sensor
cannot be read at all.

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

Blocked on two things:

1. **The solenoid failsafe wiring is unknown.** When a solenoid loses power, or
   this process dies and libgpiod releases the lines, does each chamber vent or
   hold vacuum? Until that is answered there is no defined pass criterion for
   "kill the process".
2. **The C++ e-stop must be disabled in the same deploy.**

When unblocked, measure and record here:

- [ ] Button press: every pin reaches the levels in "The safe state", measured.
- [ ] Latch holds; a second press changes nothing.
- [ ] Reset refused while held; accepted once released.
- [ ] Pressure past the trip with the button untouched: it trips.
- [ ] `kill -9`: record what the solenoids actually do. **This is the
      measurement that answers whether a hardware interlock is required.**
- [ ] Button-press to pins-settled latency. Budget is 25 ms. Record the number.
- [ ] SPI: confirm real MCP3008 readings track a reference gauge. The ioctl
      numbers and struct layout are unit-tested but have never driven real
      silicon.

Nothing here is to be reported as working on the strength of the test suite.
