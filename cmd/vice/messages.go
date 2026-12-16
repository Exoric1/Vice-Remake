// cmd/vice/messages.go
// Copyright(c) vice contributors, licensed under the GNU Public License, Version 3.
// SPDX: GPL-3.0-only

package main

import (
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	av "github.com/mmp/vice/aviation"
	"github.com/mmp/vice/client"
	"github.com/mmp/vice/gui"
	"github.com/mmp/vice/log"
	"github.com/mmp/vice/platform"
	"github.com/mmp/vice/renderer"
	"github.com/mmp/vice/scope"
	"github.com/mmp/vice/sim"
	"github.com/mmp/vice/speech"
	"github.com/mmp/vice/util"

	"github.com/AllenDang/cimgui-go/imgui"
)

type Message struct {
	contents string
	system   bool
	error    bool
	global   bool
}

var audioAlerts map[string]string = map[string]string{
	"Aircraft Check In": "Aircraft_Check_In.mp3",
	"Radio Static":      "fm-radio-static-82334_2.mp3",
}

type MessagesWindow struct {
	FontIdentifier             gui.FontIdentifier
	AudioAlertSelection        string
	ContactTransmissionsAlert  bool
	ReadbackTransmissionsAlert bool

	font             *gui.Font
	messages         []Message
	alertAudioIndex  map[string]int
	shouldAutoScroll bool

	// CRC-style chat box state.
	input            string
	selectedAircraft av.ADSBCallsign
	focusRequested   bool
	inputActive      bool
}

func NewMessagesWindow() *MessagesWindow {
	return &MessagesWindow{
		FontIdentifier: gui.FontIdentifier{Name: gui.Fonts.RobotoRegular, Size: 16},
	}
}

func (mp *MessagesWindow) Activate(r renderer.Renderer, p platform.Platform, lg *log.Logger) {
	if mp.font = gui.GetFont(mp.FontIdentifier.Name, mp.FontIdentifier.Size); mp.font == nil {
		mp.font = gui.GetDefaultFont()
		mp.FontIdentifier = mp.font.Id
	}

	mp.alertAudioIndex = make(map[string]int)
	for alert, path := range util.SortedMap(audioAlerts) {
		idx, err := p.AddMP3(util.LoadResourceBytes("audio/" + path))
		if err != nil {
			lg.Errorf("Error adding static audio effect: %v", err)
		}
		mp.alertAudioIndex[alert] = idx
	}

	if _, ok := mp.alertAudioIndex[mp.AudioAlertSelection]; !ok { // Not available (or unset)
		// Take the first one alphabetically.
		mp.AudioAlertSelection, _ = util.FirstSortedMapEntry(audioAlerts)
	}
}

func (mp *MessagesWindow) ResetSim(client *client.ControlClient, pl platform.Platform, lg *log.Logger) {
	mp.messages = nil
	mp.input = ""
	mp.selectedAircraft = ""
	mp.focusRequested = false
	mp.inputActive = false
	scope.ClearTransmissions()
}

var _ scope.UIDrawer = (*MessagesWindow)(nil)

func (mp *MessagesWindow) DisplayName() string { return "Chat" }

func (mp *MessagesWindow) DrawUI(p platform.Platform, config *platform.Config) {
	if newFont, changed := gui.DrawFontSizeSelector(&mp.FontIdentifier); changed {
		mp.font = newFont
	}

	imgui.Text("Open/focus chat: ` (backtick), Tab toggles the chat box")
	imgui.Text("Type an aircraft callsign and press ` to select it; Esc clears the selection")

	imgui.Separator()
	if imgui.BeginCombo("Audio alert", mp.AudioAlertSelection) {
		for alert := range util.SortedMap(audioAlerts) {
			if imgui.SelectableBoolV(alert, alert == mp.AudioAlertSelection, 0, imgui.Vec2{}) {
				mp.AudioAlertSelection = alert
				p.PlayAudioOnce(mp.alertAudioIndex[alert])
			}
		}
		imgui.EndCombo()
	}
	imgui.Checkbox("Play audio alert after pilot initial contact transmissions", &mp.ContactTransmissionsAlert)
	imgui.Checkbox("Play audio alert after pilot readback transmissions", &mp.ReadbackTransmissionsAlert)
}

func (msg *Message) Color() renderer.RGB {
	switch {
	case msg.error:
		return renderer.RGB{.9, .1, .1}
	case msg.global, msg.system:
		return renderer.RGB{0.012, 0.78, 0.016}
	default:
		return renderer.RGB{1, 1, 1}
	}
}

func (msg *Message) ImguiColor() imgui.Vec4 {
	c := msg.Color()
	return imgui.Vec4{X: c.R, Y: c.G, Z: c.B, W: 1}
}

// chatHandleScopeHotkeys is installed as the scope keyboard hook so that Tab
// and the chat open/select key operate the chat box instead of being typed
// into the STARS/ERAM command line.
func chatHandleScopeHotkeys(ctx *scope.Context, config *Config) {
	if ctx == nil || ctx.Keyboard == nil || config == nil {
		return
	}
	kb := ctx.Keyboard
	consume := func(key imgui.Key) {
		delete(kb.Pressed, key)
		switch key {
		case imgui.KeyGraveAccent:
			kb.Input = strings.ReplaceAll(kb.Input, "`", "")
		case imgui.KeyTab:
			kb.Input = strings.ReplaceAll(kb.Input, "\t", "")
		}
	}

	if kb.WasPressed(imgui.KeyTab) {
		if ui.showMessages {
			ui.showMessages = false
			config.MessagesWindow.inputActive = false
			config.MessagesWindow.focusRequested = false
		} else {
			ui.showMessages = true
			config.MessagesWindow.focusRequested = true
		}
		consume(imgui.KeyTab)
		return
	}

	openKey := config.ChatOpenKey
	if openKey == imgui.KeyNone {
		openKey = imgui.KeyGraveAccent
	}
	if kb.WasPressed(openKey) {
		if !ui.showMessages {
			ui.showMessages = true
		}
		config.MessagesWindow.focusRequested = true
		consume(openKey)
	}
}

// matchAircraftTracks returns the tracked aircraft whose callsign or ACID
// contains query. An exact match wins immediately.
func matchAircraftTracks(query string, tracks map[av.ADSBCallsign]*sim.Track) []av.ADSBCallsign {
	q := strings.ToUpper(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	matches := make(map[av.ADSBCallsign]struct{})
	for callsign, trk := range tracks {
		cs := strings.ToUpper(string(callsign))
		acid := ""
		if trk != nil && trk.FlightPlan != nil {
			acid = strings.ToUpper(string(trk.FlightPlan.ACID))
		}
		if cs == q || acid == q {
			return []av.ADSBCallsign{callsign}
		}
		if strings.Contains(cs, q) || (acid != "" && strings.Contains(acid, q)) {
			matches[callsign] = struct{}{}
		}
	}
	result := make([]av.ADSBCallsign, 0, len(matches))
	for cs := range matches {
		result = append(result, cs)
	}
	slices.Sort(result)
	return result
}

// stripChatKeyChar removes the character inserted by the aircraft-select key
// from the chat input.
func stripChatKeyChar(text string, key imgui.Key) string {
	if key == imgui.KeyGraveAccent {
		if idx := strings.LastIndex(text, "`"); idx >= 0 {
			return text[:idx] + text[idx+1:]
		}
	}
	return text
}

func (mp *MessagesWindow) selectAircraft(c *client.ControlClient, lg *log.Logger) {
	query := strings.TrimSpace(mp.input)
	if query == "" {
		if mp.selectedAircraft != "" {
			mp.selectedAircraft = ""
		}
		return
	}
	if c == nil {
		return
	}
	matches := matchAircraftTracks(query, c.State.Tracks)
	switch len(matches) {
	case 0:
		mp.messages = append(mp.messages, Message{contents: "NO AIRCRAFT: " + strings.ToUpper(query), error: true})
		mp.shouldAutoScroll = true
	case 1:
		mp.selectedAircraft = matches[0]
		mp.input = ""
		if lg != nil {
			lg.Debug("chat aircraft selected", slog.String("callsign", string(matches[0])))
		}
	default:
		var names []string
		for i, cs := range matches {
			if i >= 6 {
				names = append(names, "...")
				break
			}
			names = append(names, string(cs))
		}
		mp.messages = append(mp.messages, Message{
			contents: "AMBIGUOUS AIRCRAFT: " + strings.Join(names, " "),
			error:    true,
		})
		mp.shouldAutoScroll = true
	}
}

func (mp *MessagesWindow) submitChat(c *client.ControlClient, activeRadarScope scope.Scope, lg *log.Logger) {
	text := strings.TrimSpace(mp.input)
	mp.input = ""
	if text == "" {
		return
	}

	if strings.HasPrefix(text, ".") {
		fields := strings.Fields(text)
		cmd := ""
		if len(fields) > 0 {
			cmd = strings.ToLower(fields[0])
		}
		switch cmd {
		case ".clear":
			mp.messages = nil
			return
		case ".lasttx":
			mp.messages = append(mp.messages, Message{contents: scope.LastTxReport(time.Now()), system: true})
			mp.shouldAutoScroll = true
			return
		}
		if commander, ok := activeRadarScope.(scope.ChatCommander); ok {
			output, err := commander.ExecuteChatCommand(text)
			if err != nil {
				mp.messages = append(mp.messages, Message{contents: "ERR: " + err.Error(), error: true})
				mp.shouldAutoScroll = true
				return
			}
			if output = strings.TrimSpace(output); output != "" {
				mp.messages = append(mp.messages, Message{contents: output, system: true})
				mp.shouldAutoScroll = true
			}
			return
		}
		mp.messages = append(mp.messages, Message{contents: "COMMAND NOT AVAILABLE", error: true})
		mp.shouldAutoScroll = true
		return
	}

	if c == nil {
		return
	}
	if strings.HasPrefix(text, "/") {
		text = strings.TrimSpace(strings.TrimPrefix(text, "/"))
		if text == "" {
			return
		}
	} else if mp.selectedAircraft != "" {
		text = string(mp.selectedAircraft) + ": " + text
	}
	c.SendGlobalMessage(text)
}

func (mp *MessagesWindow) DrawWindow(show *bool, p platform.Platform, config *Config, c *client.ControlClient,
	activeRadarScope scope.Scope, unpinnedWindows map[string]struct{}, lg *log.Logger) {
	if !*show {
		mp.inputActive = false
		return
	}

	// Tab closes the chat box even while the text field has focus.
	if mp.inputActive && imgui.IsKeyPressedBool(imgui.KeyTab) {
		*show = false
		mp.inputActive = false
		mp.focusRequested = false
		return
	}

	imgui.SetNextWindowSizeConstraints(imgui.Vec2{360, 180}, imgui.Vec2{4096, 4096})
	if mp.font != nil {
		gui.PushFont(mp.font)
	}
	imgui.BeginV("Chat", show, 0)
	drawPinButton("Messages", unpinnedWindows, p)

	style := imgui.CurrentStyle()
	avail := imgui.ContentRegionAvail()
	rowHeight := imgui.FrameHeight()
	logHeight := avail.Y - rowHeight - style.ItemSpacing().Y - 4
	if logHeight < 60 {
		logHeight = 60
	}

	if imgui.BeginChildStrV("##chat_scroll", imgui.Vec2{X: avail.X, Y: logHeight}, 1, 0) {
		for _, msg := range mp.messages {
			color := msg.ImguiColor()
			imgui.PushStyleColorVec4(imgui.ColText, color)
			imgui.PushTextWrapPos()
			imgui.TextUnformatted(msg.contents)
			imgui.PopTextWrapPos()
			imgui.PopStyleColor()
		}
		if mp.shouldAutoScroll {
			imgui.SetScrollHereYV(1.0)
			mp.shouldAutoScroll = false
		}
	}
	imgui.EndChild()

	// Aircraft/strip selection box on the left.
	selectWidth := float32(96)
	imgui.BeginChildStrV("##chat_aircraft", imgui.Vec2{X: selectWidth, Y: rowHeight}, 1, 0)
	if mp.selectedAircraft != "" {
		imgui.TextUnformatted(string(mp.selectedAircraft))
	} else {
		imgui.PushStyleColorVec4(imgui.ColText, imgui.Vec4{0.6, 0.6, 0.6, 1})
		imgui.TextUnformatted("AIRCRAFT")
		imgui.PopStyleColor()
	}
	imgui.EndChild()
	imgui.SameLine()

	closeTextWidth := imgui.CalcTextSize("X").X
	closeWidth := closeTextWidth + 2*style.FramePadding().X
	avail = imgui.ContentRegionAvail()
	inputWidth := avail.X - closeWidth - style.ItemSpacing().X
	if inputWidth < 80 {
		inputWidth = 80
	}
	imgui.SetNextItemWidth(inputWidth)

	selectKey := imgui.KeyNone
	if config != nil {
		selectKey = config.AircraftSelectKey
		if selectKey == imgui.KeyNone {
			selectKey = imgui.KeyGraveAccent
		}
	}
	selectPressed := mp.inputActive && selectKey != imgui.KeyNone && imgui.IsKeyPressedBool(selectKey)
	clearSelection := mp.inputActive && imgui.IsKeyPressedBool(imgui.KeyEscape)

	if mp.focusRequested {
		imgui.SetKeyboardFocusHere()
		mp.focusRequested = false
	}
	entered := imgui.InputTextWithHint("##chat_input", "Message or .command", &mp.input,
		imgui.InputTextFlagsEnterReturnsTrue, nil)
	mp.inputActive = imgui.IsItemActive()

	if selectPressed {
		mp.input = stripChatKeyChar(mp.input, selectKey)
		mp.selectAircraft(c, lg)
	} else if entered {
		mp.submitChat(c, activeRadarScope, lg)
	}
	if clearSelection {
		mp.selectedAircraft = ""
	}

	imgui.SameLine()
	if imgui.Button("X") {
		*show = false
		mp.inputActive = false
		mp.focusRequested = false
	}

	imgui.End()
	if mp.font != nil {
		gui.PopFont()
	}
}

func (mp *MessagesWindow) ProcessEvents(playSound, showSimLogging bool, events []sim.Event, c *client.ControlClient,
	p platform.Platform, lg *log.Logger) {
	for _, event := range events {
		switch event.Type {
		case sim.RadioTransmissionEvent:
			// Record every station that transmits so .lasttx reflects all
			// radio traffic, not only messages shown to this controller.
			if event.ADSBCallsign != "" {
				scope.RecordTransmission(string(event.ADSBCallsign), time.Now())
			}

			toUs := c.State.UserControlsPosition(event.ToController)

			priv := c.State.TCWIsPrivileged(c.State.UserTCW)
			if !toUs && !priv {
				break
			}

			prefix := ""
			if priv {
				prefix = "[to " + string(event.ToController) + "] "
			}

			var msg Message
			if event.RadioTransmissionType == speech.RadioTransmissionContact {
				msg = Message{contents: prefix + event.WrittenText}
				if playSound && mp.ContactTransmissionsAlert {
					p.PlayAudioOnce(mp.alertAudioIndex[mp.AudioAlertSelection])
				}
			} else {
				if len(event.WrittenText) > 0 {
					event.WrittenText = strings.ToUpper(event.WrittenText[:1]) + event.WrittenText[1:]
				}
				msg = Message{
					contents: prefix + event.WrittenText,
					error:    event.RadioTransmissionType == speech.RadioTransmissionUnexpected || event.RadioTransmissionType == speech.RadioTransmissionMixUp,
				}
				if playSound && mp.ReadbackTransmissionsAlert {
					p.PlayAudioOnce(mp.alertAudioIndex[mp.AudioAlertSelection])
				}
			}
			lg.Debug("radio_transmission", slog.String("adsb_callsign", string(event.ADSBCallsign)),
				slog.Any("message", msg))
			mp.messages = append(mp.messages, msg)
			mp.shouldAutoScroll = true

		case sim.GlobalMessageEvent:
			mp.messages = append(mp.messages, Message{contents: event.WrittenText, global: true})
			mp.shouldAutoScroll = true

		case sim.StatusMessageEvent:
			// If ToController is set, only show to that controller (or privileged)
			if event.ToController != "" {
				toUs := c.State.UserControlsPosition(event.ToController)
				if !toUs && !c.State.TCWIsPrivileged(c.State.UserTCW) {
					break
				}
			}

			// Don't spam the same message repeatedly; look in the most recent 5.
			if !recentMessageContains(mp.messages, event.WrittenText) {
				mp.messages = append(mp.messages,
					Message{
						contents: event.WrittenText,
						system:   true,
					})
				mp.shouldAutoScroll = true
			}

		case sim.ErrorMessageEvent:
			// If ToController is set, only show to that controller (or privileged)
			if event.ToController != "" {
				toUs := c.State.UserControlsPosition(event.ToController)
				if !toUs && !c.State.TCWIsPrivileged(c.State.UserTCW) {
					break
				}
			}

			mp.messages = append(mp.messages,
				Message{
					contents: event.WrittenText,
					error:    true,
				})
			mp.shouldAutoScroll = true

		case sim.SimLogMessageEvent:
			if showSimLogging {
				mp.messages = append(mp.messages, Message{contents: event.WrittenText, system: true})
				mp.shouldAutoScroll = true
			}

		case sim.STTCommandEvent:
			// Display the controller's STT transcript and resulting command
			if event.STTTranscript != "" || event.STTCommand != "" {
				msg := fmt.Sprintf("STT: %q -> %s", event.STTTranscript, event.STTCommand)
				mp.messages = append(mp.messages,
					Message{
						contents: msg,
						system:   true,
					})
				mp.shouldAutoScroll = true
			}
		}
	}
}

func recentMessageContains(messages []Message, contents string) bool {
	n := len(messages)
	start := max(0, n-5)
	if n == 0 {
		return false
	}
	return slices.ContainsFunc(messages[start:], func(m Message) bool { return m.contents == contents })
}
