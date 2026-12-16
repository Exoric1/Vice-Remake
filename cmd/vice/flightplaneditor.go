// cmd/vice/flightplaneditor.go
// Copyright(c) vice contributors, licensed under the GNU Public License, Version 3.
// SPDX: GPL-3.0-only

package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	av "github.com/mmp/vice/aviation"
	"github.com/mmp/vice/aviation/db"
	"github.com/mmp/vice/client"
	"github.com/mmp/vice/gui"
	"github.com/mmp/vice/log"
	"github.com/mmp/vice/platform"
	"github.com/mmp/vice/scope"
	"github.com/mmp/vice/sim"

	"github.com/AllenDang/cimgui-go/imgui"
)

// flightPlanEditorState is the CRC-style flight plan window opened with
// Ctrl+F for the selected aircraft, or with Ctrl+click on an aircraft's
// target. This window is local to this copy of vice (not upstream).
type flightPlanEditorState struct {
	open     bool
	callsign av.ADSBCallsign
	acid     sim.ACID
	loaded   bool

	// lookup makes AID editable so another aircraft ID can be typed and
	// loaded as soon as it matches a flight plan. focusAID asks for the AID
	// box to take the keyboard next frame.
	lookup      bool
	focusAID    bool
	focusWindow bool
	pending     bool
	bcnQueued   bool
	gen         uint64

	// Text being edited and the values it was loaded with. A field is sent
	// to the sim only when its text differs from its loaded value, so
	// closing the window never changes anything.
	aid, cid, bcn, typ, eq, dep, dest, spd, alt, rte, rmk string
	origTYP, origEQ, origSPD, origALT, origRTE, origRMK   string
	origDEST                                              string

	pilotName, pilotCID string
	aircraftCount       int

	status  string
	isError bool
}

var flightPlanEditor flightPlanEditorState
var flightPlanEditorGeneration uint64

func newFlightPlanEditorState() flightPlanEditorState {
	flightPlanEditorGeneration++
	return flightPlanEditorState{gen: flightPlanEditorGeneration}
}

// fpEditorClose closes the editor and drops the edits, changing nothing.
func fpEditorClose() {
	flightPlanEditorGeneration++
	flightPlanEditor = flightPlanEditorState{}
}

// fpEditorOpen loads the editor from the aircraft's flight plan and track.
func fpEditorOpen(c *client.ControlClient, callsign av.ADSBCallsign, lg *log.Logger) {
	trk, ok := c.State.GetTrackByCallsign(callsign)
	if !ok || trk.FlightPlan == nil {
		e := newFlightPlanEditorState()
		e.open, e.lookup, e.focusAID, e.focusWindow = true, true, true, true
		e.aid = string(callsign)
		e.status, e.isError = "No flight plan for that aircraft.", true
		flightPlanEditor = e
		return
	}

	e := newFlightPlanEditorState()
	e.open, e.focusWindow = true, true
	e.callsign = callsign
	e.load(trk.FlightPlan)
	flightPlanEditor = e
}

// fpEditorFindFlightPlan returns the flight plan for the given aircraft ID,
// looking among associated tracks and unassociated plans.
func fpEditorFindFlightPlan(c *client.ControlClient, id string) *sim.FlightPlan {
	id = strings.ToUpper(strings.TrimSpace(id))
	if id == "" {
		return nil
	}
	if fp := c.State.GetFlightPlanForACID(sim.ACID(id)); fp != nil {
		return fp
	}
	if trk, ok := c.State.GetTrackByCallsign(av.ADSBCallsign(id)); ok && trk.FlightPlan != nil {
		return trk.FlightPlan
	}
	return nil
}

// fpEditorAIDInputFlags returns the AID input flags for a lookup or a loaded
// plan. Lookup must not use EnterReturnsTrue: that flag suppresses the
// change return value and would make a plan load only after Enter.
func fpEditorAIDInputFlags(lookup bool) imgui.InputTextFlags {
	if lookup {
		return imgui.InputTextFlagsCharsUppercase | imgui.InputTextFlagsAutoSelectAll
	}
	return imgui.InputTextFlagsCharsUppercase | imgui.InputTextFlagsReadOnly
}

// fpEditorUpdateLookup handles typing in AID: a matching flight plan loads
// immediately, without Enter, character by character. Anything else stays in
// the box so it can be edited and Backspace continues to work. It reports
// whether the AID input must be deactivated after the lookup loaded a plan.
func fpEditorUpdateLookup(c *client.ControlClient, e *flightPlanEditorState) bool {
	id := strings.ToUpper(strings.TrimSpace(e.aid))
	if id == "" {
		e.status, e.isError = "", false
		return false
	}
	if fpEditorFindFlightPlan(c, id) != nil {
		fpEditorLoad(c, id)
		flightPlanEditor.focusWindow = true
		return true
	}
	e.status, e.isError = "", false
	return false
}

// fpEditorLoad looks up an aircraft ID and loads its flight plan.
func fpEditorLoad(c *client.ControlClient, id string) {
	id = strings.ToUpper(strings.TrimSpace(id))
	if id == "" {
		flightPlanEditor.status, flightPlanEditor.isError = "Type an aircraft ID.", true
		return
	}

	fp := fpEditorFindFlightPlan(c, id)
	if fp == nil {
		flightPlanEditor.status, flightPlanEditor.isError = "No flight plan for "+id+".", true
		return
	}

	e := newFlightPlanEditorState()
	e.open, e.loaded = true, true
	if trk, ok := c.State.GetTrackByACID(fp.ACID); ok {
		e.callsign = trk.ADSBCallsign
	} else {
		e.callsign = av.ADSBCallsign(fp.ACID)
	}
	e.load(fp)
	flightPlanEditor = e
}

// load copies the flight plan's fields into the editor.
func (e *flightPlanEditorState) load(fp *sim.FlightPlan) {
	e.acid = fp.ACID
	e.loaded = true
	e.aid = string(fp.ACID)
	e.cid = fp.CID
	e.bcn = ""
	if fp.AssignedSquawk != 0 {
		e.bcn = fp.AssignedSquawk.String()
	}
	e.typ = fp.AircraftType
	e.eq = fp.EquipmentSuffix
	if e.eq == "" {
		e.eq = sim.EquipmentSuffixForType(fp.AircraftType)
	}
	e.dep = string(fp.DepartureAirport)
	e.dest = string(fp.ArrivalAirport)
	e.spd = ""
	if fp.CruiseSpeed > 0 {
		e.spd = strconv.Itoa(fp.CruiseSpeed)
	}
	e.alt = fpEditorAltitudeText(fp)
	e.rte = fp.Route
	e.rmk = fp.Remarks
	e.pilotName, e.pilotCID = fp.PilotName, fp.PilotCID
	e.aircraftCount = fp.AircraftCount

	e.origTYP, e.origEQ = e.typ, e.eq
	e.origSPD, e.origALT, e.origRTE, e.origRMK = e.spd, e.alt, e.rte, e.rmk
	e.origDEST = string(fp.ArrivalAirport)
}

// fpEditorHandleInput handles Ctrl+F for the selected aircraft, Ctrl+click
// requests from the active scope, and Escape to close the editor unchanged.
func fpEditorHandleInput(c *client.ControlClient, activeScope scope.Scope, lg *log.Logger) {
	io := imgui.CurrentIO()

	if flightPlanEditor.open && imgui.IsKeyPressedBool(imgui.KeyEscape) {
		fpEditorClose()
		return
	}

	if cs, ok := scope.TakeFlightPlanEditorRequest(); ok {
		fpEditorOpen(c, cs, lg)
		return
	}

	if io.KeyCtrl() && imgui.IsKeyPressedBool(imgui.KeyF) {
		if flightPlanEditor.open {
			// Ctrl+F while the editor is open lets another aircraft ID be
			// typed into AID and loaded.
			flightPlanEditor.lookup = true
			flightPlanEditor.focusAID = true
			flightPlanEditor.focusWindow = true
			if flightPlanEditor.aid == "" {
				flightPlanEditor.aid = string(flightPlanEditor.acid)
			}
			flightPlanEditor.status, flightPlanEditor.isError = "", false
			return
		}

		if !imgui.IsAnyItemActive() {
			if sel, ok := activeScope.(scope.AircraftSelection); ok {
				if cs, ok := sel.SelectedAircraft(); ok {
					fpEditorOpen(c, cs, lg)
					return
				}
			}
			e := newFlightPlanEditorState()
			e.open, e.lookup, e.focusAID, e.focusWindow = true, true, true, true
			flightPlanEditor = e
		}
	}
}

// fpEditorDraw draws the flight plan editor window.
func fpEditorDraw(c *client.ControlClient, config *Config, p platform.Platform, lg *log.Logger) {
	if !flightPlanEditor.open {
		return
	}

	e := &flightPlanEditor
	fp := c.State.GetFlightPlanForACID(e.acid)
	if e.loaded && fp == nil && !e.pending {
		e.status, e.isError = "This flight plan no longer exists.", true
	}

	trk, hasTrack := c.State.GetTrackByCallsign(e.callsign)
	active := hasTrack && trk.FlightPlan != nil && trk.FlightPlan.ACID == e.acid &&
		!trk.IsUnsupportedDB()

	title := fpEditorTitle(e)

	fpeFont := gui.GetFont(gui.Fonts.RobotoRegular, fpEditorFontSize)
	if fpeFont == nil {
		fpeFont = ui.font
	}
	gui.PushFont(fpeFont)
	pushFPEStyle()
	defer func() {
		popFPEStyle()
		gui.PopFont()
	}()

	if e.focusWindow {
		imgui.SetNextWindowFocus()
		e.focusWindow = false
	}
	applyPinWindowClass("Flight Plan Editor", config, p)
	imgui.SetNextWindowSizeV(imgui.Vec2{X: fpEditorWindowWidth, Y: fpEditorWindowHeight}, imgui.CondAlways)

	open := imgui.BeginV(title+"###FlightPlanEditor", &e.open,
		imgui.WindowFlagsNoCollapse|imgui.WindowFlagsNoResize|imgui.WindowFlagsNoScrollbar)
	if !e.open {
		imgui.End()
		fpEditorClose()
		return
	}
	if open {
		fpEditorDrawContents(c, e, active)
	}
	imgui.End()
}

const (
	fpEditorWindowWidth  = 600
	fpEditorWindowHeight = 170
	fpEditorFontSize     = 14
)

func fpEditorTitle(e *flightPlanEditorState) string {
	if e.callsign == "" {
		return "Flight Plan Editor"
	}
	title := string(e.callsign)
	if e.pilotName != "" {
		title += " - " + e.pilotName
		if e.pilotCID != "" {
			title += " (" + e.pilotCID + ")"
		}
	}
	return title
}

func fpEditorDrawContents(c *client.ControlClient, e *flightPlanEditorState, active bool) {
	style := imgui.CurrentStyle()
	charW := imgui.CalcTextSize("0").X
	pad := style.FramePadding().X
	fieldWidth := func(chars int) float32 {
		return charW*float32(chars) + 2*pad + 4
	}

	// One compact row of labelled boxes, as in CRC's Flight Plan Editor.
	imgui.BeginGroup()
	imgui.TextUnformatted("AID")
	imgui.SetNextItemWidth(fieldWidth(6))
	if e.focusAID {
		imgui.SetKeyboardFocusHere()
		e.focusAID = false
	}
	if imgui.InputTextWithHint("##aid", "Aircraft ID", &e.aid, fpEditorAIDInputFlags(e.lookup), nil) {
		if e.lookup {
			if fpEditorUpdateLookup(c, e) {
				imgui.InternalClearActiveID()
			}
		} else {
			imgui.InternalClearActiveID()
			fpEditorLoad(c, e.aid)
		}
	}
	imgui.EndGroup()
	imgui.SameLine()

	imgui.BeginGroup()
	imgui.TextUnformatted("CID")
	imgui.AlignTextToFramePadding()
	cid := e.cid
	if cid == "" {
		cid = "---"
	}
	imgui.TextUnformatted(cid)
	imgui.EndGroup()
	imgui.SameLine()

	imgui.BeginGroup()
	imgui.TextUnformatted("BCN")
	imgui.AlignTextToFramePadding()
	bcn := e.bcn
	if bcn == "" {
		bcn = "----"
	}
	imgui.TextUnformatted(bcn)
	imgui.SameLine()
	disabled := e.pending || !e.loaded
	if disabled {
		imgui.BeginDisabled()
	}
	if imgui.SmallButton(gui.Icons.Redo) {
		fpEditorRecycle(c)
	}
	if disabled {
		imgui.EndDisabled()
	}
	if imgui.IsItemHovered() {
		imgui.SetTooltip("Assign a new beacon code")
	}
	imgui.EndGroup()
	imgui.SameLine()

	imgui.BeginGroup()
	imgui.TextUnformatted("TYP")
	imgui.SetNextItemWidth(fieldWidth(5))
	imgui.InputTextWithHint("##typ", "Type", &e.typ, imgui.InputTextFlagsCharsUppercase, nil)
	imgui.EndGroup()
	imgui.SameLine()

	imgui.BeginGroup()
	imgui.TextUnformatted("EQ")
	imgui.SetNextItemWidth(charW + 2*pad + 4)
	imgui.InputTextWithHint("##eq", "", &e.eq, imgui.InputTextFlagsCharsUppercase, nil)
	imgui.EndGroup()
	imgui.SameLine()

	imgui.BeginGroup()
	imgui.TextUnformatted("DEP")
	imgui.SetNextItemWidth(fieldWidth(4))
	imgui.InputTextWithHint("##dep", "", &e.dep, imgui.InputTextFlagsReadOnly, nil)
	imgui.EndGroup()
	imgui.SameLine()

	imgui.BeginGroup()
	imgui.TextUnformatted("DEST")
	imgui.SetNextItemWidth(fieldWidth(4))
	imgui.InputTextWithHint("##dest", "KJFK", &e.dest, imgui.InputTextFlagsCharsUppercase, nil)
	imgui.EndGroup()
	imgui.SameLine()

	imgui.BeginGroup()
	imgui.TextUnformatted("SPD")
	imgui.SetNextItemWidth(fieldWidth(4))
	imgui.InputTextWithHint("##spd", "KTAS", &e.spd, 0, nil)
	imgui.EndGroup()
	imgui.SameLine()

	imgui.BeginGroup()
	imgui.TextUnformatted("ALT")
	imgui.SetNextItemWidth(fieldWidth(4))
	imgui.InputTextWithHint("##alt", "330", &e.alt, imgui.InputTextFlagsCharsUppercase, nil)
	imgui.EndGroup()
	imgui.SameLine()

	imgui.BeginGroup()
	imgui.TextUnformatted(" ")
	disabled = e.pending || !e.loaded
	if disabled {
		imgui.BeginDisabled()
	}
	if imgui.Button("Amend") {
		fpEditorApply(c, active)
	}
	if disabled {
		imgui.EndDisabled()
	}
	imgui.EndGroup()

	// One short line near Amend: the result of the last amendment, or why a
	// field cannot be changed.
	green := imgui.Vec4{X: 0.4, Y: 0.9, Z: 0.4, W: 1}
	red := imgui.Vec4{X: 1, Y: 0.45, Z: 0.45, W: 1}
	grey := imgui.Vec4{X: 0.55, Y: 0.65, Z: 0.75, W: 1}
	switch {
	case e.status != "":
		col := green
		if e.isError {
			col = red
		}
		fpEditorColoredText(col, e.status)
	case !e.loaded:
		fpEditorColoredText(grey, "Type an aircraft ID.")
	}

	// RTE and RMK share the remaining height of the fixed-size window so
	// there is no empty gap under them.
	imgui.Spacing()
	itemSpacing := imgui.CurrentStyle().ItemSpacing().Y
	rowSpacing := 2 * itemSpacing
	boxHeight := imgui.FrameHeight()
	if avail := imgui.ContentRegionAvail().Y; avail > rowSpacing+itemSpacing {
		boxHeight = max(boxHeight, (avail-rowSpacing-itemSpacing)/2)
	}

	imgui.AlignTextToFramePadding()
	imgui.TextUnformatted("RTE")
	imgui.SameLine()
	rteWidth := imgui.ContentRegionAvail().X
	if rteWidth < 120 {
		rteWidth = 120
	}
	imgui.InputTextMultiline("##rte", &e.rte, imgui.Vec2{X: rteWidth, Y: boxHeight},
		imgui.InputTextFlagsCharsUppercase, nil)

	imgui.Spacing()
	imgui.AlignTextToFramePadding()
	imgui.TextUnformatted("RMK")
	imgui.SameLine()
	rmkWidth := imgui.ContentRegionAvail().X
	if rmkWidth < 120 {
		rmkWidth = 120
	}
	imgui.InputTextMultiline("##rmk", &e.rmk, imgui.Vec2{X: rmkWidth, Y: boxHeight}, 0, nil)
}

func fpEditorColoredText(col imgui.Vec4, text string) {
	imgui.PushStyleColorVec4(imgui.ColText, col)
	imgui.TextUnformatted(text)
	imgui.PopStyleColor()
}

const fpeStyleColorCount = 13

func pushFPEStyle() {
	colors := []struct {
		idx imgui.Col
		col imgui.Vec4
	}{
		{imgui.ColWindowBg, imgui.Vec4{X: 0.03, Y: 0.03, Z: 0.03, W: 1}},
		{imgui.ColTitleBg, imgui.Vec4{X: 0.02, Y: 0.02, Z: 0.02, W: 1}},
		{imgui.ColTitleBgActive, imgui.Vec4{X: 0.02, Y: 0.02, Z: 0.02, W: 1}},
		{imgui.ColText, imgui.Vec4{X: 0.78, Y: 0.9, Z: 1, W: 1}},
		{imgui.ColTextDisabled, imgui.Vec4{X: 0.55, Y: 0.65, Z: 0.75, W: 1}},
		{imgui.ColFrameBg, imgui.Vec4{X: 0.01, Y: 0.01, Z: 0.01, W: 1}},
		{imgui.ColFrameBgHovered, imgui.Vec4{X: 0.06, Y: 0.08, Z: 0.1, W: 1}},
		{imgui.ColFrameBgActive, imgui.Vec4{X: 0.08, Y: 0.1, Z: 0.13, W: 1}},
		{imgui.ColBorder, imgui.Vec4{X: 0.35, Y: 0.45, Z: 0.55, W: 1}},
		{imgui.ColButton, imgui.Vec4{X: 0.05, Y: 0.07, Z: 0.1, W: 1}},
		{imgui.ColButtonHovered, imgui.Vec4{X: 0.1, Y: 0.15, Z: 0.2, W: 1}},
		{imgui.ColButtonActive, imgui.Vec4{X: 0.15, Y: 0.2, Z: 0.28, W: 1}},
		{imgui.ColInputTextCursor, imgui.Vec4{X: 0.8, Y: 0.9, Z: 1, W: 1}},
	}
	for _, c := range colors {
		imgui.PushStyleColorVec4(c.idx, c.col)
	}
	imgui.PushStyleVarFloat(imgui.StyleVarFrameBorderSize, 1)
	imgui.PushStyleVarFloat(imgui.StyleVarFrameRounding, 0)
	imgui.PushStyleVarVec2(imgui.StyleVarFramePadding, imgui.Vec2{X: 4, Y: 2})
	imgui.PushStyleVarVec2(imgui.StyleVarItemSpacing, imgui.Vec2{X: 4, Y: 2})
	imgui.PushStyleVarVec2(imgui.StyleVarWindowPadding, imgui.Vec2{X: 6, Y: 6})
}

func popFPEStyle() {
	imgui.PopStyleVarV(5)
	imgui.PopStyleColorV(fpeStyleColorCount)
}

// fpEditorAltitudeText formats the flight plan's altitude the way CRC's ALT
// box does: hundreds of feet, or VFR, OTP, VFR/055 and OTP/055.
func fpEditorAltitudeText(fp *sim.FlightPlan) string {
	switch fp.RequestedAltitudeQualifier {
	case sim.VFRAltitude:
		if fp.RequestedAltitude > 0 {
			return fmt.Sprintf("VFR/%03d", fp.RequestedAltitude/100)
		}
		return "VFR"
	case sim.OTPAltitude:
		if fp.RequestedAltitude > 0 {
			return fmt.Sprintf("OTP/%03d", fp.RequestedAltitude/100)
		}
		return "OTP"
	}
	switch fp.AssignedAltitudeQualifier {
	case sim.VFRAltitude:
		if fp.AssignedAltitude > 0 {
			return fmt.Sprintf("VFR/%03d", fp.AssignedAltitude/100)
		}
		return "VFR"
	case sim.OTPAltitude:
		if fp.AssignedAltitude > 0 {
			return fmt.Sprintf("OTP/%03d", fp.AssignedAltitude/100)
		}
		return "OTP"
	}
	if fp.RequestedAltitude > 0 {
		return fmt.Sprintf("%03d", fp.RequestedAltitude/100)
	}
	if fp.AssignedAltitude > 0 {
		return fmt.Sprintf("%03d", fp.AssignedAltitude/100)
	}
	if fp.Rules == av.FlightRulesVFR {
		return "VFR"
	}
	return ""
}

// fpEditorParseAltitude parses ALT text into feet and an altitude qualifier.
func fpEditorParseAltitude(text string) (int, sim.AltitudeQualifier, bool, string) {
	t := strings.ToUpper(strings.TrimSpace(text))
	switch t {
	case "VFR":
		return 0, sim.VFRAltitude, true, ""
	case "OTP":
		return 0, sim.OTPAltitude, true, ""
	}
	if strings.HasPrefix(t, "VFR/") || strings.HasPrefix(t, "OTP/") {
		qual := sim.VFRAltitude
		num := strings.TrimPrefix(t, "VFR/")
		if strings.HasPrefix(t, "OTP/") {
			qual = sim.OTPAltitude
			num = strings.TrimPrefix(t, "OTP/")
		}
		n, err := strconv.Atoi(num)
		if err != nil || n <= 0 || n > 600 {
			return 0, qual, false, "ALT: type hundreds, e.g. VFR/055."
		}
		return n * 100, qual, true, ""
	}
	n, err := strconv.Atoi(t)
	if err != nil || n <= 0 || n > 600 {
		return 0, sim.PlainAltitude, false, "ALT: type hundreds, e.g. 330."
	}
	return n * 100, sim.PlainAltitude, true, ""
}

// fpEditorRouteFixes returns the point fixes in a route for the sim's route
// amendment. SIDs, STARs, approaches and airways stay in the RTE text but are
// not fixes the sim can splice into the aircraft's route.
func fpEditorRouteFixes(route string, dep, arr av.ICAOAirportCode) []string {
	var fixes []string
	for _, field := range strings.Fields(strings.ToUpper(route)) {
		f, ok := fpEditorRouteFixToken(field)
		if !ok || f == string(dep) || f == string(arr) {
			continue
		}
		if db.DB != nil {
			if _, ok := db.DB.Airways[f]; ok {
				continue
			}
			if _, ok := db.DB.Fixes[f]; ok {
				fixes = append(fixes, f)
				continue
			}
			if _, ok := db.DB.Navaids[f]; ok {
				fixes = append(fixes, f)
				continue
			}
			if _, ok := db.DB.Airports[av.ICAOAirportCode(f)]; ok {
				fixes = append(fixes, f)
				continue
			}
		}
		if fpEditorNamesProcedure(f, dep, arr) {
			continue
		}
		fixes = append(fixes, f)
	}
	return fixes
}

// fpEditorRouteFixToken returns the fix a route token names, dropping the
// scenario modifiers that follow it (/a, /h, /ho, /ld, ...) and the runway
// tokens that name a departure runway rather than a fix. A latitude/longitude
// token keeps its slash.
func fpEditorRouteFixToken(token string) (string, bool) {
	token = strings.ToUpper(strings.TrimSpace(token))
	switch token {
	case "", "/.", "DCT", "..":
		return "", false
	}
	if parts := strings.Split(token, "/"); len(parts) >= 2 {
		c0, c1 := parts[0], parts[1]
		if len(c0) == 5 && (c0[4] == 'N' || c0[4] == 'S') &&
			len(c1) == 6 && (c1[5] == 'E' || c1[5] == 'W') &&
			fpEditorAllDigits(c0[:4]) && fpEditorAllDigits(c1[:5]) {
			return token, true
		}
		token = c0
	}
	if token == "" || strings.Contains(token, "-") {
		return "", false
	}
	return token, true
}

func fpEditorAllDigits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func fpEditorNamesProcedure(token string, dep, arr av.ICAOAirportCode) bool {
	if db.DB == nil {
		return false
	}
	base := av.ProcedureBase(token)
	for name := range db.DB.Airports[dep].SIDs {
		if name == token || av.ProcedureBase(name) == base {
			return true
		}
	}
	for name := range db.DB.Airports[arr].STARs {
		if name == token || av.ProcedureBase(name) == base {
			return true
		}
	}
	for name := range db.DB.Airports[arr].Approaches {
		if name == token || av.ProcedureBase(name) == base {
			return true
		}
	}
	return av.TokenNamesProcedure(db.Lookups{}, token)
}

// fpEditorApply sends the changed fields to the sim using the same calls the
// sim's own commands use, and reports what happened in the window.
func fpEditorApply(c *client.ControlClient, active bool) {
	e := &flightPlanEditor
	if !e.loaded || e.pending {
		return
	}
	e.pending = true
	e.status, e.isError = "", false
	gen := e.gen

	errs := &[]string{}
	addErr := func(msg string) { *errs = append(*errs, msg) }

	var spec sim.FlightPlanSpecifier
	spec.ApplyToAircraft.Set(true)
	specChanged := false

	typ := strings.ToUpper(strings.TrimSpace(e.typ))
	eq := strings.ToUpper(strings.TrimSpace(e.eq))
	typChanged := e.typ != e.origTYP
	eqChanged := e.eq != e.origEQ
	if typChanged || eqChanged {
		if !eqChanged {
			eq = sim.EquipmentSuffixForType(typ)
		}
		switch {
		case typ == "":
			addErr("TYP: type an aircraft type.")
		case !fpEditorKnownType(typ):
			addErr("TYP: unknown aircraft type.")
		case len(eq) > 1 || (len(eq) == 1 && (eq[0] < 'A' || eq[0] > 'Z')):
			addErr("EQ: type one letter.")
		default:
			spec.AircraftType.Set(typ)
			spec.EquipmentSuffix.Set(eq)
			if e.aircraftCount > 0 {
				spec.AircraftCount.Set(e.aircraftCount)
			}
			specChanged = true
		}
	}

	if e.spd != e.origSPD {
		n, err := strconv.Atoi(strings.TrimSpace(e.spd))
		if err != nil || n <= 0 || n > 1500 {
			addErr("SPD: type knots, e.g. 450.")
		} else {
			spec.CruiseSpeed.Set(n)
			specChanged = true
		}
	}

	if e.alt != e.origALT {
		alt, qual, ok, msg := fpEditorParseAltitude(e.alt)
		if !ok {
			addErr(msg)
		} else {
			spec.RequestedAltitude.Set(alt)
			spec.RequestedAltitudeQualifier.Set(qual)
			specChanged = true
			if active {
				spec.AssignedAltitude.Set(alt)
				spec.AssignedAltitudeQualifier.Set(qual)
			} else {
				addErr("ALT: filed altitude changed; no active track for the assigned altitude.")
			}
		}
	}

	if e.rmk != e.origRMK {
		spec.Remarks.Set(e.rmk)
		specChanged = true
	}

	dest := strings.ToUpper(strings.TrimSpace(e.dest))
	if dest != e.origDEST {
		if dest == "" {
			addErr("DEST: type an airport.")
		} else if !fpEditorKnownAirport(c, dest) {
			addErr("DEST: unknown airport.")
		} else {
			spec.ArrivalAirport.Set(av.ICAOAirportCode(dest))
			specChanged = true
		}
	}

	routeChanged := strings.Join(strings.Fields(e.rte), " ") != strings.Join(strings.Fields(e.origRTE), " ")
	if routeChanged {
		spec.Route.Set(e.rte)
		specChanged = true
	}

	// A Recycle click changes the flight plan's assigned code. Amend tells
	// the pilot to squawk it through the normal command path; without a
	// queued code an amend leaves the transponder alone.
	if e.bcnQueued {
		spec.ApplySquawkToAircraft.Set(true)
		specChanged = true
	}

	finish := func() {
		if flightPlanEditor.gen != gen {
			return
		}
		e.pending = false
		queuedBCN := e.bcnQueued
		if fp := c.State.GetFlightPlanForACID(e.acid); fp != nil {
			e.load(fp)
		}
		if len(*errs) > 0 {
			e.bcnQueued = queuedBCN
			e.status, e.isError = strings.Join(*errs, " "), true
		} else {
			e.bcnQueued = false
			e.status, e.isError = "Applied.", false
		}
	}

	if !specChanged {
		e.pending = false
		e.status, e.isError = "No changes to apply.", false
		return
	}

	c.ModifyFlightPlan(e.acid, spec, func(err error) {
		if flightPlanEditor.gen != gen {
			return
		}
		if err != nil {
			addErr("Amend: " + fpEditorError(err))
		}
		finish()
	})
}

// fpEditorRecycle asks the sim for a new beacon code from the flight plan's
// current code pool.
func fpEditorRecycle(c *client.ControlClient) {
	e := &flightPlanEditor
	if !e.loaded || e.pending {
		return
	}
	e.pending = true
	gen := e.gen
	var spec sim.FlightPlanSpecifier
	spec.ReassignSquawk.Set(true)
	c.ModifyFlightPlan(e.acid, spec, func(err error) {
		if flightPlanEditor.gen != gen {
			return
		}
		e.pending = false
		if err != nil {
			e.status, e.isError = "BCN: "+fpEditorError(err), true
			return
		}
		fp := c.State.GetFlightPlanForACID(e.acid)
		if fp == nil {
			e.status, e.isError = "This flight plan no longer exists.", true
			return
		}
		e.load(fp)
		e.bcnQueued = true
		e.status, e.isError = "New beacon code queued; press Amend to send it.", false
	})
}

func fpEditorKnownType(typ string) bool {
	if db.DB == nil {
		return true
	}
	_, ok := db.DB.AircraftPerformance[typ]
	return ok
}

func fpEditorKnownAirport(c *client.ControlClient, code string) bool {
	if code == "" {
		return false
	}
	if db.DB != nil {
		if _, ok := db.DB.LookupICAOAirport(av.ICAOAirportCode(code)); ok {
			return true
		}
	}
	if c != nil {
		if _, ok := c.State.Airports[av.ICAOAirportCode(code)]; ok {
			return true
		}
	}
	return false
}

func fpEditorError(err error) string {
	switch {
	case errors.Is(err, sim.ErrIllegalBeaconCode):
		return "illegal beacon code."
	case errors.Is(err, sim.ErrDuplicateBeacon):
		return "beacon code already in use."
	case errors.Is(err, sim.ErrIllegalACType):
		return "unknown aircraft type."
	case errors.Is(err, av.ErrUnknownAirport):
		return "unknown airport."
	case errors.Is(err, sim.ErrTrackIsNotActive):
		return "no active track."
	case errors.Is(err, sim.ErrNoMatchingFlightPlan):
		return "the flight plan no longer exists."
	case errors.Is(err, av.ErrOtherControllerHasTrack):
		return "another controller has the track."
	default:
		return err.Error()
	}
}
