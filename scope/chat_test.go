// scope/chat_test.go
// Copyright(c) vice contributors, licensed under the GNU Public License, Version 3.
// SPDX: GPL-3.0-only

package scope

import (
	"slices"
	"testing"
	"time"
)

func TestTransmissionTracker(t *testing.T) {
	ClearTransmissions()
	defer ClearTransmissions()

	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	RecordTransmission("UAL456", now.Add(-10*time.Second))
	RecordTransmission("AAL123", now.Add(-50*time.Second))
	RecordTransmission("DAL789", now.Add(-61*time.Second))
	RecordTransmission("", now)

	if got, want := RecentTransmissionStations(now, LastTxWindow), []string{"AAL123", "UAL456"}; !slices.Equal(got, want) {
		t.Fatalf("recent stations: got %v, want %v", got, want)
	}
	if got, want := LastTxReport(now), "LAST TX: AAL123 UAL456"; got != want {
		t.Errorf("LastTxReport: got %q, want %q", got, want)
	}

	// A newer transmission keeps an older station in the window, and a window
	// boundary transmission is included.
	RecordTransmission("AAL123", now.Add(5*time.Second))
	RecordTransmission("SKW111", now.Add(-55*time.Second))
	if got, want := RecentTransmissionStations(now.Add(5*time.Second), LastTxWindow),
		[]string{"AAL123", "SKW111", "UAL456"}; !slices.Equal(got, want) {
		t.Errorf("recent stations after update: got %v, want %v", got, want)
	}

	// After the window passes, all stations expire.
	ClearTransmissions()
	if got, want := LastTxReport(now), "LAST TX: NONE"; got != want {
		t.Errorf("empty LastTxReport: got %q, want %q", got, want)
	}
}
