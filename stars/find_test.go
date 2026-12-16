// stars/find_test.go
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
	"github.com/mmp/vice/platform"
	"github.com/mmp/vice/scope"
	"github.com/mmp/vice/sim"
)

func TestFindCommand(t *testing.T) {
	db.InitDB()
	InitCommands()

	now := sim.NewSimTime(time.Date(2026, 9, 25, 12, 0, 0, 0, time.UTC))
	ctx := &scope.Context{
		Client:              &client.ControlClient{},
		InterpolatedSimTime: now,
		FacilityAdaptation:  &sim.FacilityAdaptation{},
	}
	ctx.Client.State.Airports = map[av.ICAOAirportCode]*av.Airport{}
	ctx.Client.State.Fixes = map[string]math.Point2LL{
		"TESTF": {-71, 42},
	}

	sp := &Scope{prefSet: &PreferenceSet{}}
	for _, cmd := range []string{".FIND TESTF", "FIND TESTF"} {
		status, err := sp.executeSTARSCommand(ctx, cmd)
		if err != nil {
			t.Fatalf("%s: %v", cmd, err)
		}
		if want := "FIND TESTF FIX 42.0000N 71.0000W"; status.Output != want {
			t.Errorf("%s: got %q, want %q", cmd, status.Output, want)
		}
		if !sp.findActive || sp.findLocation != (math.Point2LL{-71, 42}) {
			t.Errorf("%s: find is active %v location %v", cmd,
				sp.findActive, sp.findLocation)
		}
	}

	// The find marker does not expire with time.
	ctx.InterpolatedSimTime = now.Add(time.Hour)
	if !sp.findActive {
		t.Errorf("find marker expired after time passed")
	}

	// A database airport resolves too and moves the marker.
	status, err := sp.executeSTARSCommand(ctx, ".FIND KIAD")
	if err != nil {
		t.Fatalf(".FIND KIAD: %v", err)
	}
	if !strings.HasPrefix(status.Output, "FIND KIAD AIRPORT ") {
		t.Errorf(".FIND KIAD: got %q", status.Output)
	}
	if !sp.findActive || sp.findLocation == (math.Point2LL{-71, 42}) {
		t.Errorf(".FIND KIAD did not move the marker: %v %v",
			sp.findActive, sp.findLocation)
	}

	// An unknown fix reports an error and leaves the marker alone.
	beforeLoc, beforeActive := sp.findLocation, sp.findActive
	if _, err := sp.executeSTARSCommand(ctx, ".FIND ZZZZZ"); err == nil ||
		!strings.Contains(err.Error(), "FIX NOT FOUND: ZZZZZ") {
		t.Errorf(".FIND ZZZZZ: got error %v, want fix not found", err)
	}
	if sp.findLocation != beforeLoc || sp.findActive != beforeActive {
		t.Errorf(".FIND ZZZZZ changed the find marker")
	}

	// A click on the scope dismisses the marker.
	ctx.Client.State.Paused = true
	ctx.Mouse = &platform.MouseState{}
	ctx.Mouse.Clicked[platform.MouseButtonPrimary] = true
	sp.consumeMouseEvents(ctx, nil, scope.Transformations{}, nil)
	ctx.Mouse = nil
	ctx.Client.State.Paused = false
	if sp.findActive || sp.findLocation != (math.Point2LL{}) {
		t.Errorf("scope click did not dismiss the find marker")
	}

	// Typing a new command dismisses the marker.
	if _, err := sp.executeSTARSCommand(ctx, ".FIND TESTF"); err != nil {
		t.Fatalf(".FIND TESTF: %v", err)
	}
	if !sp.findActive {
		t.Fatalf(".FIND TESTF did not set the marker")
	}
	sp.previewAreaInput = ""
	ctx.Keyboard = &platform.KeyboardState{Input: "A"}
	sp.processKeyboardInput(ctx)
	ctx.Keyboard = nil
	if sp.findActive {
		t.Errorf("typing did not dismiss the find marker")
	}
}
