// sim/route_amend.go
// Copyright(c) vice contributors, licensed under the GNU Public License, Version 3.
// SPDX: GPL-3.0-only

package sim

import (
	"fmt"
	"slices"
	"strings"

	av "github.com/mmp/vice/aviation"
	"github.com/mmp/vice/aviation/db"
	"github.com/mmp/vice/util"
)

// flightPlanRouteWaypoints turns a route entered in the flight plan editor into
// the waypoints an aircraft can fly. It resolves fixes, airways, and the SID,
// STAR and approach names that the route carries. A route is accepted even if
// none of its fixes are on the aircraft's old route; every fix must resolve,
// and an unknown fix is reported by name.
func (s *Sim) flightPlanRouteWaypoints(fp *FlightPlan, ac *Aircraft, route string) (av.WaypointArray, error) {
	if db.DB == nil {
		return nil, fmt.Errorf("route data is unavailable.")
	}

	route = strings.ReplaceAll(strings.ToUpper(strings.TrimSpace(route)), "..", " ")
	fields := strings.Fields(route)
	if len(fields) == 0 {
		return nil, fmt.Errorf("route is empty.")
	}

	dep, arr := fp.DepartureAirport, fp.ArrivalAirport
	depAp, arrAp := db.DB.Airports[dep], db.DB.Airports[arr]
	var wps av.WaypointArray

	for i := 0; i < len(fields); i++ {
		token := routeFixToken(fields[i])
		switch token {
		case "", "DCT", "/.", "..":
			continue
		}

		if sid, ok := depAp.SIDs[token]; ok {
			transition := ""
			if i+1 < len(fields) {
				if _, ok := sid.EnrouteTransitions[fields[i+1]]; ok {
					transition = fields[i+1]
					i++
				}
			}
			exit := ""
			if i+1 < len(fields) {
				exit = fields[i+1]
			}
			if sidWps, err := sid.Waypoints(ac.DepartureRunway, transition, exit); err == nil && len(sidWps) > 0 {
				wps = av.SpliceRoutes(wps, sidWps)
				if i+1 < len(fields) && fields[i+1] == sidWps[len(sidWps)-1].Fix {
					i++
				}
			} else if len(sid.Common) > 0 {
				wps = av.SpliceRoutes(wps, sid.Common)
			}
			continue
		}

		if star, ok := arrAp.STARs[token]; ok {
			var starWps av.WaypointArray
			if i > 0 {
				if tr, ok := star.Transitions[fields[i-1]]; ok {
					starWps = tr.Clone()
				}
			}
			if len(starWps) == 0 {
				for _, name := range util.SortedMapKeys(star.Transitions) {
					tr := star.Transitions[name]
					if (i > 0 && slices.ContainsFunc(tr, func(wp av.Waypoint) bool { return wp.Fix == fields[i-1] })) ||
						(i+1 < len(fields) && slices.ContainsFunc(tr, func(wp av.Waypoint) bool { return wp.Fix == fields[i+1] })) {
						starWps = tr.Clone()
						break
					}
				}
			}
			if len(starWps) == 0 {
				starWps = star.Common.Clone()
			}
			if ac.Nav.Approach.Assigned != nil {
				if rwyWps, ok := star.RunwayWaypoints[ac.Nav.Approach.Assigned.Runway]; ok {
					starWps = av.SpliceRoutes(starWps, rwyWps)
				}
			}
			if len(starWps) > 0 {
				wps = av.SpliceRoutes(wps, starWps)
			}
			continue
		}

		if appr, ok := arrAp.Approaches[token]; ok {
			if len(appr.Waypoints) > 0 {
				wps = av.SpliceRoutes(wps, appr.Waypoints[0])
			}
			continue
		}
		if ap := s.State.Airports[arr]; ap != nil {
			if appr, ok := ap.Approaches[token]; ok && appr != nil {
				if len(appr.Waypoints) > 0 {
					wps = av.SpliceRoutes(wps, appr.Waypoints[0])
				}
				continue
			}
		}

		if _, ok := s.State.Airways(token); ok {
			if len(wps) > 0 {
				wps[len(wps)-1].InitExtra().Airway = token
			}
			continue
		}

		if _, ok := s.State.Locate(token); !ok {
			return nil, fmt.Errorf("unknown fix %q.", token)
		}
		wps = append(wps, av.Waypoint{Fix: token})
	}

	wps = av.TrimDepartureAirportWaypoints(db.Lookups{}, wps, dep)
	wps = av.TrimDestinationAirportWaypoints(db.Lookups{}, wps, arr)
	wps = slices.CompactFunc(wps, func(a, b av.Waypoint) bool { return a.Fix == b.Fix })
	if len(wps) > 0 && !strings.HasPrefix(wps[len(wps)-1].Fix, "_") {
		wps = append(wps, av.Waypoint{Fix: string(arr)})
	}

	wps = wps.InitializeLocations(s.State, ac.Nav.FlightState.NmPerLongitude,
		ac.Nav.FlightState.MagneticVariation, true, nil)
	if len(wps) == 0 {
		return nil, fmt.Errorf("route has no fixes.")
	}
	return wps, nil
}

// routeFixToken drops the scenario modifiers that follow a fix, such as /a,
// /h and /ld. A latitude/longitude token keeps its slash.
func routeFixToken(token string) string {
	token = strings.ToUpper(strings.TrimSpace(token))
	parts := strings.Split(token, "/")
	if len(parts) < 2 {
		return token
	}
	c0, c1 := parts[0], parts[1]
	if len(c0) == 5 && (c0[4] == 'N' || c0[4] == 'S') &&
		len(c1) == 6 && (c1[5] == 'E' || c1[5] == 'W') &&
		allDigits(c0[:4]) && allDigits(c1[:5]) {
		return token
	}
	return c0
}

func allDigits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
