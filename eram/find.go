// eram/find.go
// Copyright(c) vice contributors, licensed under the GNU Public License, Version 3.
// SPDX: GPL-3.0-only

package eram

import (
	"strings"

	"github.com/mmp/vice/math"
	"github.com/mmp/vice/renderer"
	"github.com/mmp/vice/scope"
)

func handleFindFix(ep *Scope, ctx *scope.Context, text string) (CommandStatus, error) {
	found, ok := scope.FindFix(ctx, text)
	if !ok {
		fix := strings.ToUpper(strings.TrimSpace(text))
		if fix == "" {
			return CommandStatus{}, ErrCommandFormat
		}
		return CommandStatus{}, NewError("FIX NOT FOUND: %s", fix)
	}
	ep.findLocation = found.Location
	ep.findActive = true
	return CommandStatus{
		feedbackArea: []string{"ACCEPT", "FIND FIX"},
		responseArea: []string{found.Report()},
	}, nil
}

func (ep *Scope) dismissFind() {
	ep.findActive = false
	ep.findLocation = math.Point2LL{}
}

// drawFind draws the persistent .find marker: just a filled green square.
func (ep *Scope) drawFind(ctx *scope.Context, transforms scope.Transformations, cb *renderer.CommandBuffer) {
	if !ep.findActive {
		return
	}

	ps := ep.currentPrefs()
	color := ps.Brightness.Text.ScaleRGB(renderer.RGBFromUInt8(0, 255, 0))

	p := transforms.WindowFromLatLongP(ep.findLocation)
	delta := float32(4.25)
	td := renderer.GetTrianglesDrawBuilder()
	defer renderer.ReturnTrianglesDrawBuilder(td)
	td.AddQuad(math.Add2f(p, [2]float32{-delta, -delta}), math.Add2f(p, [2]float32{delta, -delta}),
		math.Add2f(p, [2]float32{delta, delta}), math.Add2f(p, [2]float32{-delta, delta}))

	transforms.LoadWindowViewingMatrices(cb)
	cb.SetRGB(color)
	td.GenerateCommands(cb)
}
