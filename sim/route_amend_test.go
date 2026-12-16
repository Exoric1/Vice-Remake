// sim/route_amend_test.go
// Copyright(c) vice contributors, licensed under the GNU Public License, Version 3.
// SPDX: GPL-3.0-only

package sim

import (
	"slices"
	"strings"
	"testing"
	"time"

	av "github.com/mmp/vice/aviation"
	"github.com/mmp/vice/aviation/db"
	"github.com/mmp/vice/math"
	"github.com/mmp/vice/nav"
	vrand "github.com/mmp/vice/rand"
)

func TestFlightPlanRouteWaypoints(t *testing.T) {
	oldDB := db.DB
	db.DB = &db.StaticDatabase{
		Airports: map[av.ICAOAirportCode]db.Airport{
			"KDEP": {Id: "KDEP", Location: math.Point2LL{0, 0}},
			"KARR": {Id: "KARR", Location: math.Point2LL{1, 0}},
		},
		Fixes: map[string]db.Fix{
			"ALPHA": {Id: "ALPHA", Location: math.Point2LL{0.2, 0}},
			"BRAVO": {Id: "BRAVO", Location: math.Point2LL{0.5, 0}},
		},
	}
	t.Cleanup(func() { db.DB = oldDB })

	s := NewTestSim(testLogger())
	s.State.Fixes = map[string]math.Point2LL{
		"CHARLIE": {0.8, 0},
	}
	ac := &Aircraft{Nav: nav.Nav{FlightState: nav.FlightState{
		NmPerLongitude:    60,
		MagneticVariation: 0,
	}}}
	fp := &FlightPlan{DepartureAirport: "KDEP", ArrivalAirport: "KARR", Route: "ALPHA"}

	// A completely new route, including a scenario fix not on the old route,
	// is accepted and resolved.
	wps, err := s.flightPlanRouteWaypoints(fp, ac, "BRAVO..CHARLIE")
	if err != nil {
		t.Fatalf("flightPlanRouteWaypoints: %v", err)
	}
	var got []string
	for _, wp := range wps {
		got = append(got, wp.Fix)
	}
	if want := []string{"BRAVO", "CHARLIE", "KARR"}; !slices.Equal(got, want) {
		t.Errorf("route waypoints = %v, want %v", got, want)
	}

	// An unknown fix is reported by name rather than as not being on the route.
	_, err = s.flightPlanRouteWaypoints(fp, ac, "BRAVO NOPE")
	if err == nil {
		t.Error("unknown fix was accepted")
	} else if !strings.Contains(err.Error(), `"NOPE"`) {
		t.Errorf("unknown fix error = %q, want it to name NOPE", err)
	}
	if _, err := s.flightPlanRouteWaypoints(fp, ac, "  "); err == nil {
		t.Error("empty route was accepted")
	}
}

func TestModifyFlightPlanAppliesToAircraft(t *testing.T) {
	oldDB := db.DB
	b738 := av.AircraftPerformance{ICAO: "B738", Ceiling: 41000}
	b738.Engine.AircraftType = "J"
	a320 := av.AircraftPerformance{ICAO: "A320", Ceiling: 41000}
	a320.Engine.AircraftType = "J"
	db.DB = &db.StaticDatabase{
		Airports: map[av.ICAOAirportCode]db.Airport{
			"KDEP": {Id: "KDEP", Location: math.Point2LL{0, 0}},
			"KARR": {Id: "KARR", Location: math.Point2LL{1, 0}},
		},
		Fixes: map[string]db.Fix{
			"ALPHA": {Id: "ALPHA", Location: math.Point2LL{0.2, 0}},
			"BRAVO": {Id: "BRAVO", Location: math.Point2LL{0.5, 0}},
		},
		AircraftPerformance: map[string]av.AircraftPerformance{"B738": b738, "A320": a320},
	}
	t.Cleanup(func() { db.DB = oldDB })

	s := NewTestSim(testLogger())
	s.STARSComputer = makeSTARSComputer("TEST")
	s.LocalCodePool = av.MakeLocalSquawkCodePool(av.LocalSquawkCodePoolSpecifier{})
	s.ERAMComputer = makeERAMComputer("ZNY", s.LocalCodePool)

	s.State.Fixes = map[string]math.Point2LL{
		"CHARLIE": {0.8, 0},
	}
	fp := &FlightPlan{
		ACID: "AAL123", PlanType: RemoteEnroute, AssignedSquawk: 0o2301,
		OwningTCW: "TEST", AircraftType: "B738", DepartureAirport: "KDEP",
		ArrivalAirport: "KARR", Route: "ALPHA",
	}
	ac := &Aircraft{
		ADSBCallsign: "AAL123", Squawk: 0o2301, Mode: av.TransponderModeAltitude,
		AircraftType: "B738", FlightPlan: fp,
		Nav: nav.Nav{
			FlightState: nav.FlightState{Altitude: 5000, IAS: 250, NmPerLongitude: 60},
			Rand:        vrand.Make(),
		},
	}
	ac.Nav.Perf = b738
	s.Aircraft["AAL123"] = ac

	var spec FlightPlanSpecifier
	spec.ApplyToAircraft.Set(true)
	spec.AircraftType.Set("A320")
	spec.EquipmentSuffix.Set("L")
	spec.CruiseSpeed.Set(450)
	spec.AssignedAltitude.Set(10000)
	spec.AssignedAltitudeQualifier.Set(PlainAltitude)
	spec.Route.Set("BRAVO CHARLIE")
	if err := s.ModifyFlightPlan("TEST", "AAL123", spec); err != nil {
		t.Fatalf("ModifyFlightPlan: %v", err)
	}

	if fp.AssignedSquawk != 0o2301 {
		t.Errorf("flight plan squawk = %s, amending route/type/speed/altitude must not change it", fp.AssignedSquawk)
	}
	if ac.Squawk != 0o2301 {
		t.Errorf("aircraft squawk = %s, amending route/type/speed/altitude must not change it", ac.Squawk)
	}
	if len(s.FutureSquawkChanges) != 0 {
		t.Error("amending route/type/speed/altitude queued a transponder change")
	}
	if ac.AircraftType != "A320" || ac.Nav.Perf.ICAO != "A320" {
		t.Errorf("aircraft type = %q, performance = %q, want A320", ac.AircraftType, ac.Nav.Perf.ICAO)
	}
	if ac.Nav.Speed.Assigned == nil {
		t.Error("no speed target was set")
	} else if got := ac.Nav.Speed.Assigned.Speed().IAS(ac.Nav.FlightState.Altitude); got <= 0 {
		t.Errorf("speed target = %.0f, want a positive IAS", got)
	}
	if ac.Nav.Altitude.Assigned == nil || *ac.Nav.Altitude.Assigned != 10000 {
		t.Errorf("assigned altitude = %v, want 10000", ac.Nav.Altitude.Assigned)
	}
	var route []string
	for _, wp := range ac.Nav.Waypoints {
		route = append(route, wp.Fix)
	}
	if want := []string{"BRAVO", "CHARLIE", "KARR"}; !slices.Equal(route, want) {
		t.Errorf("aircraft route = %v, want %v", route, want)
	}
}

func TestModifyFlightPlanSquawkTiming(t *testing.T) {
	s, fp, ac := makeSquawkAmendTestSim(t)

	// Amending only the route leaves the squawk alone and schedules nothing.
	var routeSpec FlightPlanSpecifier
	routeSpec.ApplyToAircraft.Set(true)
	routeSpec.Route.Set("BRAVO")
	if err := s.ModifyFlightPlan("TEST", "AAL123", routeSpec); err != nil {
		t.Fatalf("route ModifyFlightPlan: %v", err)
	}
	if fp.AssignedSquawk != 0o2301 || ac.Squawk != 0o2301 {
		t.Errorf("route amend changed squawk: flight plan %s, aircraft %s",
			fp.AssignedSquawk, ac.Squawk)
	}
	if len(s.FutureSquawkChanges) != 0 || len(ac.ControlTransmissions) != 0 {
		t.Errorf("route amend queued %d transponder changes and %d transmissions, want 0",
			len(s.FutureSquawkChanges), len(ac.ControlTransmissions))
	}

	// A squawk amend assigns the new code but the pilot changes it later.
	now := s.State.SimTime
	var squawkSpec FlightPlanSpecifier
	squawkSpec.ApplyToAircraft.Set(true)
	squawkSpec.SquawkAssignment.Set("4321")
	if err := s.ModifyFlightPlan("TEST", "AAL123", squawkSpec); err != nil {
		t.Fatalf("squawk ModifyFlightPlan: %v", err)
	}
	if fp.AssignedSquawk != 0o4321 {
		t.Errorf("flight plan squawk = %s, want 4321", fp.AssignedSquawk)
	}
	if ac.Squawk != 0o2301 {
		t.Errorf("aircraft changed squawk on its own at the amend: %s", ac.Squawk)
	}
	if len(ac.ControlTransmissions) != 1 || ac.ControlTransmissions[0].Commands != "SQ4321" {
		t.Errorf("pilot transmissions = %+v, want one SQ4321 tell/readback", ac.ControlTransmissions)
	}
	if len(s.FutureSquawkChanges) != 1 {
		t.Fatalf("queued %d transponder changes, want 1", len(s.FutureSquawkChanges))
	}
	change := s.FutureSquawkChanges[0]
	if change.ADSBCallsign != "AAL123" || change.Code != 0o4321 || !change.Time.After(now) {
		t.Errorf("queued change = %+v, want AAL123 to 4321 after %v", change, now)
	}

	// Another amend before the pilot changes squawk must not add a second one.
	var routeSpec2 FlightPlanSpecifier
	routeSpec2.ApplyToAircraft.Set(true)
	routeSpec2.Route.Set("ALPHA")
	if err := s.ModifyFlightPlan("TEST", "AAL123", routeSpec2); err != nil {
		t.Fatalf("second ModifyFlightPlan: %v", err)
	}
	if len(s.FutureSquawkChanges) != 1 || len(ac.ControlTransmissions) != 1 || ac.Squawk != 0o2301 {
		t.Errorf("second amend changed squawk timing: %d queued, %d transmissions, aircraft squawk %s",
			len(s.FutureSquawkChanges), len(ac.ControlTransmissions), ac.Squawk)
	}

	// The pilot's squawk changes once, after the amend's delay.
	s.State.SimTime = change.Time.Add(-time.Millisecond)
	s.processFutureSquawkChanges()
	if ac.Squawk != 0o2301 {
		t.Errorf("aircraft squawked %s before the delay elapsed", ac.Squawk)
	}
	s.State.SimTime = change.Time.Add(time.Millisecond)
	s.processFutureSquawkChanges()
	if ac.Squawk != 0o4321 || len(s.FutureSquawkChanges) != 0 {
		t.Errorf("after delay: aircraft squawk %s, %d changes left; want 4321, 0",
			ac.Squawk, len(s.FutureSquawkChanges))
	}

	// Another amend after the pilot has changed does not change it again.
	var speedSpec FlightPlanSpecifier
	speedSpec.ApplyToAircraft.Set(true)
	speedSpec.CruiseSpeed.Set(460)
	if err := s.ModifyFlightPlan("TEST", "AAL123", speedSpec); err != nil {
		t.Fatalf("speed ModifyFlightPlan: %v", err)
	}
	if ac.Squawk != 0o4321 || len(s.FutureSquawkChanges) != 0 || len(ac.ControlTransmissions) != 1 {
		t.Errorf("later amend changed squawk: %s, %d queued, %d transmissions",
			ac.Squawk, len(s.FutureSquawkChanges), len(ac.ControlTransmissions))
	}
}

// A Recycle click changes the assigned code. Pressing Amend sends it to the
// aircraft once, after a pilot delay, and leaves it mismatched until then.
func TestModifyFlightPlanQueuedSquawkSendsOnAmend(t *testing.T) {
	s, fp, ac := makeSquawkAmendTestSim(t)

	var recycleSpec FlightPlanSpecifier
	recycleSpec.ReassignSquawk.Set(true)
	if err := s.ModifyFlightPlan("TEST", "AAL123", recycleSpec); err != nil {
		t.Fatalf("Recycle ModifyFlightPlan: %v", err)
	}
	newSquawk := fp.AssignedSquawk
	if newSquawk == 0 || newSquawk == 0o2301 {
		t.Fatalf("Recycle left assigned squawk at %s", newSquawk)
	}
	if ac.Squawk != 0o2301 || len(s.FutureSquawkChanges) != 0 || len(ac.ControlTransmissions) != 0 {
		t.Errorf("Recycle alone changed transponder: aircraft %s, %d queued, %d transmissions",
			ac.Squawk, len(s.FutureSquawkChanges), len(ac.ControlTransmissions))
	}

	now := s.State.SimTime
	var amendSpec FlightPlanSpecifier
	amendSpec.ApplyToAircraft.Set(true)
	amendSpec.ApplySquawkToAircraft.Set(true)
	if err := s.ModifyFlightPlan("TEST", "AAL123", amendSpec); err != nil {
		t.Fatalf("Amend ModifyFlightPlan: %v", err)
	}
	if ac.Squawk != 0o2301 {
		t.Errorf("Amend changed aircraft squawk immediately: %s", ac.Squawk)
	}
	wantCmd := "SQ" + newSquawk.String()
	if len(ac.ControlTransmissions) != 1 || ac.ControlTransmissions[0].Commands != wantCmd {
		t.Errorf("Amend transmissions = %+v, want one %s tell/readback", ac.ControlTransmissions, wantCmd)
	}
	if len(s.FutureSquawkChanges) != 1 {
		t.Fatalf("Amend queued %d transponder changes, want 1", len(s.FutureSquawkChanges))
	}
	change := s.FutureSquawkChanges[0]
	if change.ADSBCallsign != "AAL123" || change.Code != newSquawk || !change.Time.After(now) {
		t.Errorf("queued change = %+v, want AAL123 to %s after %v", change, newSquawk, now)
	}

	// A second Amend without a newly queued code must not send it again.
	var routeSpec FlightPlanSpecifier
	routeSpec.ApplyToAircraft.Set(true)
	routeSpec.Route.Set("BRAVO")
	if err := s.ModifyFlightPlan("TEST", "AAL123", routeSpec); err != nil {
		t.Fatalf("second Amend ModifyFlightPlan: %v", err)
	}
	if len(s.FutureSquawkChanges) != 1 || len(ac.ControlTransmissions) != 1 {
		t.Errorf("second Amend queued %d transponder changes and %d transmissions, want 1 each",
			len(s.FutureSquawkChanges), len(ac.ControlTransmissions))
	}

	s.State.SimTime = change.Time.Add(time.Millisecond)
	s.processFutureSquawkChanges()
	if ac.Squawk != newSquawk || fp.AssignedSquawk != ac.Squawk {
		t.Errorf("after delay: aircraft %s, assigned %s; want matching %s",
			ac.Squawk, fp.AssignedSquawk, newSquawk)
	}
}

// Changing DEST updates the flight plan and moves the aircraft's route to the
// new airport, dropping the old destination from the route.
func TestModifyFlightPlanChangesDestination(t *testing.T) {
	s, fp, ac := makeSquawkAmendTestSim(t)
	fp.ArrivalAirport = "KARR"
	fp.Route = "ALPHA..KARR"
	ac.ArrivalAirport = "KARR"
	ac.Nav.FlightState.ArrivalAirport = av.Waypoint{Fix: "KARR", Location: math.Point2LL{1, 0}}

	var spec FlightPlanSpecifier
	spec.ApplyToAircraft.Set(true)
	spec.ArrivalAirport.Set("KNEW")
	if err := s.ModifyFlightPlan("TEST", "AAL123", spec); err != nil {
		t.Fatalf("destination ModifyFlightPlan: %v", err)
	}
	if fp.ArrivalAirport != "KNEW" || ac.ArrivalAirport != "KNEW" {
		t.Errorf("destinations: flight plan %q, aircraft %q; want KNEW", fp.ArrivalAirport, ac.ArrivalAirport)
	}
	if ac.Nav.FlightState.ArrivalAirport.Fix != "KNEW" {
		t.Errorf("nav arrival airport = %q, want KNEW", ac.Nav.FlightState.ArrivalAirport.Fix)
	}
	if strings.Contains(strings.ToUpper(fp.Route), "KARR") {
		t.Errorf("flight plan route still has old destination: %q", fp.Route)
	}
	var route []string
	for _, wp := range ac.Nav.Waypoints {
		route = append(route, wp.Fix)
	}
	if want := []string{"ALPHA", "KNEW"}; !slices.Equal(route, want) {
		t.Errorf("aircraft route = %v, want %v", route, want)
	}
}

func makeSquawkAmendTestSim(t *testing.T) (*Sim, *FlightPlan, *Aircraft) {
	t.Helper()
	oldDB := db.DB
	b738 := av.AircraftPerformance{ICAO: "B738", Ceiling: 41000}
	b738.Engine.AircraftType = "J"
	db.DB = &db.StaticDatabase{
		Airports: map[av.ICAOAirportCode]db.Airport{
			"KDEP": {Id: "KDEP", Location: math.Point2LL{0, 0}},
			"KARR": {Id: "KARR", Location: math.Point2LL{1, 0}},
			"KNEW": {Id: "KNEW", Location: math.Point2LL{2, 0}},
		},
		Fixes: map[string]db.Fix{
			"ALPHA": {Id: "ALPHA", Location: math.Point2LL{0.2, 0}},
			"BRAVO": {Id: "BRAVO", Location: math.Point2LL{0.5, 0}},
		},
		AircraftPerformance: map[string]av.AircraftPerformance{"B738": b738},
	}
	t.Cleanup(func() { db.DB = oldDB })

	s := NewTestSim(testLogger())
	s.STARSComputer = makeSTARSComputer("TEST")
	s.LocalCodePool = av.MakeLocalSquawkCodePool(av.LocalSquawkCodePoolSpecifier{})
	s.ERAMComputer = makeERAMComputer("ZNY", s.LocalCodePool)
	if err := s.ERAMComputer.SquawkCodePool.Take(0o2301); err != nil {
		t.Fatal(err)
	}
	fp := &FlightPlan{
		ACID: "AAL123", PlanType: RemoteEnroute, AssignedSquawk: 0o2301,
		OwningTCW: "TEST", AircraftType: "B738", DepartureAirport: "KDEP",
		ArrivalAirport: "KARR", Route: "ALPHA",
	}
	ac := &Aircraft{
		ADSBCallsign: "AAL123", Squawk: 0o2301, Mode: av.TransponderModeAltitude,
		AircraftType: "B738", FlightPlan: fp,
		Nav: nav.Nav{
			FlightState: nav.FlightState{Altitude: 5000, IAS: 250, NmPerLongitude: 60},
			Rand:        vrand.Make(),
		},
	}
	ac.Nav.Perf = b738
	s.Aircraft["AAL123"] = ac
	return s, fp, ac
}

func TestEquipmentSuffixForType(t *testing.T) {
	oldDB := db.DB
	jet := av.AircraftPerformance{Ceiling: 41000}
	jet.Engine.AircraftType = "J"
	piston := av.AircraftPerformance{Ceiling: 14000}
	piston.Engine.AircraftType = "P"
	db.DB = &db.StaticDatabase{AircraftPerformance: map[string]av.AircraftPerformance{
		"A21N": jet,
		"C172": piston,
	}}
	t.Cleanup(func() { db.DB = oldDB })

	if got := EquipmentSuffixForType("A21N"); got != "L" {
		t.Errorf("A21N suffix = %q, want L", got)
	}
	if got := EquipmentSuffixForType("C172"); got != "G" {
		t.Errorf("C172 suffix = %q, want G", got)
	}
	if got := EquipmentSuffixForType("NOPE"); got != "" {
		t.Errorf("unknown type suffix = %q, want empty", got)
	}
}
