// cmd/vice/flightplaneditor_test.go
// Copyright(c) vice contributors, licensed under the GNU Public License, Version 3.
// SPDX: GPL-3.0-only

package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/AllenDang/cimgui-go/imgui"
	av "github.com/mmp/vice/aviation"
	"github.com/mmp/vice/client"
	"github.com/mmp/vice/sim"
)

func TestFPEditorAutoLookup(t *testing.T) {
	defer fpEditorClose()

	c := &client.ControlClient{}
	c.State.Tracks = map[av.ADSBCallsign]*sim.Track{
		"AAL123": {
			RadarTrack: av.RadarTrack{ADSBCallsign: "AAL123"},
			FlightPlan: &sim.FlightPlan{
				ACID: "AAL123", CID: "P12", AircraftType: "B738",
				DepartureAirport: "KBOS", ArrivalAirport: "KJFK",
				AssignedSquawk: 0o4321, Route: "ALPHA BRAVO",
			},
		},
		"AAL124": {
			RadarTrack: av.RadarTrack{ADSBCallsign: "AAL124"},
			FlightPlan: &sim.FlightPlan{
				ACID: "AAL124", CID: "P14", AircraftType: "B738",
				DepartureAirport: "KBOS", ArrivalAirport: "KJFK",
				AssignedSquawk: 0o4322, Route: "ALPHA BRAVO",
			},
		},
	}
	c.State.UnassociatedFlightPlans = []*sim.FlightPlan{
		{ACID: "UAL456", CID: "P13", AircraftType: "A320"},
	}

	// The lookup input must return changes on every character, not only on
	// Enter. EnterReturnsTrue suppresses the change return value.
	flags := fpEditorAIDInputFlags(true)
	if flags&imgui.InputTextFlagsEnterReturnsTrue != 0 {
		t.Error("AID lookup input still uses EnterReturnsTrue")
	}
	if flags&imgui.InputTextFlagsReadOnly != 0 {
		t.Error("AID lookup input is read-only")
	}

	// Typing an AID loads the plan as soon as the full ID is present, one
	// character at a time and with no Enter.
	for _, aid := range []string{"A", "AA", "AAL", "AAL1", "AAL12"} {
		flightPlanEditor = flightPlanEditorState{open: true, lookup: true, aid: aid}
		fpEditorUpdateLookup(c, &flightPlanEditor)
		if flightPlanEditor.loaded || flightPlanEditor.aid != aid {
			t.Errorf("partial lookup %q = loaded %v aid %q, want still typing",
				aid, flightPlanEditor.loaded, flightPlanEditor.aid)
		}
	}
	flightPlanEditor = flightPlanEditorState{open: true, lookup: true, aid: "aal123"}
	fpEditorUpdateLookup(c, &flightPlanEditor)
	if !flightPlanEditor.loaded || flightPlanEditor.acid != "AAL123" ||
		flightPlanEditor.bcn != "4321" || flightPlanEditor.routeText() != "ALPHA BRAVO" {
		t.Errorf("auto lookup did not load AAL123: loaded=%v acid=%q bcn=%q rte=%q",
			flightPlanEditor.loaded, flightPlanEditor.acid, flightPlanEditor.bcn, flightPlanEditor.rte)
	}

	// A prefix shared by two flight plans stays editable, including Backspace.
	for _, aid := range []string{"AAL1", "AAL12", "AAL1"} {
		flightPlanEditor = flightPlanEditorState{open: true, lookup: true, aid: aid}
		fpEditorUpdateLookup(c, &flightPlanEditor)
		if flightPlanEditor.loaded || flightPlanEditor.aid != aid {
			t.Errorf("shared-prefix lookup %q = loaded %v aid %q, want still typing",
				aid, flightPlanEditor.loaded, flightPlanEditor.aid)
		}
	}

	// An unknown partial ID stays in the box so Backspace and edits work.
	for _, aid := range []string{"ZZZ", "ZZ"} {
		flightPlanEditor = flightPlanEditorState{open: true, lookup: true, aid: aid}
		fpEditorUpdateLookup(c, &flightPlanEditor)
		if flightPlanEditor.loaded || flightPlanEditor.aid != aid {
			t.Errorf("unknown lookup %q = loaded %v aid %q, want editable text",
				aid, flightPlanEditor.loaded, flightPlanEditor.aid)
		}
	}

	// A plan that is not associated with a track is found too.
	flightPlanEditor = flightPlanEditorState{open: true, lookup: true, aid: "ual456"}
	fpEditorUpdateLookup(c, &flightPlanEditor)
	if !flightPlanEditor.loaded || flightPlanEditor.acid != "UAL456" {
		t.Errorf("auto lookup did not load UAL456: loaded=%v acid=%q",
			flightPlanEditor.loaded, flightPlanEditor.acid)
	}
}

func TestFPEditorErrorNamesUnknownFix(t *testing.T) {
	err := fmt.Errorf("unknown fix %q.", "NOPE")
	if got := fpEditorError(err); got == "a fix is not on the route." ||
		!strings.Contains(got, "NOPE") {
		t.Errorf("fpEditorError = %q, want it to name the unknown fix", got)
	}
}

func (e *flightPlanEditorState) routeText() string {
	return e.rte
}
