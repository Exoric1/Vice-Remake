// eram/find_test.go
// Copyright(c) vice contributors, licensed under the GNU Public License, Version 3.
// SPDX: GPL-3.0-only

package eram

import (
	"slices"
	"strings"
	"testing"
	"time"

	av "github.com/mmp/vice/aviation"
	"github.com/mmp/vice/aviation/db"
	"github.com/mmp/vice/math"
	"github.com/mmp/vice/platform"
	"github.com/mmp/vice/scope"
	"github.com/mmp/vice/sim"
)

func TestFindCommand(t *testing.T) {
	db.InitDB()
	InitCommands()
	h := makeTrackTestHarness()
	h.ctx.InterpolatedSimTime = sim.NewSimTime(h.start)
	h.ctx.Client.State.Airports = map[av.ICAOAirportCode]*av.Airport{}
	h.ctx.Client.State.Fixes = map[string]math.Point2LL{
		"TESTF": {-71, 42},
	}

	for _, cmd := range []string{".FIND TESTF", "FIND TESTF"} {
		status, err, handled := h.ep.tryExecuteUserCommand(h.ctx, cmd, nil, nil)
		if !handled || err != nil {
			t.Fatalf("%s: handled %v, error %v", cmd, handled, err)
		}
		if want := []string{"FIND TESTF FIX 42.0000N 71.0000W"}; !slices.Equal(status.responseArea, want) {
			t.Errorf("%s: response %q, want %q", cmd, status.responseArea, want)
		}
		if !h.ep.findActive || h.ep.findLocation != (math.Point2LL{-71, 42}) {
			t.Errorf("%s: find is active %v location %v", cmd,
				h.ep.findActive, h.ep.findLocation)
		}
	}

	// The find marker does not expire with time.
	h.ctx.InterpolatedSimTime = h.ctx.InterpolatedSimTime.Add(time.Hour)
	if !h.ep.findActive {
		t.Errorf("find marker expired after time passed")
	}

	// A database airport resolves too and moves the marker.
	status, err, _ := h.ep.tryExecuteUserCommand(h.ctx, ".FIND KIAD", nil, nil)
	if err != nil {
		t.Fatalf(".FIND KIAD: %v", err)
	}
	if len(status.responseArea) != 1 || !strings.HasPrefix(status.responseArea[0], "FIND KIAD AIRPORT ") {
		t.Errorf(".FIND KIAD: got %q", status.responseArea)
	}
	if !h.ep.findActive || h.ep.findLocation == (math.Point2LL{-71, 42}) {
		t.Errorf(".FIND KIAD did not move the marker: %v %v",
			h.ep.findActive, h.ep.findLocation)
	}

	// An unknown fix reports an error and leaves the marker alone.
	beforeLoc, beforeActive := h.ep.findLocation, h.ep.findActive
	if _, err, _ := h.ep.tryExecuteUserCommand(h.ctx, ".FIND ZZZZZ", nil, nil); err == nil ||
		!strings.Contains(err.Error(), "FIX NOT FOUND: ZZZZZ") {
		t.Errorf(".FIND ZZZZZ: got error %v, want fix not found", err)
	}
	if h.ep.findLocation != beforeLoc || h.ep.findActive != beforeActive {
		t.Errorf(".FIND ZZZZZ changed the find marker")
	}

	// A click on the scope dismisses the marker.
	h.ep.input.Clear()
	h.ctx.Mouse = &platform.MouseState{}
	h.ctx.Mouse.Clicked[platform.MouseButtonPrimary] = true
	h.ep.consumeMouseEvents(h.ctx, scope.Transformations{})
	h.ctx.Mouse = nil
	if h.ep.findActive || h.ep.findLocation != (math.Point2LL{}) {
		t.Errorf("scope click did not dismiss the find marker")
	}

	// Typing a new command dismisses the marker.
	if _, err, _ := h.ep.tryExecuteUserCommand(h.ctx, ".FIND TESTF", nil, nil); err != nil {
		t.Fatalf(".FIND TESTF: %v", err)
	}
	if !h.ep.findActive {
		t.Fatalf(".FIND TESTF did not set the marker")
	}
	h.ep.input.Clear()
	h.ctx.Keyboard = &platform.KeyboardState{Input: "Q"}
	h.ep.processKeyboardInput(h.ctx)
	h.ctx.Keyboard = nil
	if h.ep.findActive {
		t.Errorf("typing did not dismiss the find marker")
	}
}
