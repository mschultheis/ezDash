package history

// Compact downsamples and expires points and rewrites the file atomically.
// With cutoff = floor((now−Raw)/Resolution)·Resolution, points before cutoff
// become one mean per Resolution bucket, stamped at the bucket start; then
// points before now−Retention or after now+max(Resolution, 1m) and empty
// series are dropped. Compact is
// idempotent for a fixed now. On a write error the in-memory result is kept,
// the error is logged (once per distinct error) and returned.
func (s *Store) Compact() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	now := s.opts.Now().Unix()
	res := int64(s.policy.Resolution.Seconds())
	cutoff := floorDiv(now-int64(s.policy.Raw.Seconds()), res) * res
	lo, hi := s.window(now)

	for key, se := range s.series {
		se.points = expire(downsample(se.points, cutoff, res), lo, hi)
		if len(se.points) == 0 {
			delete(s.series, key)
		}
	}
	for qk, list := range s.byQuery {
		kept := list[:0]
		for _, se := range list {
			if len(se.points) > 0 {
				kept = append(kept, se)
			}
		}
		if len(kept) == 0 {
			delete(s.byQuery, qk)
		} else {
			s.byQuery[qk] = kept
		}
	}
	if len(s.series) < s.opts.MaxSeries {
		s.limitLogged = false
	}

	s.pending = s.pending[:0] // everything pending is in memory and gets rewritten
	if err := s.rewrite(); err != nil {
		if s.file != nil {
			_ = s.file.Close()
			s.file = nil
		}
		s.logWriteErr(err)
		return err
	}
	clear(s.errLogged)
	return nil
}

// downsample replaces points before cutoff (a multiple of res) by one mean
// per res bucket at the bucket start. pts is ascending; the result reuses it.
func downsample(pts []pt, cutoff, res int64) []pt {
	out := pts[:0]
	i := 0
	for i < len(pts) && pts[i].t < cutoff {
		b := floorDiv(pts[i].t, res) * res
		sum, n := 0.0, 0
		for i < len(pts) && pts[i].t < b+res {
			sum += pts[i].v
			n++
			i++
		}
		out = append(out, pt{b, sum / float64(n)})
	}
	return append(out, pts[i:]...)
}

// expire keeps the points of ascending pts within [lo, hi].
func expire(pts []pt, lo, hi int64) []pt {
	j := len(pts)
	for j > 0 && pts[j-1].t > hi {
		j--
	}
	pts = pts[:j]
	i := 0
	for i < len(pts) && pts[i].t < lo {
		i++
	}
	if i == 0 {
		return pts
	}
	return append(pts[:0], pts[i:]...)
}

func floorDiv(a, b int64) int64 {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}
