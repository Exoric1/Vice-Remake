// eram/markers.go
// Copyright(c) vice contributors, licensed under the GNU Public License, Version 3.
// SPDX: GPL-3.0-only

package eram

import (
	"slices"
	"strings"

	"github.com/mmp/vice/math"
	"github.com/mmp/vice/renderer"
	"github.com/mmp/vice/scope"
)

// handleToggleMarkers implements .marker, .markers, and .ff. Each named fix is
// added to or removed from the persistent marker set.
func handleToggleMarkers(ep *Scope, ctx *scope.Context, text string) (CommandStatus, error) {
	names := strings.Fields(strings.ToUpper(strings.TrimSpace(text)))
	if len(names) == 0 {
		return CommandStatus{}, ErrCommandFormat
	}

	found := make([]scope.ScopeMarker, 0, len(names))
	for _, name := range names {
		fix, ok := scope.FindFix(ctx, name)
		if !ok {
			return CommandStatus{}, NewError("FIX NOT FOUND: %s", name)
		}
		found = append(found, scope.ScopeMarker{Name: fix.Name, Location: fix.Location})
	}

	var messages []string
	for _, fix := range found {
		if idx := slices.IndexFunc(ep.markers, func(m scope.ScopeMarker) bool { return m.Name == fix.Name }); idx != -1 {
			ep.markers = slices.Delete(ep.markers, idx, idx+1)
			messages = append(messages, "REMOVED "+fix.Name)
		} else {
			ep.markers = append(ep.markers, fix)
			messages = append(messages, "MARKER "+fix.Name)
		}
	}
	return CommandStatus{responseArea: []string{strings.Join(messages, " ")}}, nil
}

// handleClearMarkers implements .nomarkers, which removes every persistent fix
// marker and the .find marker.
func handleClearMarkers(ep *Scope) CommandStatus {
	ep.markers = nil
	ep.dismissFind()
	return CommandStatus{responseArea: []string{"MARKERS CLEARED"}}
}

// handleTopDown implements .tdm, toggling offline top-down mode. VICE has no
// ground targets or separate TDM maps offline, so the mode shows airport
// reference markers.
func handleTopDown(ep *Scope) CommandStatus {
	ep.TopDownMode = !ep.TopDownMode
	if ep.TopDownMode {
		return CommandStatus{responseArea: []string{"TOP-DOWN MODE ON"}}
	}
	return CommandStatus{responseArea: []string{"TOP-DOWN MODE OFF"}}
}

func (ep *Scope) drawMarkers(ctx *scope.Context, transforms scope.Transformations, cb *renderer.CommandBuffer) {
	if len(ep.markers) == 0 {
		return
	}

	ps := ep.currentPrefs()
	color := ps.Brightness.Text.ScaleRGB(renderer.RGBFromUInt8(0, 200, 255))
	td := renderer.GetTrianglesDrawBuilder()
	defer renderer.ReturnTrianglesDrawBuilder(td)

	const delta = float32(4.25)
	for _, marker := range ep.markers {
		p := transforms.WindowFromLatLongP(marker.Location)
		td.AddQuad(math.Add2f(p, [2]float32{-delta, -delta}), math.Add2f(p, [2]float32{delta, -delta}),
			math.Add2f(p, [2]float32{delta, delta}), math.Add2f(p, [2]float32{-delta, delta}))
		td.AddQuad(math.Add2f(p, [2]float32{-delta - 4, -1}), math.Add2f(p, [2]float32{-delta, -1}),
			math.Add2f(p, [2]float32{-delta, 1}), math.Add2f(p, [2]float32{-delta - 4, 1}))
		td.AddQuad(math.Add2f(p, [2]float32{delta, -1}), math.Add2f(p, [2]float32{delta + 4, -1}),
			math.Add2f(p, [2]float32{delta + 4, 1}), math.Add2f(p, [2]float32{delta, 1}))
	}

	transforms.LoadWindowViewingMatrices(cb)
	cb.SetRGB(color)
	td.GenerateCommands(cb)
}

func (ep *Scope) drawTopDown(ctx *scope.Context, transforms scope.Transformations, cb *renderer.CommandBuffer) {
	if !ep.TopDownMode || ctx.Client == nil {
		return
	}

	ps := ep.currentPrefs()
	color := ps.Brightness.Text.ScaleRGB(renderer.RGBFromUInt8(0, 200, 0))
	td := renderer.GetTrianglesDrawBuilder()
	defer renderer.ReturnTrianglesDrawBuilder(td)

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
