// stars/markers_test.go
// Copyright(c) vice contributors, licensed under the GNU Public License, Version 3.
// SPDX: GPL-3.0-only

package stars

import (
	"strings"
	"testing"
	"time"

	av "github.com/mmp/vice/aviation"
	"github.com/mmp/vice/aviation/db"
	"github.com/mmp/vice/client"
	"github.com/mmp/vice/math"
	"github.com/mmp/vice/scope"
	"github.com/mmp/vice/sim"
)

func TestMarkersTopDownAndLastTx(t *testing.T) {
	db.InitDB()
	InitCommands()
	scope.ClearTransmissions()
	defer scope.ClearTransmissions()

	ctx := &scope.Context{
		Client:              &client.ControlClient{},
		InterpolatedSimTime: sim.NewSimTime(time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)),
		FacilityAdaptation:  &sim.FacilityAdaptation{},
	}
	ctx.Client.State.Airports = map[av.ICAOAirportCode]*av.Airport{}
	ctx.Client.State.Fixes = map[string]math.Point2LL{
		"TESTF":  {-71, 42},
		"OTHERF": {-70, 41},
	}

	sp := &Scope{prefSet: &PreferenceSet{}}

	status, err := sp.executeSTARSCommand(ctx, ".MARKER TESTF OTHERF")
	if err != nil {
		t.Fatalf(".MARKER: %v", err)
	}
	if len(sp.markers) != 2 || sp.markers[0].Name != "TESTF" || sp.markers[1].Name != "OTHERF" {
		t.Errorf(".MARKER markers: %+v output %q", sp.markers, status.Output)
	}
	if sp.markers[0].Location != (math.Point2LL{-71, 42}) {
		t.Errorf("marker location: %v", sp.markers[0].Location)
	}

	// Repeating a marker removes it.
	if _, err := sp.executeSTARSCommand(ctx, ".MARKER TESTF"); err != nil {
		t.Fatalf(".MARKER remove: %v", err)
	}
	if len(sp.markers) != 1 || sp.markers[0].Name != "OTHERF" {
		t.Errorf("marker was not removed: %+v", sp.markers)
	}

	// .FF is an alias and .NOMARKERS clears both markers and .find.
	if _, err := sp.executeSTARSCommand(ctx, ".FF TESTF"); err != nil {
		t.Fatalf(".FF: %v", err)
	}
	if len(sp.markers) != 2 {
		t.Errorf(".FF did not add marker: %+v", sp.markers)
	}
	if _, err := sp.executeSTARSCommand(ctx, ".FIND TESTF"); err != nil {
		t.Fatalf(".FIND: %v", err)
	}
	if _, err := sp.executeSTARSCommand(ctx, ".NOMARKERS"); err != nil {
		t.Fatalf(".NOMARKERS: %v", err)
	}
	if len(sp.markers) != 0 || sp.findActive {
		t.Errorf(".NOMARKERS left state: markers %+v find %v", sp.markers, sp.findActive)
	}

	// Unknown fixes are rejected without changing existing markers.
	if _, err := sp.executeSTARSCommand(ctx, ".MARKER TESTF"); err != nil {
		t.Fatalf(".MARKER TESTF: %v", err)
	}
	if _, err := sp.executeSTARSCommand(ctx, ".MARKER ZZZZZ"); err == nil ||
		!strings.Contains(err.Error(), "FIX NOT FOUND: ZZZZZ") {
		t.Errorf(".MARKER ZZZZZ: got %v", err)
	}
	if len(sp.markers) != 1 {
		t.Errorf("unknown fix changed markers: %+v", sp.markers)
	}

	// Top-down mode toggles.
	if status, err := sp.executeSTARSCommand(ctx, ".TDM"); err != nil || !sp.TopDownMode ||
		!strings.Contains(status.Output, "ON") {
		t.Errorf(".TDM ON: topdown %v output %q err %v", sp.TopDownMode, status.Output, err)
	}
	if _, err := sp.executeSTARSCommand(ctx, ".TDM"); err != nil || sp.TopDownMode {
		t.Errorf(".TDM OFF: topdown %v err %v", sp.TopDownMode, err)
	}

	// .LASTTX lists stations that transmitted in the last minute.
	scope.RecordTransmission("AAL123", time.Now().Add(-10*time.Second))
	scope.RecordTransmission("UAL456", time.Now().Add(-90*time.Second))
	status, err = sp.executeSTARSCommand(ctx, ".LASTTX")
	if err != nil {
		t.Fatalf(".LASTTX: %v", err)
	}
	if status.Output != "LAST TX: AAL123" {
		t.Errorf(".LASTTX output: %q", status.Output)
	}

	// Chat box dot commands dispatch to the last scope context.
	sp.lastCtx = *ctx
	sp.hasLastCtx = true
	out, err := sp.ExecuteChatCommand(".LASTTX")
	if err != nil || out != "LAST TX: AAL123" {
		t.Errorf("ExecuteChatCommand(.LASTTX): out %q err %v", out, err)
	}
}
