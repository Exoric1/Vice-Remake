// stars/markers.go
// Copyright(c) vice contributors, licensed under the GNU Public License, Version 3.
// SPDX: GPL-3.0-only

package stars

import (
	"slices"
	"strings"

	"github.com/mmp/vice/math"
	"github.com/mmp/vice/renderer"
	"github.com/mmp/vice/scope"
)

// handleToggleMarkers implements .marker, .markers, and .ff. Each named fix is
// added to or removed from the persistent marker set.
func handleToggleMarkers(sp *Scope, ctx *scope.Context, text string) (CommandStatus, error) {
	names := strings.Fields(strings.ToUpper(strings.TrimSpace(text)))
	if len(names) == 0 {
		return CommandStatus{}, ErrCommandFormat
	}

	found := make([]scope.ScopeMarker, 0, len(names))
	for _, name := range names {
		fix, ok := scope.FindFix(ctx, name)
		if !ok {
			return CommandStatus{}, NewError("FIX NOT FOUND: " + name)
		}
		found = append(found, scope.ScopeMarker{Name: fix.Name, Location: fix.Location})
	}

	var output []string
	for _, fix := range found {
		if idx := slices.IndexFunc(sp.markers, func(m scope.ScopeMarker) bool { return m.Name == fix.Name }); idx != -1 {
			sp.markers = slices.Delete(sp.markers, idx, idx+1)
			output = append(output, "REMOVED "+fix.Name)
		} else {
			sp.markers = append(sp.markers, fix)
			output = append(output, "MARKER "+fix.Name)
		}
	}
	return CommandStatus{Output: strings.Join(output, " ")}, nil
}

// handleClearMarkers implements .nomarkers, which removes every persistent fix
// marker and the .find marker.
func handleClearMarkers(sp *Scope) CommandStatus {
	sp.markers = nil
	sp.dismissFind()
	return CommandStatus{Output: "MARKERS CLEARED"}
}

// handleTopDown implements .tdm, toggling top-down display mode. VICE has no
// ground targets or separate TDM maps offline, so the mode shows airport and
// runway reference markers in place of the normal radar background emphasis.
func handleTopDown(sp *Scope) CommandStatus {
	sp.TopDownMode = !sp.TopDownMode
	if sp.TopDownMode {
		return CommandStatus{Output: "TOP-DOWN MODE ON"}
	}
	return CommandStatus{Output: "TOP-DOWN MODE OFF"}
}

func (sp *Scope) drawMarkers(ctx *scope.Context, transforms scope.Transformations, cb *renderer.CommandBuffer) {
	if len(sp.markers) == 0 {
		return
	}

	ps := sp.currentPrefs()
	color := ps.Brightness.FullDatablocks.ScaleRGB(renderer.RGBFromUInt8(0, 200, 255))
	td := renderer.GetTrianglesDrawBuilder()
	defer renderer.ReturnTrianglesDrawBuilder(td)

	const delta = float32(4.25)
	for _, marker := range sp.markers {
		p := transforms.WindowFromLatLongP(marker.Location)
		td.AddQuad(math.Add2f(p, [2]float32{-delta, -delta}), math.Add2f(p, [2]float32{delta, -delta}),
			math.Add2f(p, [2]float32{delta, delta}), math.Add2f(p, [2]float32{-delta, delta}))
		td.AddQuad(math.Add2f(p, [2]float32{-1, -delta - 3}), math.Add2f(p, [2]float32{1, -delta - 3}),
			math.Add2f(p, [2]float32{1, -delta}), math.Add2f(p, [2]float32{-1, -delta}))
		td.AddQuad(math.Add2f(p, [2]float32{-1, delta}), math.Add2f(p, [2]float32{1, delta}),
			math.Add2f(p, [2]float32{1, delta + 3}), math.Add2f(p, [2]float32{-1, delta + 3}))
		td.AddQuad(math.Add2f(p, [2]float32{-delta - 3, -1}), math.Add2f(p, [2]float32{-delta, -1}),
			math.Add2f(p, [2]float32{-delta, 1}), math.Add2f(p, [2]float32{-delta - 3, 1}))
		td.AddQuad(math.Add2f(p, [2]float32{delta, -1}), math.Add2f(p, [2]float32{delta + 3, -1}),
			math.Add2f(p, [2]float32{delta + 3, 1}), math.Add2f(p, [2]float32{delta, 1}))
	}

	transforms.LoadWindowViewingMatrices(cb)
	cb.SetRGB(color)
	td.GenerateCommands(cb)
}

func (sp *Scope) drawTopDown(ctx *scope.Context, transforms scope.Transformations, cb *renderer.CommandBuffer) {
	if !sp.TopDownMode || ctx.Client == nil {
		return
	}

	ps := sp.currentPrefs()
	color := ps.Brightness.Lists.ScaleRGB(renderer.RGBFromUInt8(0, 200, 0))
	td := renderer.GetTrianglesDrawBuilder()
	defer renderer.ReturnTrianglesDrawBuilder(td)

	// Draw every airport in the scenario as a small filled reference square.
	// This gives the offline simulator a visible top-down reference layer even
	// though it has no live ground movement to display.
	for _, ap := range ctx.Client.State.Airports {
		if ap == nil {
			continue
		}
		p := transforms.WindowFromLatLongP(ap.Location)
		const delta = float32(2.5)
		td.AddQuad(math.Add2f(p, [2]float32{-delta, -delta}), math.Add2f(p, [2]float32{delta, -delta}),
			math.Add2f(p, [2]float32{delta, delta}), math.Add2f(p, [2]float32{-delta, delta}))
	}

	transforms.LoadWindowViewingMatrices(cb)
	cb.SetRGB(color)
	td.GenerateCommands(cb)
}
