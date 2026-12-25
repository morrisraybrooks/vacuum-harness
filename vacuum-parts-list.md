# Vacuum System Parts List

**Repository**: morrisraybrooks/apps + vacuum-harness  
**Document**: Comprehensive parts list for the vacuum side of the system  
**Date**: 2024-12-25  
**Source**: Hardware design specs, actuator documentation, estop requirements

---

## 📋 **Quick Reference: System Overview**

| System | Component | Purpose | Status |
|--------|-----------|---------|--------|
| **Vacuum** | Vacuum Pump | Creates negative pressure | Required |
| **Vacuum** | Solenoid Valves (5x) | Control vacuum/vent paths | Required |
| **Vacuum** | Cup (cup_020 v6) | User interface | Required |
| **Sensing** | MCP3008 ADC | Pressure sensing (8 channels) | Required |
| **Sensing** | Pressure Sensors | Measure chamber pressure | Required (3x) |
| **Control** | L293D Motor Driver | Pump control | Required |
| **Control** | Raspberry Pi / ODROID | Main controller | Required |
| **Safety** | Emergency Stop Button | Hardware safety | Required |

---

## 🪛 **Mechanical Components**

### **Vacuum Cup Assembly (cup_020 v6)**

| Part | Material | Quantity | Description | Source |
|------|----------|----------|-------------|--------|
| **Main Shell** | Clear Tritan | 1 | Rigid structure, provides visibility | Custom (Blender model) |
| **Seal Lip** | Platinum-cure silicone | 1 | Air-tight seal against skin | Custom mold |
| **Vent Flaps** | Silicone (molded on) | 2 | Safety release before removal | Integrated with seal |
| **Outer Chamber Port** | Barbed fitting | 1 | Vacuum connection for outer shell | Hardware store |
| **Clitoral Cylinder Port** | Barbed fitting | 1 | Vacuum connection for inner chamber | Hardware store |
| **Mounting Bracket** | Tritan/Aluminum | 1 | Secures cup to base | Custom |

**Notes**:
- **Design Files**: Located in `hardware/cup/v6/` (apps repo) and `VacuumCup_Design` repo
- **Parametric**: Blender model with adjustable dimensions (sliders in sidebar)
- **Export**: STL files via Python scripts (`export_leg_cavity.py`, `cup_figs.py`)
- **Dual-Chamber**: Outer shell (anti-detachment) + clitoral cylinder (stimulation)
- **Pressure Range**: 30-50 mmHg working; **70 mmHg** enforced ceiling (`MaxPressureStimulationMmHg`)

---

## ⚡ **Electrical Components - Vacuum System**

### **Pump & Motor Control**

| Part | Model | Quantity | Pin | Purpose | Datasheet |
|------|-------|----------|-----|---------|-----------|
| **Vacuum Pump** | 12V DC Diaphragm Pump | 1 | - | Creates negative pressure | Various |
| **L293D Motor Driver IC** | L293D | 1 | - | Controls pump motor | STMicro L293D |
| **Pump Enable GPIO** | - | - | **BCM 25** | Enable/disable pump | - |
| **Pump PWM** | - | - | **BCM 18** | Hardware PWM for intensity control | - |

**Specifications**:
- **Voltage**: 12V DC
- **Current**: ~500mA-1A (depends on pump model)
- **PWM Frequency**: Hardware PWM via sysfs (Pi-only)
- **Enable Pin**: BCM 25 (GPIO) - Low = pump off, High = pump on
- **PWM Pin**: BCM 18 (PWM0) - Controls duty cycle (0-100%)
- **Duty Cycle**: 0.0-1.0 maps to 0-100% pump power
- **Note**: Requires `dtoverlay=pwm` in `/boot/config.txt` on Raspberry Pi
- **ODROID Note**: PWM not supported on ODROID (ARM64) - different pin mapping

---

### **Solenoid Valves**

| Part | Function | Quantity | Pin | Purpose | Type |
|------|----------|----------|-----|---------|------|
| **SOL1** | Outer chamber vacuum valve | 1 | **BCM 17** | Opens vacuum to outer shell | Normally closed |
| **SOL2** | Outer chamber vent valve | 1 | **BCM 27** | Vents outer shell to atmosphere | Normally closed |
| **SOL3** | Tank vent valve | 1 | **BCM 22** | Vents vacuum tank | Normally closed |
| **SOL4** | Clitoral cylinder vacuum valve | 1 | **BCM 23** | Opens vacuum to clitoral cylinder | Normally closed |
| **SOL5** | Clitoral cylinder vent valve | 1 | **BCM 24** | Vents clitoral cylinder to atmosphere | Normally closed |

**Specifications**:
- **Type**: 12V DC solenoid valves
- **Operation**: Normally closed (vents when de-energized)
- **Safety Feature**: **Solenoids vent when they lose power** (confirmed 2026-12-17)
  - Process death, kernel stall, released GPIO, power cut → chambers vent automatically
  - This is the PRIMARY safety mechanism
- **Response Time**: <100ms (typical for small solenoids)
- **Power**: 12V DC, ~200-500mA per valve

**Critical Safety Note**:
> The drive polarity MUST be verified before deployment:
> - If High energizes → vent sequence is correct (SOL2/SOL3/SOL5 High to vent)
> - If Low energizes → vent sequence is INVERTED and must be fixed
> - **Test**: `kill -9` process and watch valves, then drive one line High and watch again

---

### **Pressure Sensors**

| Part | Channel | Purpose | Range | Location |
|------|---------|---------|-------|----------|
| **Pressure Sensor 1** | MCP3008 Ch 0 | Outer V-seal chamber | 0-200 mmHg | Outer shell |
| **Pressure Sensor 2** | MCP3008 Ch 1 | Tank pressure | 0-200 mmHg | Vacuum tank |
| **Pressure Sensor 3** | MCP3008 Ch 2 | Clitoral cylinder | 0-200 mmHg | Inner chamber |

**Specifications**:
- **ADC**: MCP3008 (10-bit, 8-channel, SPI interface)
- **Range**: 0-200 mmHg (0-27 kPa)
- **Accuracy**: ±1-2% of full scale
- **Interface**: SPI (via `/dev/spidev0.0` on Pi)
- **Calibration**: Slope 16.67 mmHg/V, offset -3.33V, 20k/30k divider
- **Maximum Readable**: ~78.78 mmHg — the 20k/30k divider rails here
- **Emergency Trip**: **78 mmHg** (`EmergencyStopPressureMmHg`)

> **Note on the sensor range.** The parts are 0-200 mmHg, which is correct for
> the part, but this front end cannot see past ~78.8 mmHg. The instrument, not
> the tissue, is what caps every enforced figure in this system.
>
> The trip was previously documented as 80 mmHg and called "intentionally
> unreachable". That was a bug being written up as a design: a trip above the
> rail can never fire, because the channel pins before the threshold is
> reached. It is now 78, just inside the rail, so it can.

---

## 📊 **Pressure Reference Table**

| Pressure | mmHg | kPa | PSI | Purpose | Notes |
|----------|------|-----|-----|---------|-------|
| 0 | 0 | 0 | 0 | Atmosphere | Baseline |
| 10 | 10 | 1.33 | 0.19 | Very light | Barely noticeable |
| 25 | 25 | 3.33 | 0.48 | Light | Gentle stimulation |
| **30** | **30** | **4.0** | **0.58** | **Min operating** | Minimum for engorgement |
| 40 | 40 | 5.33 | 0.77 | Medium | Good stimulation |
| **50** | **50** | **6.67** | **0.97** | **Gentle-mode ceiling** | `MaxPressureTherapeuticMmHg` — NOT a therapeutic pressure |
| **60** | **60** | **8.0** | **1.16** | **Warning** | `WarningThresholdMmHg` — warns, keeps running |
| **70** | **70** | **9.33** | **1.35** | **Max stimulation** | `MaxPressureStimulationMmHg` — the enforced ceiling |
| **78** | **78** | **10.4** | **1.51** | **Emergency trip** | `EmergencyStopPressureMmHg` — must sit below the rail |
| **~78.8** | **78.8** | **10.5** | **1.52** | **Sensor rail** | Front end stops reading. Nothing above is measurable |
| 100 | 100 | 13.3 | 1.93 | Therapeutic FLOOR | Bottom of the 100-225 clinical range. NOT a maximum. Unreachable |
| 200 | 200 | 26.7 | 3.86 | Shell test limit | Empty cup only |

---

## 🔌 **Control & Interface Components**

### **Microcontroller**

| Part | Model | Purpose | Notes |
|------|-------|---------|-------|
| **Primary** | Raspberry Pi 4 | Main controller | Recommended (PWM support) |
| **Alternative** | ODROID-N2+ / C4 | ARM64 support | PWM not supported (Pi-only) |
| **Min RAM** | 2GB | Memory requirement | For smooth operation |

**Raspberry Pi 4 Requirements**:
- **OS**: Raspberry Pi OS (64-bit)
- **Kernel**: With GPIO and PWM support
- **Config**: `dtoverlay=pwm` in `/boot/config.txt`
- **Pins**: See pin map below

---

### **GPIO Pin Map (BCM Numbering)**

| Pin | Function | Direction | Purpose | Notes |
|-----|----------|-----------|---------|-------|
| **17** | SOL1 | Output | Outer chamber vacuum valve | Active-high (verify!) |
| **27** | SOL2 | Output | Outer chamber vent valve | Active-high (verify!) |
| **22** | SOL3 | Output | Tank vent valve | Active-high (verify!) |
| **23** | SOL4 | Output | Clitoral cylinder vacuum valve | Active-high (verify!) |
| **24** | SOL5 | Output | Clitoral cylinder vent valve | Active-high (verify!) |
| **25** | Pump Enable | Output | L293D enable pin | Low = pump off, High = pump on |
| **18** | Pump PWM | Output | Hardware PWM channel | Pi-only, requires dtoverlay |
| **21** | Emergency Stop | Input | Active-low, pull-up | 20ms polling interval |
| **5** | **TENS** Enable | Output | TENS master enable | `PinTENSEnable` |
| **6** | **TENS** Phase | Output | TENS polarity | `PinTENSPhase` |
| **12** | **TENS** Amplitude PWM | Output | TENS intensity (hardware PWM ch 0) | `PinTENSPWM` |
| **16** | **TENS** Fault | Input | TENS fault detection | Was missing from this table |
| **19** | **Urethral** Enable | Output | Urethral master enable | `PinUrethralEnable` |
| **20** | **Urethral** Phase | Output | Urethral polarity | `PinUrethralPhase` |
| **13** | **Urethral** Amplitude PWM | Output | Urethral intensity (hardware PWM ch 1) | `PinUrethralPWM` |
| **4** | **Urethral** Fault | Input | Urethral fault detection | - |
| **15** | Pulser PWM | Output | Software PWM (UART RX) | **Disabled** - Pulse uses pump instead |

> ### ⚠️ These two electrode channels were swapped in this document
>
> Until now this table assigned **5/6/12 to Urethral** and **19/20/13 to TENS**.
> That is backwards. `hardware/actuator/actuator.go` and the port-design spec
> both have **5/6/12 = TENS** and **19/20/13 = Urethral**, and the software
> drives those pins by those names.
>
> Wired from the old table, the software would energise the **urethral**
> electrodes whenever it meant TENS. One of those electrode sets is internal.
> Verify the physical wiring against this corrected table before any electrical
> channel is connected to a person.
>
> The TENS fault line (**pin 16**) was also missing entirely; each channel has
> its own fault input, 16 for TENS and 4 for urethral.

**SPI Interface** (for MCP3008):
- **Device**: `/dev/spidev0.0`
- **Channels Used**: 0 (outer), 1 (tank), 2 (clitoral)
- **Frequency**: 1MHz (default)

---

## ⚡ **Power System**

| Part | Voltage | Current | Purpose | Notes |
|------|---------|---------|---------|-------|
| **Main Power** | 12V DC | 2-5A | System power | Power supply for pump and valves |
| **Logic Power** | 5V DC | 1-2A | Raspberry Pi / ODROID | From Pi/ODROID or separate |
| **Pump Power** | 12V DC | 500mA-1A | Vacuum pump | Via L293D driver |
| **Valve Power** | 12V DC | 200-500mA each | Solenoid valves | x5 valves = 1-2.5A max |
| **Total Max** | 12V DC | **3-5A** | Combined | Size power supply accordingly |

**Power Supply Recommendations**:
- **Minimum**: 12V, 2A
- **Recommended**: 12V, 5A (for headroom)
- **Type**: Switching power supply with over-current protection
- **Connector**: Barrel jack or screw terminals

---

## 🛡️ **Safety Components**

### **Emergency Stop System**

| Part | Type | Quantity | Purpose | Specifications |
|------|------|----------|---------|----------------|
| **E-Stop Button** | Momentary push button | 1 | Hardware emergency stop | Normally open, active-low |
| **Pull-up Resistor** | 10kΩ | 1 | Button input | GPIO 21 |
| **E-Stop Binary** | estop | 1 | Emergency stop service | Runs independently |

**Specifications**:
- **Button**: Momentary push button, normally open
- **Wiring**: Active-low (pressed = GND)
- **Pull-up**: Internal or external 10kΩ resistor
- **Polling**: 20ms intervals
- **Socket**: Unix domain socket at `/run/estop/estop.sock`
- **Permissions**: Mode 0600 (owner only)

**Safety Sequence** (from spec 5.5):
1. Electrical stimulation off (TENS, urethral) - enable, PWM, phase
2. Pulser off
3. Pump off
4. **Vents OPEN**: SOL2 (outer), SOL3 (tank), SOL5 (clitoral)
5. **Feeds CLOSED**: SOL1 (outer), SOL4 (clitoral)

**Order is critical**: Electrical before pneumatic, vents open before feeds close

---

## 📦 **Full Parts List Summary**

### **Mechanical (5 parts)**
- [ ] Vacuum cup shell (Tritan, custom) - 1
- [ ] Silicone seal lip with vent flaps (platinum-cure, custom) - 1
- [ ] Barbed fitting for outer chamber - 1
- [ ] Barbed fitting for clitoral cylinder - 1
- [ ] Mounting bracket - 1

### **Pneumatics (7 parts)**
- [ ] Vacuum pump (12V DC diaphragm) - 1
- [ ] Solenoid valve (12V, normally closed) - 5
- [ ] Vacuum tubing (appropriate diameter) - ~2m
- [ ] Vacuum tank/reservoir - 1
- [ ] T-fittings and connectors - 5-10

### **Electrical - Control (1 part)**
- [ ] Raspberry Pi 4 (2GB+) - 1
- [ ] OR ODROID-N2+/C4 - 1 (alternative)

### **Electrical - Power (2 parts)**
- [ ] 12V DC power supply (3-5A) - 1
- [ ] L293D motor driver IC - 1

### **Electrical - Sensing (4 parts)**
- [ ] MCP3008 ADC (10-bit, 8-channel) - 1
- [ ] Pressure sensors (0-200 mmHg) - 3
- [ ] Emergency stop button - 1
- [ ] Pull-up resistor (10kΩ) - 1

### **Cables & Connectors**
- [ ] SPI cable (MCP3008 to Pi) - 1
- [ ] GPIO jumpers (female-female) - 20-30
- [ ] Power cables (12V to pump/valves) - 10-15
- [ ] Ground wires - As needed

---

## 💰 **Estimated Cost**

| Category | Estimated Cost (USD) | Notes |
|----------|----------------------|-------|
| **Mechanical** | $50-150 | Custom cup fabrication |
| **Pneumatics** | $100-200 | Pump + 5 solenoids + fittings |
| **Control** | $50-100 | Raspberry Pi 4 |
| **Power** | $20-40 | 12V power supply |
| **Sensing** | $30-60 | MCP3008 + 3 pressure sensors |
| **Cables** | $10-20 | Wires, connectors |
| **Miscellaneous** | $20-50 | Mounting, enclosure, etc. |
| **Total** | **$280-520** | Varies by source/quality |

---

## 🔧 **Assembly Notes**

### **Pneumatics Wiring**
```
Vacuum Pump
    │
    ├── L293D Motor Driver
    │       │
    │       ├── Pin 25 (Enable) → GPIO 25
    │       └── Pin 18 (PWM) → Hardware PWM
    │
    └── Power Supply (12V)

Solenoid Valves (12V)
    │
    ├── SOL1 (GPIO 17) → Outer vacuum
    ├── SOL2 (GPIO 27) → Outer vent
    ├── SOL3 (GPIO 22) → Tank vent
    ├── SOL4 (GPIO 23) → Clitoral vacuum
    └── SOL5 (GPIO 24) → Clitoral vent
    
    └── Power Supply (12V)

Pressure Sensors
    │
    ├── Ch 0 → Outer chamber
    ├── Ch 1 → Tank
    └── Ch 2 → Clitoral cylinder
    
    └── MCP3008 → SPI0 (CE0) → Raspberry Pi

Emergency Stop
    │
    └── GPIO 21 (Input, Active-Low, Pull-Up)
```

### **Software Setup**
1. **Raspberry Pi OS**: Install 64-bit OS
2. **Enable SPI**: `sudo raspi-config` → Interface Options → SPI → Enable
3. **Enable GPIO**: Already enabled in most distros
4. **PWM Overlay**: Add `dtoverlay=pwm` to `/boot/config.txt`
5. **Disable Serial Console**: Free up GPIO 15 (PWM) - add `console=tty1` to cmdline.txt

### **Safety Verification**
**BEFORE connecting to person:**
1. Verify solenoid polarity (drive High, watch valves)
2. Test emergency stop: `kill -9` process, confirm chambers vent
3. Test pressure sensors: Apply known pressure, verify readings
4. Test full vent sequence: Confirm all valves operate correctly
5. Verify the enforced ceiling: cannot exceed 70 mmHg; trip fires by 78

---

## 📚 **Datasheets & References**

| Component | Datasheet/Reference | Location |
|-----------|---------------------|----------|
| L293D | STMicro L293D Datasheet | [st.com/l293d](https://www.st.com/l293d) |
| MCP3008 | Microchip MCP3008 | [microchip.com/mcp3008](https://www.microchip.com/mcp3008) |
| Raspberry Pi | GPIO Documentation | [raspberrypi.org](https://www.raspberrypi.org/documentation) |
| Pressure Sensor | Depends on model | Vendor documentation |
| Vacuum Pump | Depends on model | Vendor documentation |
| Solenoid Valves | Depends on model | Vendor documentation |

---

## 🎯 **Where to Source**

### **Pressure Sensors**
- **MCP3008**: Adafruit, SparkFun, DigiKey, Mouser
- **Pressure Sensors**: TE Connectivity, Honeywell, or generic 0-200 mmHg sensors

### **Pneumatics**
- **Vacuum Pump**: KNF, Gast, or similar diaphragm pumps (12V DC)
- **Solenoid Valves**: SMC, ASCO, or generic 12V normally-closed solenoids
- **Tubing/Fittings**: McMaster-Carr, Grainger, or local hardware stores

### **Electronics**
- **Raspberry Pi**: Official resellers, Adafruit, SparkFun
- **L293D**: DigiKey, Mouser, Adafruit, or any electronics distributor
- **Power Supply**: Mean Well, CUI, or any quality 12V power supply manufacturer

### **Custom Parts**
- **Vacuum Cup**: 3D print from STL files in `hardware/cup/v6/` or `VacuumCup_Design` repo
- **Silicone Seal**: Custom mold or contact a silicone molding service

---

## ⚠️ **Critical Safety Notes**

1. **Solenoid Polarity MUST be verified** before deployment
   - If inverted, emergency stop will SEAL chambers at pressure instead of venting
   - **Test**: `kill -9` process and confirm chambers vent

2. **Pressure Limits**
   - Enforced stimulation ceiling: **70 mmHg**; emergency trip **78 mmHg**
   - Sensor max readable: ~78.8 mmHg — nothing above this is measurable
   - 100 mmHg is the published therapeutic **floor**, not a maximum, and this
     hardware cannot reach it. 150 mmHg was never a damage figure.

3. **Emergency Stop**
   - Must be **independent** of main application
   - Runs as separate binary (`estop`)
   - Uses Unix socket for reset (not HTTP/network)

4. **Fail-Safe Design**
   - Solenoids vent when de-energized (power loss = safe)
   - Emergency stop binary has highest priority
   - Multiple layers of protection (hardware + software)

5. **Hardware Requirements**
   - Raspberry Pi recommended (PWM support)
   - ODROID requires different PWM solution
   - `dtoverlay=pwm` required for Pi

---

## 📊 **System Block Diagram**

```
┌─────────────────────────────────────────────────────────────────┐
│                      VACUUM CONTROLLER                           │
├─────────────────────────────────────────────────────────────────┤
│                                                                   │
│  ┌──────────────┐    ┌──────────────┐    ┌──────────────┐   │
│  │  Raspberry   │    │   L293D      │    │  Vacuum      │   │
│  │      Pi 4     │───▶│  Motor Driver│───▶│   Pump      │   │
│  │  (or ODROID)  │    │              │    │  (12V DC)    │   │
│  └──────┬───────┘    └──────┬───────┘    └──────┬───────┘   │
│         │                   │                   │             │
│         │    ┌──────────────┐    ┌──────────────┐             │
│         │    │   MCP3008    │    │   Solenoids  │             │
│         │    │   (SPI)      │    │   (5x 12V)   │             │
│         │    │              │    │              │             │
│         └────▶│ Ch 0: Outer  │───▶│ SOL1/Vacuum │             │
│              │ Ch 1: Tank   │───▶│ SOL3/Vent   │             │
│              │ Ch 2: Inner  │───▶│ SOL4/Vacuum │             │
│              └──────────────┘    │ SOL5/Vent   │             │
│                                    └──────────────┘             │
│                                                         │             │
│  ┌──────────────┐    ┌──────────────┐    ┌──────────────┐   │
│  │  Emergency   │    │   Vacuum     │    │   Clitoral   │   │
│  │   Stop       │    │    Cup       │    │   Cylinder   │   │
│  │  Button      │    │   (Outer)    │    │              │   │
│  │  (GPIO 21)   │    │              │    │              │   │
│  └──────────────┘    └──────┬───────┘    └──────────────┘   │
│                                │                               │
│                                ▼                               │
│                    ┌──────────────────┐                         │
│                    │   Vacuum Lines   │                         │
│                    │   (Tubing)      │                         │
│                    └──────────────────┘                         │
│                                                                   │
└─────────────────────────────────────────────────────────────────┘

Connection Legend:
  └─▶ = Control signal (GPIO/PWM/SPI)
  ─▶ = Power (12V)
  ··· = Vacuum line
```

---

## 🔬 **Testing & Verification Checklist**

### **Hardware Tests**
- [ ] Verify solenoid polarity (High = energize?)
- [ ] Test emergency stop button functionality
- [ ] Test all 5 solenoid valves individually
- [ ] Test vacuum pump at various duty cycles
- [ ] Test pressure sensors at known pressures
- [ ] Verify SPI communication with MCP3008
- [ ] Test full vent sequence (all valves)

### **Safety Tests**
- [ ] `kill -9` process → confirm all chambers vent
- [ ] Power loss → confirm all chambers vent
- [ ] Sensor failure → confirm system vents safely
- [ ] Pressure > 70 mmHg → confirm the chamber stops
- [ ] Pressure > 78 mmHg → confirm the emergency trip fires (it could not at 80)
- [ ] Button press → confirm emergency stop triggers

### **Integration Tests**
- [ ] Outer chamber holds vacuum without leakage
- [ ] Inner chamber operates independently
- [ ] Both chambers can be controlled simultaneously
- [ ] Anti-detachment monitor detects seal failures
- [ ] Pressure readings match reference gauge

---

## 📝 **Notes from Source Repository**

### **From `docs/superpowers/specs/2026-12-17-go-hardware-port-design.md`:**

**Pin Map (BCM numbering):**
- SOL1 (outer vacuum): BCM 17
- SOL2 (outer vent): BCM 27
- SOL3 (tank vent): BCM 22
- SOL4 (clitoral vacuum): BCM 23
- SOL5 (clitoral vent): BCM 24
- Pump Enable: BCM 25
- Pump PWM: BCM 18 (hardware PWM)
- Emergency Stop: BCM 21 (input, active-low, pull-up)

**Safety Constants:**
- Max stimulation pressure: **70 mmHg** (spec text says 75; the code is 70)
- Gentle-mode ceiling: 50 mmHg (named "therapeutic" in older text — it is not)
- Warning threshold: 60 mmHg
- Emergency stop: **78 mmHg** (below the ~78.8 sensor rail, so it can fire)
- ~~Tissue damage risk: 150 mmHg~~ — removed from the code; matched no
  published injury figure and sat mid-therapeutic-range
- Valid range: 0-200 mmHg
- Detachment threshold: 50 mmHg
- Min seal: 10 mmHg
- Critical seal threshold: 10 mmHg

**Timing:**
- Critical-phase monitor: 200 Hz with 25 ms response
- Anti-detachment monitor: 100 Hz with 100 ms response
- Sensor timeout: 1000 ms
- Max consecutive errors: 3

### **From `cmd/estop/README.md`:**

**Safe State Sequence (Spec 5.5):**
1. Electrical stimulation off (TENS, urethral)
2. Pulser off
3. Pump off
4. Vents OPEN: SOL2 (outer), SOL3 (tank), SOL5 (clitoral)
5. Feeds CLOSED: SOL1 (outer), SOL4 (clitoral)

**Emergency Trip Conditions:**
- Hardware button press (GPIO 21 rising edge)
- Over pressure (≥80.0 mmHg on any channel)
- Sensor fault (pinned, bottom-railed, out of range)
- Shutdown (process exiting)

**Important:** The trip is **78 mmHg**, set just INSIDE the ~78.78 mmHg sensor
rail so it can actually fire. It was 80 — above the rail — which made the
pressure e-stop unreachable. A railed channel still triggers `sensor_fault` and
vents, but that is the backstop, not the trip.

### **From `ODROIDREADME.md`:**

**Platform Support:**
- Raspberry Pi 4 (recommended, PWM support)
- ODROID-N2+, C4, HC4, M1 (ARM64)
- Note: PWM is Pi-only (`pwmchip0` and BCM numbering don't carry to ODROID)

---

*Generated: Vacuum system parts list for morrisraybrooks vacuum-harness project*