// stars/find.go
// Copyright(c) vice contributors, licensed under the GNU Public License, Version 3.
// SPDX: GPL-3.0-only

package stars

import (
	"strings"

	"github.com/mmp/vice/math"
	"github.com/mmp/vice/renderer"
	"github.com/mmp/vice/scope"
)

func handleFindFix(sp *Scope, ctx *scope.Context, text string) (CommandStatus, error) {
	found, ok := scope.FindFix(ctx, text)
	if !ok {
		fix := strings.ToUpper(strings.TrimSpace(text))
		if fix == "" {
			return CommandStatus{}, ErrCommandFormat
		}
		return CommandStatus{}, NewError("FIX NOT FOUND: " + fix)
	}
	sp.findLocation = found.Location
	sp.findActive = true
	return CommandStatus{Output: found.Report()}, nil
}

func (sp *Scope) dismissFind() {
	sp.findActive = false
	sp.findLocation = math.Point2LL{}
}

// drawFind draws the persistent .find marker: just a filled green square.
func (sp *Scope) drawFind(ctx *scope.Context, transforms scope.Transformations, cb *renderer.CommandBuffer) {
	if !sp.findActive {
		return
	}

	ps := sp.currentPrefs()
	color := ps.Brightness.FullDatablocks.ScaleRGB(renderer.RGBFromUInt8(0, 255, 0))

	p := transforms.WindowFromLatLongP(sp.findLocation)
	delta := float32(4.25)
	td := renderer.GetTrianglesDrawBuilder()
	defer renderer.ReturnTrianglesDrawBuilder(td)
	td.AddQuad(math.Add2f(p, [2]float32{-delta, -delta}), math.Add2f(p, [2]float32{delta, -delta}),
		math.Add2f(p, [2]float32{delta, delta}), math.Add2f(p, [2]float32{-delta, delta}))

	transforms.LoadWindowViewingMatrices(cb)
	cb.SetRGB(color)
	td.GenerateCommands(cb)
}
