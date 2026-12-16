// sim/equipment.go
// Copyright(c) vice contributors, licensed under the GNU Public License, Version 3.
// SPDX: GPL-3.0-only

package sim

import "github.com/mmp/vice/aviation/db"

// EquipmentSuffixForType returns the FAA equipment suffix for an aircraft
// type. Jets that can fly in RVSM airspace get L (RNAV, GPS and RVSM); other
// aircraft get G (GPS). An unknown type gets no suffix.
func EquipmentSuffixForType(acType string) string {
	if db.DB == nil {
		return ""
	}
	perf, ok := db.DB.AircraftPerformance[acType]
	if !ok {
		return ""
	}
	if perf.Engine.AircraftType == "J" && perf.Ceiling >= 41000 {
		return "L"
	}
	return "G"
}

// FillMissingEquipmentSuffixes fills the suffix on flight plans saved before
// suffixes were added. It leaves a suffix that is already set alone.
func (s *Sim) FillMissingEquipmentSuffixes() {
	if s == nil {
		return
	}
	fill := func(fp *FlightPlan) {
		if fp != nil && fp.EquipmentSuffix == "" {
			fp.EquipmentSuffix = EquipmentSuffixForType(fp.AircraftType)
		}
	}
	for _, ac := range s.Aircraft {
		fill(ac.FlightPlan)
	}
	if s.STARSComputer != nil {
		for _, fp := range s.STARSComputer.FlightPlans {
			fill(fp)
		}
	}
}
