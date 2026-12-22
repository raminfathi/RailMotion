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

// ComputeInstantEnergy محاسبه دقیق مصرف سوخت دیزل (با منحنی BSFC، بار کمکی و Idle)
// یا انرژی الکتریکی (با ترمز احیایی)
func ComputeInstantEnergy(
	train domain.TrainConsist,
	teKgf float64,
	brakeForceKgf float64,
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
	// ترمز احیایی در سرعت بالاتر از 8 km/h (~2.22 m/s) فعال است
	if brakeForceKgf > 0 && vMs > 2.22 && ep.RegenEfficiency > 0 {
		mechBrakePowerKW := (brakeForceKgf * GravityMS2 * vMs) / 1000.0
		// معمولاً ~65% نیروی ترمز سرویس توسط موتور برقی (الکتردینامیک) تامین می‌شود
		regenKW = mechBrakePowerKW * 0.65 * ep.RegenEfficiency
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
