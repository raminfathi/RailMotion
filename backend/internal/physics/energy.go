package physics

import (
	"math"

	"github.com/raminfathi/railmotion/internal/domain"
)

// InstantEnergyStep خروجی لحظه‌ای مصرف سوخت و انرژی در هر گام زمانی
type InstantEnergyStep struct {
	PowerWheelKW      float64
	FuelRateLPH       float64
	FuelConsumedL     float64
	EnergyConsumedKWh float64
	EnergyRegenKWh    float64
}

// BrakeThermalWarningThresholdC دمای هشدار اشباع حرارتی ترمز بادی (کفشک/دیسک)
const BrakeThermalWarningThresholdC = 350.0

// SplitBrakingForce تفکیک نیروی کل ترمز به سهم ترمز دینامیکی (الکتردینامیک/رئوستاتیک/احیایی)
// و سهم ترمز مکانیکی/بادی (کفشکی/دیسکی).
func SplitBrakingForce(
	train domain.TrainConsist,
	totalBrakeKgf, vMs float64,
	isEmergency bool,
	env domain.EnvironmentConfig,
) (dynamicKgf, pneumaticKgf float64) {
	if totalBrakeKgf <= 0 {
		return 0, 0
	}
	// در ترمز اضطراری (EBI) یا سرعت بسیار پایین، ترمز مکانیکی-بادی کل بار را تحمل می‌کند
	if isEmergency || vMs <= 0.55 {
		return 0, totalBrakeKgf
	}

	loco := train.Locomotive
	numLocos := float64(train.NumLocomotives)

	// ضریب محوشدگی ترمز دینامیکی بین 2 تا 8 km/h (0.55 تا 2.22 m/s)
	fade := 1.0
	if vMs < 2.22 {
		fade = (vMs - 0.55) / (2.22 - 0.55)
		if fade < 0 {
			fade = 0
		}
	}

	var availDyn float64
	if loco.MaxDynamicBrakeKgf > 0 || loco.MaxDynamicBrakeKW > 0 {
		maxForce := loco.MaxDynamicBrakeKgf * numLocos
		if maxForce <= 0 {
			maxForce = math.Inf(1)
		}
		maxPowerForce := math.Inf(1)
		if loco.MaxDynamicBrakeKW > 0 {
			maxPowerForce = (loco.MaxDynamicBrakeKW * numLocos * 1000.0) / (GravityMS2 * vMs)
		}
		availDyn = math.Min(maxForce, maxPowerForce) * fade
	} else if loco.Propulsion == domain.PropulsionElectric && loco.ElectricProfile != nil {
		// Fallback برای تست‌های بدون مشخصه MaxDynamicBrake
		availDyn = totalBrakeKgf * 0.65 * fade
	}

	if availDyn <= 0 {
		return 0, totalBrakeKgf
	}

	// محدودیت چسبندگی محورهای محرک در ترمز دینامیکی
	adhCap := AdhesionForceLimitKgf(train, MsToKmh(vMs), env) * 0.85
	if adhCap > 0 && availDyn > adhCap {
		availDyn = adhCap
	}

	dynamicKgf = math.Min(totalBrakeKgf, availDyn)
	pneumaticKgf = math.Max(0, totalBrakeKgf-dynamicKgf)
	return dynamicKgf, pneumaticKgf
}

// BrakeThermalStep انتگرال‌گیری تحلیلی-نمایی دقیق معادله حرارتی ترمز بادی در گام dtS
// C_th * dT/dt = P_friction - H(v) * (T - T_amb)
func BrakeThermalStep(
	currentTempC float64,
	pneumaticBrakeKgf float64,
	vMs float64,
	dtS float64,
	totalAxles int,
	ambientTempC float64,
) (nextTempC float64, heatMJ float64) {
	if totalAxles <= 0 {
		totalAxles = 4
	}
	vPos := math.Max(0, vMs)
	fricPowerW := math.Max(0, pneumaticBrakeKgf) * GravityMS2 * vPos
	heatMJ = (fricPowerW * dtS) / 1e6

	// ظرفیت حرارتی معادل دیسک/کفشک و چرخ (~32 kJ/K به ازای هر محور)
	cTh := float64(totalAxles) * 32000.0
	// ضریب خنک‌کاری همرفتی وابسته به سرعت جریان هوا (W/K به ازای هر محور)
	hTotal := float64(totalAxles) * (18.0 + 3.2*vPos)

	if hTotal <= 1e-6 || dtS <= 0 {
		return currentTempC, heatMJ
	}

	tEq := ambientTempC + fricPowerW/hTotal
	decay := math.Exp(-(hTotal / cTh) * dtS)
	nextTempC = tEq + (currentTempC-tEq)*decay
	if nextTempC < ambientTempC {
		nextTempC = ambientTempC
	}
	return nextTempC, heatMJ
}

// ComputeInstantEnergy محاسبه دقیق مصرف سوخت دیزل (با منحنی BSFC، بار کمکی و Idle)
// یا انرژی الکتریکی (با ترمز احیایی)
func ComputeInstantEnergy(
	train domain.TrainConsist,
	teKgf float64,
	brakeForceKgf float64,
	vMs float64,
	dtS float64,
) InstantEnergyStep {
	dynKgf, _ := SplitBrakingForce(train, brakeForceKgf, vMs, false, domain.EnvironmentConfig{})
	return ComputeInstantEnergyWithDynamic(train, teKgf, dynKgf, vMs, dtS)
}

// ComputeInstantEnergyWithDynamic نسخه دقیق‌تر با ورودی مستقیم نیروی ترمز دینامیکی محاسبه‌شده
func ComputeInstantEnergyWithDynamic(
	train domain.TrainConsist,
	teKgf float64,
	dynamicBrakeKgf float64,
	vMs float64,
	dtS float64,
) InstantEnergyStep {
	loco := train.Locomotive
	numLocos := float64(train.NumLocomotives)
	dtHours := dtS / 3600.0

	// توان چرخ (کیلووات): P_wheel = T_E(kgf) * g * v(m/s) / 1000
	powerWheelKW := (teKgf * GravityMS2 * math.Max(0, vMs)) / 1000.0

	if loco.Propulsion == domain.PropulsionDieselElectric {
		dp := loco.DieselProfile
		if dp == nil {
			dp = &domain.DieselFuelProfile{
				BSFCOptimalGPerKWh: 208.0,
				BSFCIdleLowGPerKWh: 255.0,
				IdleFuelLPH:        18.0,
				AuxPowerKW:         45.0,
				FuelDensityKgPerL:  DefaultFuelDensity,
				CO2KgPerLiter:      DefaultDieselCO2,
			}
		}
		density := dp.FuelDensityKgPerL
		if density <= 0 {
			density = DefaultFuelDensity
		}
		eta := loco.TransmissionEff
		if eta <= 0 {
			eta = 0.83
		}

		// توان نامی موتور دیزل کل لکوموتیوها بر حسب kW
		ratedPowerKW := (loco.EnginePowerHP * WattsPerHP / 1000.0) * numLocos
		// توان تولیدی موتور دیزل: کشش / راندمان + بار کمکی (HEP/کمپرسور/خنک‌کاری)
		enginePowerKW := (powerWheelKW / eta) + (dp.AuxPowerKW * numLocos)
		if enginePowerKW > ratedPowerKW*1.02 {
			enginePowerKW = ratedPowerKW * 1.02
		}

		loadFactor := 0.0
		if ratedPowerKW > 0 {
			loadFactor = math.Min(1.0, math.Max(0.0, enginePowerKW/ratedPowerKW))
		}

		// منحنی واقعی BSFC (g/kWh): در بار بهینه ~0.8 کمترین مصرف، در بار پایین افزایش می‌یابد
		bsfc := computeBSFC(loadFactor, dp.BSFCOptimalGPerKWh, dp.BSFCIdleLowGPerKWh)

		fuelLPH := dp.IdleFuelLPH * numLocos
		if teKgf > 1.0 || dp.AuxPowerKW > 0 {
			activeLPH := (enginePowerKW * bsfc) / (1000.0 * density)
			if activeLPH > fuelLPH {
				fuelLPH = activeLPH
			}
		}

		return InstantEnergyStep{
			PowerWheelKW:  powerWheelKW,
			FuelRateLPH:   fuelLPH,
			FuelConsumedL: fuelLPH * dtHours,
		}
	}

	// حالت برقی (Electric / EMU) با قابلیت ترمز احیایی (Regenerative Braking)
	ep := loco.ElectricProfile
	if ep == nil {
		ep = &domain.ElectricEnergyProfile{
			CatenaryEfficiency: 0.88,
			RegenEfficiency:    0.72,
			MaxRegenPowerKW:    3500.0,
			AuxPowerKW:         60.0,
			CO2KgPerKWh:        0.45,
		}
	}

	consumedKW := ep.AuxPowerKW * numLocos
	if teKgf > 0 {
		consumedKW += powerWheelKW / math.Max(0.5, ep.CatenaryEfficiency)
	}

	regenKW := 0.0
	// ترمز احیایی بر اساس سهم واقعی ترمز دینامیکی (در سرعت بالاتر از 2 km/h)
	if dynamicBrakeKgf > 0 && vMs > 0.55 && ep.RegenEfficiency > 0 {
		dynBrakePowerKW := (dynamicBrakeKgf * GravityMS2 * vMs) / 1000.0
		regenKW = dynBrakePowerKW * ep.RegenEfficiency
		maxRegen := ep.MaxRegenPowerKW * numLocos
		if maxRegen > 0 && regenKW > maxRegen {
			regenKW = maxRegen
		}
	}

	return InstantEnergyStep{
		PowerWheelKW:      powerWheelKW,
		EnergyConsumedKWh: consumedKW * dtHours,
		EnergyRegenKWh:    regenKW * dtHours,
	}
}

// computeBSFC مدل‌سازی منحنی BSFC بر حسب ضریب بار موتور (loadFactor in [0,1])
// حداقل مقدار در lambda = 0.80 رخ می‌دهد و در بار کم به سمت bsfcLow میل می‌کند.
func computeBSFC(loadFactor, bsfcOpt, bsfcLow float64) float64 {
	if bsfcOpt <= 0 {
		bsfcOpt = 208.0
	}
	if bsfcLow <= bsfcOpt {
		bsfcLow = bsfcOpt + 45.0
	}
	optLoad := 0.80
	diff := loadFactor - optLoad
	// سهمی متناسب‌شده با مقدار مرجع در بار 0
	k := (bsfcLow - bsfcOpt) / (optLoad * optLoad)
	return bsfcOpt + k*diff*diff
}
