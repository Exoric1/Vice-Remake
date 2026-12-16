// scope/chat.go
// Copyright(c) vice contributors, licensed under the GNU Public License, Version 3.
// SPDX: GPL-3.0-only

package scope

import (
	"sort"
	"strings"
	"sync"
	"time"
)

// LastTxWindow is how long a station remains in the .lasttx list after its
// most recent transmission.
const LastTxWindow = 60 * time.Second

// ChatCommander is implemented by a scope that can run its dot commands from
// the CRC-style chat box.
type ChatCommander interface {
	ExecuteChatCommand(text string) (string, error)
}

var transmissionTracker struct {
	sync.Mutex
	last map[string]time.Time
}

// RecordTransmission records that station transmitted at time at. The clock
// is passed in so tests can use a deterministic clock.
func RecordTransmission(station string, at time.Time) {
	station = strings.ToUpper(strings.TrimSpace(station))
	if station == "" {
		return
	}
	transmissionTracker.Lock()
	defer transmissionTracker.Unlock()
	if transmissionTracker.last == nil {
		transmissionTracker.last = make(map[string]time.Time)
	}
	if old, ok := transmissionTracker.last[station]; !ok || at.After(old) {
		transmissionTracker.last[station] = at
	}
}

// RecentTransmissionStations returns the stations whose last transmission is
// within window of now, sorted alphabetically.
func RecentTransmissionStations(now time.Time, window time.Duration) []string {
	transmissionTracker.Lock()
	defer transmissionTracker.Unlock()
	cutoff := now.Add(-window)
	var stations []string
	for station, at := range transmissionTracker.last {
		if !at.Before(cutoff) && !at.After(now) {
			stations = append(stations, station)
		}
	}
	sort.Strings(stations)
	return stations
}

// LastTxReport returns the display line for .lasttx.
func LastTxReport(now time.Time) string {
	stations := RecentTransmissionStations(now, LastTxWindow)
	if len(stations) == 0 {
		return "LAST TX: NONE"
	}
	return "LAST TX: " + strings.Join(stations, " ")
}

// ClearTransmissions resets the transmission tracker, for example when a new
// simulation is loaded.
func ClearTransmissions() {
	transmissionTracker.Lock()
	defer transmissionTracker.Unlock()
	transmissionTracker.last = nil
}
