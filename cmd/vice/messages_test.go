// cmd/vice/messages_test.go
// Copyright(c) vice contributors, licensed under the GNU Public License, Version 3.
// SPDX: GPL-3.0-only

package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	av "github.com/mmp/vice/aviation"
	"github.com/mmp/vice/scope"
	"github.com/mmp/vice/sim"

	"github.com/AllenDang/cimgui-go/imgui"
)

func TestMatchAircraftTracks(t *testing.T) {
	tracks := map[av.ADSBCallsign]*sim.Track{
		"AAL123": {FlightPlan: &sim.FlightPlan{ACID: "AAL123"}},
		"AAL456": {FlightPlan: &sim.FlightPlan{ACID: "AAL456"}},
		"UAL789": {FlightPlan: &sim.FlightPlan{ACID: "UAL789"}},
	}

	if got := matchAircraftTracks("UAL", tracks); !slices.Equal(got, []av.ADSBCallsign{"UAL789"}) {
		t.Errorf("unique partial match: %v", got)
	}
	if got := matchAircraftTracks("AAL123", tracks); !slices.Equal(got, []av.ADSBCallsign{"AAL123"}) {
		t.Errorf("exact match: %v", got)
	}
	if got := matchAircraftTracks("AAL", tracks); !slices.Equal(got, []av.ADSBCallsign{"AAL123", "AAL456"}) {
		t.Errorf("ambiguous match: %v", got)
	}
	if got := matchAircraftTracks("XYZ", tracks); len(got) != 0 {
		t.Errorf("no match: %v", got)
	}
}

func TestChatInputHelpers(t *testing.T) {
	if got := stripChatKeyChar("AAL1`", imgui.KeyGraveAccent); got != "AAL1" {
		t.Errorf("stripChatKeyChar: %q", got)
	}
	if got := stripChatKeyChar("AAL1", imgui.KeyGraveAccent); got != "AAL1" {
		t.Errorf("stripChatKeyChar without key: %q", got)
	}

	scope.ClearTransmissions()
	defer scope.ClearTransmissions()
	scope.RecordTransmission("AAL123", time.Now().Add(-5*time.Second))

	mp := NewMessagesWindow()
	mp.input = ".lasttx"
	mp.submitChat(nil, nil, nil)
	if len(mp.messages) != 1 || mp.messages[0].contents != "LAST TX: AAL123" || !mp.messages[0].system {
		t.Errorf("chat .lasttx: %+v", mp.messages)
	}

	mp.input = ".clear"
	mp.submitChat(nil, nil, nil)
	if len(mp.messages) != 0 {
		t.Errorf("chat .clear left messages: %+v", mp.messages)
	}

	mp.input = ".notacommand"
	mp.submitChat(nil, nil, nil)
	if len(mp.messages) != 1 || !mp.messages[0].error ||
		!strings.Contains(mp.messages[0].contents, "COMMAND NOT AVAILABLE") {
		t.Errorf("unknown chat command: %+v", mp.messages)
	}
}
