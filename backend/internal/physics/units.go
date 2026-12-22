package physics

const (
	GravityMS2           = 9.80665   // شتاب ثقل استاندارد g (m/s^2)
	KmhPerMs             = 3.6       // ضریب تبدیل m/s به km/h
	KmhPerMsSquared      = 12.96     // 3.6^2 برای تبدیل v^2
	WattsPerHP           = 735.49875 // اسب بخار متریک: 75 kgf*m/s
	HPTractionFactorKmh  = 270.0     // 75 * 3.6 در فرمول K_T = 270 * eta * N_e * N_L
	HPTractionFactorMs   = 75.0      // 270 / 3.6 برای محاسبه T_E بر حسب kgf با v بر حسب m/s
	CurveResistNumerator = 700.0     // w_curve = 700 / R (kgf/ton)
	DefaultFuelDensity   = 0.84      // چگالی گازوئیل (kg/L)
	DefaultDieselCO2     = 2.68      // کیلوگرم CO2 به ازای هر لیتر گازوئیل
)

func KmhToMs(vKmh float64) float64 {
	return vKmh / KmhPerMs
}

func MsToKmh(vMs float64) float64 {
	return vMs * KmhPerMs
}

// KgfToNewton تبدیل کیلوگرم-نیرو به نیوتن
func KgfToNewton(kgf float64) float64 {
	return kgf * GravityMS2
}

// NewtonToKgf تبدیل نیوتن به کیلوگرم-نیرو
func NewtonToKgf(n float64) float64 {
	return n / GravityMS2
}
