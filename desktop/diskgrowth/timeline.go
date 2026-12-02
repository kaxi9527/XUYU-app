package diskgrowth

import (
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

type Contributor struct {
	Category string `json:"category"`
	Path     string `json:"path"`
	Delta    int64  `json:"delta"`
}
type Point struct {
	Record
	Finished  time.Time     `json:"finished"`
	Day       string        `json:"day"`
	Root      string        `json:"root"`
	Free      uint64        `json:"free"`
	Total     uint64        `json:"total"`
	Error     string        `json:"error,omitempty"`
	Yesterday string        `json:"yesterday,omitempty"`
	UsedDelta int64         `json:"usedDelta"`
	Growth    []Contributor `json:"growth,omitempty"`
}

// Every completed sample compares with the last successful sample on the preceding local date.
func (h History) Timeline(records []Record, loc *time.Location) ([]Point, error) {
	result := make([]Point, 0, len(records))
	type dayEntries struct {
		today, prior *Entry
		date         string
	}
	byVolume := map[string]dayEntries{}
	for i := len(records) - 1; i >= 0; i-- {
		r := records[i]
		s, err := h.Read(r)
		if err != nil {
			return nil, err
		}
		day := s.Finished.In(loc)
		if s.Finished.IsZero() {
			day = r.Started.In(loc)
		}
		p := Point{Record: r, Day: day.Format(time.DateOnly), Root: s.Root, Finished: s.Finished, Free: s.Free, Total: s.Total, Error: s.Error}
		if s.Error == "" {
			last := byVolume[s.Root]
			if last.date != p.Day {
				last.prior = nil
				if last.date == day.AddDate(0, 0, -1).Format(time.DateOnly) {
					last.prior = last.today
				}
				last.date = p.Day
			}
			if prev := last.prior; prev != nil {
				p.Yesterday = prev.ID()
				p.UsedDelta = int64(s.Total-s.Free) - int64(prev.Total-prev.Free)
				p.Growth = topGrowth(prev, &s)
			}
			last.today = &s
			byVolume[s.Root] = last
		}
		result = append(result, p)
	}
	slices.Reverse(result)
	return result, nil
}

func topGrowth(previous, current *Entry) []Contributor {
	type key struct{ category, path string }
	deltas := map[key]int64{}
	for _, b := range previous.Buckets {
		deltas[key{b.Category, b.Path}] -= b.Bytes
	}
	for _, b := range current.Buckets {
		deltas[key{b.Category, b.Path}] += b.Bytes
	}
	var out []Contributor
	for k, d := range deltas {
		if d <= 0 || partial(k.path, previous.Issues) || partial(k.path, current.Issues) {
			continue
		}
		out = append(out, Contributor{k.category, k.path, d})
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Delta != b.Delta {
			return a.Delta > b.Delta
		}
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		return a.Category < b.Category
	})
	return out[:min(len(out), 3)]
}
func partial(path string, issues []Issue) bool {
	for _, i := range issues {
		sep := string(filepath.Separator)
		if path == i.Path || strings.HasPrefix(path, strings.TrimSuffix(i.Path, sep)+sep) || strings.HasPrefix(i.Path, strings.TrimSuffix(path, sep)+sep) {
			return true
		}
	}
	return false
}

func (h History) Range(records []Record, end, base string) (*Entry, *Entry, error) {
	if base == "" {
		return h.Pair(records, end)
	}
	var current, previous *Entry
	for _, r := range records {
		if r.ID != end && r.ID != base {
			continue
		}
		e, err := h.Read(r)
		if err != nil {
			return nil, nil, err
		}
		if r.ID == end {
			current = &e
		} else {
			previous = &e
		}
	}
	if current == nil || previous == nil {
		return nil, nil, fmt.Errorf("采样已过期或不存在，请重新选择")
	}
	if previous.Error != "" || current.Error != "" || previous.Root != current.Root || !previous.Started.Before(current.Started) {
		return nil, nil, fmt.Errorf("请选择同一磁盘上先后完成的两次采样")
	}
	return current, previous, nil
}
