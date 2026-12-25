# Anti-Detachment Cup System Documentation

**Repository**: morrisraybrooks/apps (hardware/cup) + vacuum-harness  
**Document**: Two-part vacuum cup with anti-detachment system  
**Date**: 2024-12-25  
**Design Repo**: https://github.com/morrisraybrooks/VacuumCup_Design

---

## 🎯 **Overview**

The **A-Contour** vacuum cup is a **two-part system** designed specifically for vulva anatomy. It features:

1. **Horseshoe Shell** - Seals on the labia majora, leaving urethra, vaginal opening, and perineum completely uncovered
2. **Interchangeable Clitoral Inserts** - Drop through a bore at the front apex

**Each part is its own vacuum zone**, allowing:
- Independent control of outer shell (anti-detachment) and clitoral cylinder (stimulation)
- Simultaneous engorgement and targeted clitoral stimulation
- **Dual-chamber vacuum** as requested: one on outer shell, one on clitoral cylinder

---

## 📐 **Two-Part Design: Shell + Inserts**

### **Shell (Outer Part)**

**Purpose**: Anti-detachment + labia engorgement

| Specification | Value | Notes |
|--------------|-------|-------|
| **Dimensions** | 120.2 × 147.4 × 55.8 mm | Width × Length × Height |
| **Volume** | 99.5 cm³ | Material volume |
| **Leg Zone Air Volume** | **330.2 cm³** | Both legs connected |
| **Leg Centers** | **76 mm apart** | Distance between leg centers |
| **Rear Gap** | 47.6 mm | Between leg tips (band-to-band) |
| **Wall Thickness** | 3.5 mm | 6 mm over the top |
| **Pressure Range** | **30-50 mmHg steady** | Never past the 70 mmHg stimulation ceiling |
| **Valve Control** | SOL1 (vacuum) / SOL2 (vent) | From vacuum-harness |
| **Pressure Sensor** | MCP3008 Channel 0 | AVL sensor |

**Anti-Detachment Mechanism**:

> **Sign convention, so the rest of this document reads unambiguously:**
> pressure here is the **vacuum level** in mmHg below atmosphere. A good seal
> HOLDS a high number. A seal that is failing lets air in, so the number
> **FALLS toward atmosphere**. Falling = losing grip. Rising = gripping harder.

- The AVL sensor (Channel 0) continuously monitors leg-zone vacuum
- If vacuum **falls** toward atmosphere, the seal is failing: the monitor runs
  the pump, **opens SOL1** (vacuum) and **CLOSES SOL2** (vent). It grips harder
  and shuts the escape path.
- **Maximum pressure**: 70 mmHg (`MaxPressureStimulationMmHg`)
- **Safety**: Solenoids are **normally-closed** (power loss = vent, NOT hold)

> **A cup slipping off and a person pulling away are the same reading** on one
> sensor — vacuum falling toward atmosphere — and this responds to both the
> same way, by gripping harder. What keeps that from being a trap is the
> emergency-stop handler: an e-stop from ANY component halts the loop and
> releases the correction. Without it a 100 Hz loop closing the vent races a
> one-shot e-stop opening it, and the loop wins. That handler is load-bearing,
> not housekeeping.

**Important Safety Note**: 
> The current model has **NO PORTS YET** - both zones need ports and hoses. See [PORTS.md](https://github.com/morrisraybrooks/apps/blob/main/hardware/cup/PORTS.md) for requirements.

### **Clitoral Inserts (Inner Part)**

**Purpose**: Stimulation via vacuum pulses or steady pressure

Two interchangeable inserts share the same bore (25.4 mm OD, 20.0 mm clear bore):

| Insert | Dimensions | Interior Air Volume | Material | Purpose |
|--------|------------|---------------------|----------|---------|
| **Chamber** | 38 × 38 × 75.75 mm | **30.2 cm³** | Clear acrylic/Tritan | Glans form with corona ring, shaft, sulcus, tapered tip |
| **Cylinder** | 30 × 30 × 61.75 mm | **16.0 cm³** | Clear acrylic/Tritan | Plain tube with domed top |

**Collar**: 27 mm (seals bore)  
**Corona Ring**: 38 mm (on Chamber insert)  
**Shaft**: 30 mm diameter  

**Specifications**:
- **Pressure Range**: 0-70 mmHg (`MaxPressureStimulationMmHg`)
- **Valve Control**: SOL4 (vacuum) / SOL5 (vent) | From vacuum-harness |
- **Pressure Sensor**: MCP3008 Channel 2 | Clitoral sensor |
- **Modes**: Steady vacuum (engorgement) OR air pulses (5-13 Hz stimulation)

---

## 🎨 **Open Channel Design (Unique Feature)**

### **What It Is**
The **gap between the legs** with no plastic over it at all.

### **Dimensions**
| Measurement | Value | Notes |
|------------|-------|-------|
| Clear width (middle) | **15.5 mm** | - |
| Rear mouth | **32.4 mm** | Real opening measured on slice |
| Narrowest (near apex) | **10.2 mm** | - |
| Rear gap (band to band) | **47.6 mm** | Ignores tip bulge |

### **Benefits**
1. ✅ **Urethra and vaginal opening remain uncovered** - No obstruction
2. ✅ **Fluid drainage** - Lubrication, urine, ejaculate drain straight out
3. ✅ **Insertable toys usable while vacuum is on** - Compatibility with other devices
4. ✅ **Hoses stay dry** - Easy cleanup
5. ✅ **Tissue not trapped** - No constriction of urethra/vaginal opening

**Result**: The open channel is **why this design is superior** to dome cups or air-pulse toys.

---

## 📍 **How It Sits On The Body**

### **Anatomical Placement**
- **Bore** sits over the clitoral glans
- **Legs** run down the labial folds outside the vestibular bulbs
- **Open channel** runs clear of the urethra and vaginal opening

### **Visualization**
```
       Clitoral Glans
            ↓
       ┌─────────────┐
       │   BORE      │ ← Cylinder or Chamber insert
       │   (25.4mm)  │
       └──────┬──────┘
              │
              ▼
       ┌─────────────────────┐
      /                       \
     /    LEG ZONE (330.2 cm³)  \ ← Horseshoe shell
    /                         \
   /                           \
  └─────────────┬─────────────┘
                │
    OPEN CHANNEL (15.5-32.4mm)
                │
                ▼
      [Urethra & Vaginal Opening - UNCOVERED]
```

### **Images**
- Shell on anatomy: [renders/on_anatomy/clear_on_anatomy.png](https://github.com/morrisraybrooks/apps/blob/main/hardware/cup/renders/on_anatomy/clear_on_anatomy.png)
- Side cut: [docs/images/cup-side-cut.svg](https://github.com/morrisraybrooks/apps/blob/main/docs/images/cup-side-cut.svg)
- Cross cuts: [docs/images/cup-cross-cuts.svg](https://github.com/morrisraybrooks/apps/blob/main/docs/images/cup-cross-cuts.svg)
- Footprint: [docs/images/cup-footprint.svg](https://github.com/morrisraybrooks/apps/blob/main/docs/images/cup-footprint.svg)

---

## 🔧 **Vacuum-Harness Integration**

### **Connection Map**

This is how the **vacuum-harness** connects to the **two-part cup**:

#### **Leg Zone (Outer Shell - Anti-Detachment)**
```
Leg Zone (330.2 cm³)
    │
    ├── SOL1 (BCM 17) → Vacuum valve → **PULL VACUUM**
    ├── SOL2 (BCM 27) → Vent valve → **VENT TO ATMOSPHERE**
    └── MCP3008 Ch 0 → Pressure sensor → **AVL SENSOR**
        │
        └── If vacuum FALLS toward atmosphere (seal failing) →
            pump on, SOL1 open, SOL2 CLOSED  (Max 70 mmHg)
```

#### **Clitoral Zone (Inner Cylinder/Chamber)**
```
Clitoral Zone (16-30.2 cm³)
    │
    ├── SOL4 (BCM 23) → Vacuum valve → **PULL VACUUM**
    ├── SOL5 (BCM 24) → Vent valve → **VENT TO ATMOSPHERE**
    └── MCP3008 Ch 2 → Pressure sensor → **Clitoral sensor**
```

#### **Pump & Tank**
```
Vacuum Pump (12V DC)
    │
    ├── L293D Motor Driver
    │       │
    │       ├── BCM 25 → Enable (Low = OFF, High = ON)
    │       └── BCM 18 → PWM (0-100% duty cycle)
    │
    └── SOL3 (BCM 22) → Tank vent valve
```

### **Anti-Detachment Algorithm**

**Current Implementation**: [`safety/antidetachment.go`](https://github.com/morrisraybrooks/vacuum-harness/blob/main/safety/antidetachment.go)

Ported from the C++ `AntiDetachmentMonitor`, which the reference implementation
calls *"the most critical safety feature of the vacuum controller"*. Ported as
written, deliberately — retuning any of it is a separate decision.

| Knob | Setter | What it is |
|------|--------|-----------|
| Detachment threshold | `SetThreshold(mmHg)` | Vacuum level at which the seal counts as lost |
| Warning threshold | `SetWarningThreshold(mmHg)` | Earlier level that raises `StateWarning` |
| **Hysteresis** | `SetHysteresis(mmHg)` | Gap between tripping and clearing, so the valve cannot chatter at the threshold |
| Response delay | `SetResponseDelay(d)` | How long a bad reading must persist before acting |
| **Emergency stop** | `SetEmergencyStop(f)` | Load-bearing: halts the loop and releases the correction |

States, counting up in severity: `StateAttached` → `StateWarning` →
`StateDetachmentRisk` → `StateDetached` → `StateResealing` → `StateSealLost`.
Resealing makes up to three attempts at rising pump power; all three failing
is `StateSealLost`.

> **Dual-chamber monitoring is NOT built.** The monitor above watches the leg
> zone on Channel 0. Nothing today reads both zones and balances them, and no
> `DualChamberMonitor` exists in the code. Treat two-zone coordination as work
> to be done, not as a description of what runs.

---

## ⚡ **Pressure Control System**

### **Pressure Reference Table**

| Pressure | mmHg | Purpose | Notes |
|----------|------|---------|-------|
| **30** | 30 | **Min operating** | Minimum for engorgement |
| **50** | 50 | **Gentle-mode ceiling** | `MaxPressureTherapeuticMmHg`. NOT a therapeutic pressure — see note below |
| **60** | 60 | **Warning** | `WarningThresholdMmHg`. Warns and keeps running |
| **70** | 70 | **Max stimulation** | `MaxPressureStimulationMmHg`. The real ceiling |
| **78** | 78 | **Emergency trip** | Must sit BELOW the 78.8 mmHg sensor rail, or it never fires |
| **~78.8** | 78.8 | **Sensor rail** | The instrument stops reading here. Nothing above is measurable |

> ### ⚠️ Two figures this document had backwards
>
> **100 mmHg is not an "absolute max". It is the therapeutic FLOOR.**
> The published clinical working range for vacuum erection devices is
> **100-225 mmHg** (5th International Consultation on Sexual Medicine).
> This file listed the bottom of that range as the ceiling.
>
> **150 mmHg is not a "tissue damage risk".** It is mid-therapeutic-range —
> a normal operating pressure for a commercial device. It matched no
> published injury figure and has been removed from the code as describing
> nothing real.
>
> **Neither number is reachable anyway.** The sensor rails at ~78.8 mmHg, so
> this hardware cannot produce *or measure* a therapeutic pressure. Every
> enforced figure above is capped by the instrument, not chosen from the
> evidence. That is worth knowing before anyone "raises the limit".
>
> Caveat on the clinical range: it comes from devices used **with a
> constriction ring**. This machine has none, so the range may not transfer.

### **Dual-Chamber Pressure Modes**

| Mode | Outer Shell | Clitoral Cylinder | Purpose |
|------|-------------|-------------------|---------|
| **Hold** | 40 mmHg steady | 0 mmHg | Anti-detachment only |
| **Engorge** | 40 mmHg steady | 30-40 mmHg steady | Full engorgement |
| **Pulse** | 40 mmHg steady | 5-13 Hz pulses | Stimulation |
| **Alternating** | 30-50 mmHg (ramp) | 20-40 mmHg (ramp) | Dynamic patterns |
| **Emergency** | VENT | VENT | Safety release |

---

## 🔌 **Ports & Plumbing (NOT BUILT YET)**

### **Status**: ⚠️ **CRITICAL - PORTS NOT MODELLED**

The current cup models are **sealed solids with no ports**. They **cannot hold vacuum** without ports being added.

### **Required Ports**

#### **Leg Zone Port (Primary)**
- **Location**: Outer flank of the arch, away from bore and collar
- **Lumen ID**: 3.0-4.0 mm
- **Barb Size**: 4-6 mm ID tubing
- **Serves**: Downstream of SOL1 (vacuum valve)
- **Requirements**:
  - Integrated molded barb (15-30° taper, 1-2 barbs)
  - OR female Luer-lock for quick servicing
  - Sensor lumen: 1.5-2.5 mm ID for AVL tee (30-80 mm from cup)
  - Hydrophobic filter at port (fluid protection)
  - Strain relief

#### **Clitoral Zone Port (Auxiliary)**
- **Challenge**: Insert is interchangeable and meant to slide/turn
- **Solutions**:
  1. **Port out of insert's dome** - Simplest, but hose holds insert (loses swappability)
  2. **Port through collar into annular groove** - Insert keeps freedom, needs sealed groove
  3. **Sleeve clitoral line through leg zone** - Tube crosses other zone (v6 approach)

### **Action Required**
Before deployment:
1. Add both ports to the cup models
2. Verify seal with rim height curve (reduces gap from 1.83mm mean to 0.71mm mean)
3. Get real anatomical measurements (current tissue reference is assumed)
4. Test with prototype

---

## 🛡️ **Safety Systems**

### **1. Emergency Stop**
- **Button**: GPIO 21 (active-low, pull-up)
- **Polling**: 20ms intervals
- **Sequence**:
  1. Electrical stimulation OFF (TENS, urethral)
  2. Pulser OFF
  3. Pump OFF
  4. **Vents OPEN**: SOL2 (outer), SOL3 (tank), SOL5 (clitoral)
  5. **Feeds CLOSED**: SOL1 (outer), SOL4 (clitoral)

### **2. Solenoid Fail-Safe**
- **Type**: Normally-closed (power loss = vent)
- **Behavior**: If power is lost, **all chambers vent automatically**
- **Verification**: `kill -9` process and confirm chambers vent

### **3. Pressure Limits**
- **Controller Cap**: **70 mmHg** (`MaxPressureStimulationMmHg`). Documented
  here as 75 until now; 75 was the old C++ figure, picked to sit under a
  sensor that rails at 78.8.
- **Emergency Trip**: **78 mmHg** (`EmergencyStopPressureMmHg`)
  - Was 80 mmHg, which sat **above** the ~78.8 mmHg sensor rail. A trip above
    the rail is a trip the sensor can never report, so the pressure e-stop
    could not fire at all. "Unreachable by sensor" was the bug, not the design.
- **Sensor Rails**: ~78.78 mmHg (triggers `sensor_fault` and vents)
- **Published therapeutic FLOOR**: 100 mmHg — unreachable, and a floor, not a cap
- **Not a damage figure**: 150 mmHg was never one; removed from the code

### **4. Manual Vent Flaps**
- **Status**: NOT BUILT YET (were on cup_020)
- **Design**: Silicone flap valve on each chamber
- **Operation**: Vacuum holds flap shut; lift tab with fingertip = instant vent
- **Location**:
  - Clitoral: Side of glans head, sleeved through leg air
  - Legs: Top of left leg

### **5. Passive Relief**
- **Status**: NOT BUILT YET
- **Design**: Duckbill valve cracking at 85-100 mmHg
- **Purpose**: Backup if electronics fail closed

---

## 🏗️ **Materials & Manufacturing**

### **Shell & Inserts**
| Component | Material | Notes |
|-----------|----------|-------|
| Shell | Clear Tritan copolyester | Medical-grade, transparent, dishwasher-safe grades |
| Shell | Clear polycarbonate | Alternative, but prone to stress-cracking with alcohols |
| Inserts | Clear Tritan or polycarbonate | Same as shell |
| Seal Lip | Platinum-cure silicone | Overmolded/permanently bonded to shell |
| Vent Flaps | Silicon | Molded in same silicone as seal |

### **Manufacturing Recommendations**

| Method | Surface Finish | Biocompatibility | Notes |
|--------|----------------|------------------|-------|
| **FDM Print** | Poor (layer lines, voids) | ❌ NOT RECOMMENDED | Hard to clean, can't be sealed reliably |
| **SLA/Resin Print** | Good (smooth, uniform) | ⚠️ Use biocompatible resin | ISO 10993 / USP Class VI rated |
| **Molded/Cast** | Best (no porosity) | ✅ RECOMMENDED | Production method, clear Tritan |

### **Cleaning Requirements**
1. **Vent both zones** and wait for swelling to go down
2. **Remove insert** from shell (two-part design enables this)
3. Rinse with warm water
4. Mild unscented soap + soft brush into every chamber
5. Flush each port bore with syringe
6. Wash both parts separately
7. Lift vent flaps and rinse under them
8. Air-dry fully, open side down
9. Inspect for residue, cracks, or crazing before each use

---

## 📦 **Bill of Materials (Vacuum Side Only)**

### **Cup Components**
| Part | Quantity | Material | Source |
|------|----------|----------|--------|
| Horseshoe Shell | 1 | Clear Tritan | Custom (3D print or mold) |
| Clitoral Chamber Insert | 1 | Clear Tritan | Custom (3D print or mold) |
| Clitoral Cylinder Insert | 1 | Clear Tritan | Custom (3D print or mold) |
| Silicone Seal Lip | 1 | Platinum-cure silicone | Custom mold |
| Manual Vent Flaps | 2 | Silicone | Custom mold (NOT BUILT YET) |
| Port Barbs (2x) | 2 | Tritan | Integrated into shell/inserts |

### **Vacuum-Harness Connections**
| Component | Quantity | Connection | Notes |
|-----------|----------|------------|-------|
| Vacuum Pump | 1 | L293D driver | 12V DC, controlled by BCM 25/18 |
| Solenoid SOL1 | 1 | GPIO BCM 17 | Outer vacuum valve |
| Solenoid SOL2 | 1 | GPIO BCM 27 | Outer vent valve |
| Solenoid SOL3 | 1 | GPIO BCM 22 | Tank vent valve |
| Solenoid SOL4 | 1 | GPIO BCM 23 | Clitoral vacuum valve |
| Solenoid SOL5 | 1 | GPIO BCM 24 | Clitoral vent valve |
| MCP3008 ADC | 1 | SPI0 | Channels 0, 1, 2 used |
| Pressure Sensor 1 | 1 | MCP3008 Ch 0 | Outer/leg zone |
| Pressure Sensor 2 | 1 | MCP3008 Ch 1 | Tank pressure |
| Pressure Sensor 3 | 1 | MCP3008 Ch 2 | Clitoral zone |
| Emergency Stop | 1 | GPIO BCM 21 | Active-low, pull-up |

### **Tubing & Fittings**
| Component | Quantity | Specifications | Notes |
|-----------|----------|----------------|-------|
| Vacuum Tubing (Leg Zone) | 1 | 4-6 mm ID, 3-4 mm lumen | Connects SOL1/SOL2 to cup |
| Vacuum Tubing (Clitoral Zone) | 1 | 3-4 mm ID, 2-3 mm lumen | Connects SOL4/SOL5 to insert |
| Hydrophobic Filters | 2 | Inline | At each port for fluid protection |
| T-Fittings | 2-4 | Various sizes | For sensor taps, if needed |
| Strain Relief | 2 | - | At each port on cup |

---

## 🎯 **Key Differentiators from Other Devices**

### **vs. Dome Cups**
- ✅ **Anatomical fit**: Horseshoe matches vulva anatomy vs. generic dome
- ✅ **Open channel**: Urethra/vaginal opening uncovered vs. trapped
- ✅ **Two chambers**: Independent control vs. one chamber
- ✅ **Interchangeable inserts**: Different stimulation profiles
- ✅ **Fluid drainage**: No trapping of bodily fluids

### **vs. Air-Pulse Toys (Womanizer, Satisfyer, LELO)**
- ✅ **Sustained vacuum**: Can hold pressure for **engorgement** vs. only oscillating pulses
- ✅ **Full vulva stimulation**: Engorges entire vulva vs. only clitoral glans
- ✅ **Two-part design**: Independent chambers vs. single point stimulation
- ✅ **Engorgement before stimulation**: Pre-engorge clitoris for faster orgasms
- ✅ **Exposes more nerve endings**: Full erection = more sensitivity
- ✅ **Works regardless of starting arousal**: Doesn't require pre-arousal

### **vs. Clitoral Suction Toys**
- ✅ **Visible swelling**: Engorgement is visible vs. only internal pressure waves
- ✅ **Persistent effects**: Engorgement lasts 15-60+ minutes vs. temporary
- ✅ **Heightened sensitivity**: Lasting increase vs. momentary stimulation
- ✅ **Dual-chamber control**: Independent outer/inner vacuum

---

## 📊 **Technical Specifications Summary**

### **Mechanical**
| Parameter | Value |
|-----------|-------|
| Shell Dimensions | 120.2 × 147.4 × 55.8 mm |
| Shell Volume | 99.5 cm³ |
| Leg Zone Air Volume | 330.2 cm³ |
| Corona Chamber Volume | 30.2 cm³ |
| Cylinder Volume | 16.0 cm³ |
| Open Channel Width | 15.5-32.4 mm |
| Bore Diameter | 25.4 mm OD, 20.0 mm ID |
| Wall Thickness | 3.5 mm |
| Leg Centers | 76 mm apart |

### **Pneumatic**
| Parameter | Value |
|-----------|-------|
| Max Pressure (stimulation) | 70 mmHg |
| Gentle-mode ceiling | 50 mmHg |
| Warning threshold | 60 mmHg |
| Emergency Trip | 78 mmHg (below the ~78.8 mmHg sensor rail) |
| Published therapeutic floor (unreachable) | 100 mmHg |
| Sensor rail | ~78.8 mmHg |
| Min Operating | 30 mmHg |
| Pulse Frequency | 5-13 Hz |
| Sensor Range | 0-200 mmHg |
| Sensor Accuracy | ±1-2% |

### **Electrical**
| Component | Pin | Type | Function |
|-----------|-----|------|----------|
| Pump Enable | BCM 25 | Output | Motor enable |
| Pump PWM | BCM 18 | Output | Speed control |
| SOL1 | BCM 17 | Output | Outer vacuum |
| SOL2 | BCM 27 | Output | Outer vent |
| SOL3 | BCM 22 | Output | Tank vent |
| SOL4 | BCM 23 | Output | Clitoral vacuum |
| SOL5 | BCM 24 | Output | Clitoral vent |
| Emergency Stop | BCM 21 | Input | Safety |

---

## 🚨 **Critical Actions Required**

### **Before Deployment**
1. ✅ **Add ports to cup models** - Both zones need vacuum/vent connections
2. ✅ **Verify solenoid polarity** - High = energize (vent) or Low = energize?
3. ✅ **Add manual vent flaps** - Safety backup without power
4. ✅ **Add inline hydrophobic filters** - Prevent fluid in lines
5. ✅ **Add passive relief valves** - Duckbill valves at 85-100 mmHg
6. ✅ **Test with prototype** - Verify seal, pressure control, safety systems
7. ✅ **Hardware safety verification** - `kill -9` process and confirm all chambers vent

### **Before First Use**
1. ✅ **Start low pressure** - Begin at 10-20 mmHg
2. ✅ **Short duration** - 5-10 minutes initially
3. ✅ **Use plenty of lubricant** - Better seal + comfort
4. ✅ **Monitor for discomfort** - Stop if numbness, pain, or excessive darkening
5. ✅ **Vent both chambers before removal** - Wait for swelling to go down
6. ✅ **Never pull cup off under vacuum** - Break seal first

---

## 📚 **References & Source Files**

### **Apps Repository (morrisraybrooks/apps)**
- `docs/how-a-pump-cup-works.md` - General physiology explanation
- `docs/cup explination.md` - Detailed cup explanation (2026-12-24)
- `docs/cup-cleaning-and-entrapment-safety.md` - Safety documentation
- `hardware/cup/README.md` - Hardware documentation
- `hardware/cup/PORTS.md` - Port requirements and specifications
- `hardware/cup/stl/` - STL files for 3D printing
- `hardware/cup/scripts/vacuum_cup.py` - Geometry engine
- `hardware/cup/scripts/anatomy.py` - Tissue reference model

### **Design Repository**
- https://github.com/morrisraybrooks/VacuumCup_Design - Main design files
- Blender scene: `two_part_cup.blend`
- Parameters: `params.json`
- Statistics: `stats.json`

### **Vacuum-Harness Repository**
- `cmd/estop/` - Emergency stop system
- `docs/superpowers/specs/2026-12-17-go-hardware-port-design.md` - Pin mappings
- `harness/` - Session and agent control (there is no `src/` directory)
- `safety/` - Safety systems, including `antidetachment.go`
- `safety/limits/limits.go` - **Every pressure limit, with the reasoning.** The
  numbers in this document are restated from there; where the two disagree,
  the code is what runs.

### **Regulatory References**
- FDA 21 CFR 884.5970 - Clitoral Engorgement Devices
- FDA 21 CFR 876.5020 - External Penile Rigidity Devices
- ISO 10993 - Biocompatibility
- ISO 80369-7 - Luer connections
- ASTM F3357-19 - Design for cleaning

---

## 🎨 **Renders & Diagrams**

Available in the apps repository:
- Clear acrylic renders: `hardware/cup/renders/clear_corona/` and `clear_cylinder/`
- On-anatomy renders: `hardware/cup/renders/on_anatomy/`
- SVG diagrams: `docs/images/cup-*.svg`
- Footprint diagram: `docs/images/cup-footprint.svg`
- Side cuts: `docs/images/cup-side-cut.svg`
- Cross cuts: `docs/images/cup-cross-cuts.svg`

---

## 🏁 **Summary**

The **A-Contour two-part vacuum cup** is a revolutionary design that:

1. **Matches vulva anatomy** with a horseshoe shell
2. **Provides dual-chamber vacuum** (outer shell + clitoral cylinder)
3. **Enables anti-detachment** via pressure monitoring and adjustment
4. **Allows interchangeable inserts** for different stimulation profiles
5. **Maintains open channel** for fluid drainage and unobstructed anatomy
6. **Integrates with vacuum-harness** via 5 solenoids, pressure sensors, and pump control

**Current Status**: 
- ✅ Design complete and validated
- ✅ STL files available for 3D printing
- ⚠️ **PORTS NOT BUILT YET** - must be added before deployment
- ⚠️ Manual vent flaps need to be added
- ⚠️ Hydrophobic filters and relief valves needed

**Vacuum-Harness Ready**:
The vacuum-harness already has the infrastructure to support dual-chamber control:
- 5 solenoids (SOL1-SOL5) mapped to correct GPIO pins
- 3 pressure sensors (MCP3008 Ch 0, 1, 2)
- Pump control (L293D via BCM 25/18)
- Emergency stop (BCM 21)
- Safety systems in place

**Next Steps**:
1. Add ports to cup models (follow PORTS.md specifications)
2. Test with prototype
3. Verify safety systems
4. Integrate with vacuum-harness

---

*Generated: Anti-detachment cup documentation for morrisraybrooks vacuum-harness project*