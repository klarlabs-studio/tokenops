package plans

import (
	"math"
	"sort"
	"strings"
	"time"
)

// Demand without early resets.
//
// The readings show the windows as they happened, early resets included:
// a reset credit the operator redeemed, or a reset the vendor gave. A
// larger tier would not have needed the operator's credit, and the share
// the window showed after a reset started again from zero. Replaying a
// larger tier on those windows split the demand in two and judged each half
// alone, so a week that took three allowances read as three easy weeks.
//
// demandInstancesOf replays the same readings with each early reset undone:
// the share before a reset carries into the shares after it, and the
// window keeps the schedule it had before the reset. The plan in force
// keeps the windows as they happened (its lockouts were real, and an early
// reset ended them); the other tiers are judged on this demand. A reset the
// vendor gave everyone would have reached those tiers too, so for them the
// figures err high, never low.

// demandInstancesOf is instancesOf with every early reset undone, and the
// number of early resets it undid. A window kind with no early reset keeps
// its instances as they are.
func demandInstancesOf(rs []QuotaReading, factorAt func(time.Time, time.Duration) (float64, bool)) ([]windowInstance, int) {
	observed := instancesOf(rs, factorAt)
	byLabel := demandPoints(rs, factorAt)
	out := make([]windowInstance, 0, len(observed))
	undone := 0
	rebuilt := map[string]bool{}
	for label, pts := range byLabel {
		ws, n := undoEarlyResets(label, pts)
		if n == 0 {
			continue
		}
		undone += n
		rebuilt[label] = true
		out = append(out, ws...)
	}
	for _, w := range observed {
		if !rebuilt[w.label] {
			out = append(out, w)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].reset.Equal(out[j].reset) {
			return out[i].reset.Before(out[j].reset)
		}
		return out[i].label < out[j].label
	})
	return out, undone
}

// demandPoint is one reading of one window kind: its share, the demand
// that share is on the base tier, and the reset it reported.
type demandPoint struct {
	at       time.Time
	pct      float64
	demand   float64
	reset    time.Time
	duration time.Duration
}

// demandPoints are each window kind's readings in time order, scaled as
// instancesOf scales them.
func demandPoints(rs []QuotaReading, factorAt func(time.Time, time.Duration) (float64, bool)) map[string][]demandPoint {
	out := map[string][]demandPoint{}
	for _, r := range rs {
		for _, w := range r.Windows {
			if w.Label == "" || w.ResetsAt.IsZero() || w.Duration <= 0 || strings.Contains(w.Label, "spend limit") {
				continue
			}
			f, ok := factorAt(r.At, w.Duration)
			if !ok || f <= 0 {
				continue
			}
			out[w.Label] = append(out[w.Label], demandPoint{at: r.At, pct: w.UsedPct,
				demand: w.UsedPct / 100 * f, reset: w.ResetsAt, duration: w.Duration})
		}
	}
	for _, pts := range out {
		sort.SliceStable(pts, func(i, j int) bool { return pts[i].at.Before(pts[j].at) })
	}
	return out
}

// undoEarlyResets rebuilds one window kind's instances on the schedule it
// would have kept without its early resets, and how many it undid; none
// undone leaves the caller's instances in place.
//
// carry is the demand earlier segments of the current window left: an
// early reset adds the share the window had reached, so the shares after
// it count on top. A window that passes its reset with no reset in the
// readings continues in the next one, so the share it had then is taken
// off what follows.
func undoEarlyResets(label string, pts []demandPoint) ([]windowInstance, int) {
	if len(pts) == 0 {
		return nil, 0
	}
	undone := 0
	var out []windowInstance
	cur := &windowInstance{label: label, duration: pts[0].duration, reset: pts[0].reset}
	carry, segPeak := 0.0, 0.0
	for i, p := range pts {
		if i > 0 {
			prev := pts[i-1]
			restarted := p.reset.Sub(prev.reset) >= instanceResetGranularity
			_, early := DetectEarlyReset(vendorWindowOf(label, prev), vendorWindowOf(label, p), false)
			early = early && !rebounds(vendorWindowOf(label, prev), vendorWindowOf(label, p), laterWindows(label, pts[i+1:]))
			if early {
				undone++
			}
			switch {
			case !p.at.Before(cur.reset):
				out = append(out, finish(*cur))
				next := cur.reset
				for !next.After(p.at) {
					next = next.Add(p.duration)
				}
				if p.reset.After(p.at) && !p.reset.After(next.Add(instanceResetGranularity)) {
					next = p.reset
				}
				cur = &windowInstance{label: label, duration: p.duration, reset: next}
				if restarted || early {
					carry, segPeak = 0, 0
				} else {
					carry = -prev.demand
				}
			case restarted || early:
				carry += segPeak
				segPeak = 0
			}
		}
		segPeak = math.Max(segPeak, p.demand)
		cur.points = append(cur.points, windowPoint{at: p.at, demand: math.Max(0, carry+p.demand)})
	}
	out = append(out, finish(*cur))
	return out, undone
}

// vendorWindowOf is a demand point as the early-reset check reads it.
func vendorWindowOf(label string, p demandPoint) VendorWindow {
	return VendorWindow{Name: label, UsedPct: p.pct, ObservedAt: p.at, ResetsAt: p.reset, Duration: p.duration}
}

// finish sets an instance's peak.
func finish(w windowInstance) windowInstance {
	for _, p := range w.points {
		w.peak = math.Max(w.peak, p.demand)
	}
	return w
}

// laterWindows is the demand points after a reading, as the early-reset
// check reads them.
func laterWindows(label string, pts []demandPoint) []VendorWindow {
	out := make([]VendorWindow, len(pts))
	for i, p := range pts {
		out[i] = vendorWindowOf(label, p)
	}
	return out
}
