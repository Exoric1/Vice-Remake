// eram/markers_test.go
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
	"github.com/mmp/vice/scope"
)

func TestERAMMarkersTopDownAndLastTx(t *testing.T) {
	db.InitDB()
	InitCommands()
	scope.ClearTransmissions()
	defer scope.ClearTransmissions()

	h := makeTrackTestHarness()
	h.ctx.Client.State.Airports = map[av.ICAOAirportCode]*av.Airport{}
	h.ctx.Client.State.Fixes = map[string]math.Point2LL{
		"TESTF":  {-71, 42},
		"OTHERF": {-70, 41},
	}

	status, err, handled := h.ep.tryExecuteUserCommand(h.ctx, ".MARKER TESTF OTHERF", nil, nil)
	if !handled || err != nil {
		t.Fatalf(".MARKER: handled %v err %v", handled, err)
	}
	if len(h.ep.markers) != 2 || h.ep.markers[0].Name != "TESTF" || h.ep.markers[1].Name != "OTHERF" {
		t.Errorf(".MARKER: markers %+v response %q", h.ep.markers, status.responseArea)
	}

	if _, err, _ := h.ep.tryExecuteUserCommand(h.ctx, ".MARKER TESTF", nil, nil); err != nil {
		t.Fatalf(".MARKER remove: %v", err)
	}
	if len(h.ep.markers) != 1 || h.ep.markers[0].Name != "OTHERF" {
		t.Errorf("marker was not removed: %+v", h.ep.markers)
	}

	if _, err, _ := h.ep.tryExecuteUserCommand(h.ctx, ".FF TESTF", nil, nil); err != nil {
		t.Fatalf(".FF: %v", err)
	}
	if len(h.ep.markers) != 2 {
		t.Errorf(".FF did not add marker: %+v", h.ep.markers)
	}
	if _, err, _ := h.ep.tryExecuteUserCommand(h.ctx, ".FIND TESTF", nil, nil); err != nil {
		t.Fatalf(".FIND: %v", err)
	}
	if _, err, _ := h.ep.tryExecuteUserCommand(h.ctx, ".NOMARKERS", nil, nil); err != nil {
		t.Fatalf(".NOMARKERS: %v", err)
	}
	if len(h.ep.markers) != 0 || h.ep.findActive {
		t.Errorf(".NOMARKERS left state: markers %+v find %v", h.ep.markers, h.ep.findActive)
	}

	if _, err, _ := h.ep.tryExecuteUserCommand(h.ctx, ".MARKER ZZZZZ", nil, nil); err == nil ||
		!strings.Contains(err.Error(), "FIX NOT FOUND: ZZZZZ") {
		t.Errorf(".MARKER ZZZZZ: got %v", err)
	}

	if status, err, _ := h.ep.tryExecuteUserCommand(h.ctx, ".TDM", nil, nil); err != nil ||
		!h.ep.TopDownMode || !slices.Contains(status.responseArea, "TOP-DOWN MODE ON") {
		t.Errorf(".TDM ON: topdown %v response %q err %v", h.ep.TopDownMode, status.responseArea, err)
	}
	if _, err, _ := h.ep.tryExecuteUserCommand(h.ctx, ".TDM", nil, nil); err != nil || h.ep.TopDownMode {
		t.Errorf(".TDM OFF: topdown %v err %v", h.ep.TopDownMode, err)
	}

	scope.RecordTransmission("AAL123", time.Now().Add(-10*time.Second))
	scope.RecordTransmission("UAL456", time.Now().Add(-90*time.Second))
	status, err, handled = h.ep.tryExecuteUserCommand(h.ctx, ".LASTTX", nil, nil)
	if !handled || err != nil {
		t.Fatalf(".LASTTX: handled %v err %v", handled, err)
	}
	if want := []string{"LAST TX: AAL123"}; !slices.Equal(status.responseArea, want) {
		t.Errorf(".LASTTX response %q, want %q", status.responseArea, want)
	}

	h.ep.lastCtx = *h.ctx
	h.ep.hasLastCtx = true
	out, err := h.ep.ExecuteChatCommand(".LASTTX")
	if err != nil || out != "LAST TX: AAL123" {
		t.Errorf("ExecuteChatCommand(.LASTTX): out %q err %v", out, err)
	}
}
