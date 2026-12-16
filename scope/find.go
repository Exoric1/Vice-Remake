// scope/find.go
// Copyright(c) vice contributors, licensed under the GNU Public License, Version 3.
// SPDX: GPL-3.0-only

package scope

import (
	"fmt"
	"strings"

	av "github.com/mmp/vice/aviation"
	"github.com/mmp/vice/aviation/db"
	"github.com/mmp/vice/math"
)

// ScopeMarker is a named fix highlighted by the VATSIM-style .marker command.
type ScopeMarker struct {
	Name     string
	Location math.Point2LL
}

// FoundFix is a named point resolved from the navigation database for the
// .find command.
type FoundFix struct {
	Name     string
	Kind     string
	Location math.Point2LL
}

// Report returns the line shown in the command response area.
func (f FoundFix) Report() string {
	return fmt.Sprintf("FIND %s %s %s", f.Name, f.Kind, formatFindPosition(f.Location))
}

func formatFindPosition(p math.Point2LL) string {
	lat, lon := p[1], p[0]
	ns := "N"
	if lat < 0 {
		ns = "S"
		lat = -lat
	}
	ew := "E"
	if lon < 0 {
		ew = "W"
		lon = -lon
	}
	return fmt.Sprintf("%.4f%s %.4f%s", lat, ns, lon, ew)
}

// FindFix resolves a fix, navaid, airport, runway, lat/long, or FRD using the
// same navigation lookups as the rest of the scope.
func FindFix(ctx *Context, fix string) (FoundFix, bool) {
	if ctx == nil || ctx.Client == nil {
		return FoundFix{}, false
	}

	fields := strings.Fields(fix)
	if len(fields) != 1 {
		return FoundFix{}, false
	}
	fix = strings.ToUpper(fields[0])

	if db.DB == nil {
		// State.Locate dereferences the database for everything except
		// scenario-defined points.
		if _, ok := ctx.Client.State.Airports[av.ICAOAirportCode(fix)]; !ok {
			if _, ok := ctx.Client.State.Fixes[fix]; !ok {
				return FoundFix{}, false
			}
		}
	}

	loc, ok := ctx.Client.State.Locate(fix)
	if !ok {
		return FoundFix{}, false
	}

	found := FoundFix{Name: fix, Kind: "FIX", Location: loc}
	if _, ok := ctx.Client.State.Airports[av.ICAOAirportCode(fix)]; ok {
		found.Kind = "AIRPORT"
	} else if _, ok := ctx.Client.State.Fixes[fix]; ok {
		found.Kind = "FIX"
	} else if db.DB != nil {
		if n, ok := db.DB.Navaids[fix]; ok {
			found.Kind = n.Type
			if found.Kind == "" {
				found.Kind = "NAVAID"
			}
		} else if _, ok := db.DB.Airports[av.ICAOAirportCode(fix)]; ok {
			found.Kind = "AIRPORT"
		} else if _, ok := db.DB.LookupFAAAirport(av.FAAAirportCode(fix)); ok {
			found.Kind = "AIRPORT"
		} else if _, ok := db.DB.Fixes[fix]; ok {
			found.Kind = "FIX"
		} else if _, err := math.ParseLatLong([]byte(fix)); err == nil {
			found.Kind = "POSITION"
		} else if ident, rwy, ok := strings.Cut(fix, "/"); ok && ident != "" && rwy != "" {
			found.Kind = "RUNWAY"
		}
	}
	return found, true
}
