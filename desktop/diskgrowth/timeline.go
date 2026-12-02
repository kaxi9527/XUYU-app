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
type Trend struct {
	Contributor
	Days int `json:"days"`
}
type Balance struct {
	Growth       []Contributor `json:"growth,omitempty"`
	Decrease     []Contributor `json:"decrease,omitempty"`
	UsedDelta    int64         `json:"usedDelta"`
	Attributed   int64         `json:"attributed"`
	Unattributed int64         `json:"unattributed"`
}
type Point struct {
	Record
	Finished  time.Time `json:"finished"`
	Day       string    `json:"day"`
	Root      string    `json:"root"`
	Free      uint64    `json:"free"`
	Total     uint64    `json:"total"`
	Error     string    `json:"error,omitempty"`
	Yesterday string    `json:"yesterday,omitempty"`
	Balance
	Trend *Trend `json:"trend,omitempty"`
}

// Every completed sample compares with the last successful sample on the preceding local date.
func (h History) Timeline(records []Record, loc *time.Location) ([]Point, error) {
	result := make([]Point, 0, len(records))
	type dayEntries struct {
		today, prior             *Entry
		date                     string
		todayTrends, priorTrends map[bucketKey]Trend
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
				last.priorTrends = nil
				if last.date == day.AddDate(0, 0, -1).Format(time.DateOnly) {
					last.prior = last.today
					last.priorTrends = last.todayTrends
				}
				last.date = p.Day
			}
			if prev := last.prior; prev != nil {
				p.Yesterday = prev.ID()
				var rows []Contributor
				p.Balance, rows = compareSpace(prev, &s)
				last.todayTrends = map[bucketKey]Trend{}
				for _, row := range rows {
					if row.Delta <= 0 {
						break
					}
					k := bucketKey{row.Category, row.Path}
					t := last.priorTrends[k]
					t = Trend{Contributor{row.Category, row.Path, t.Delta + row.Delta}, t.Days + 1}
					last.todayTrends[k] = t
					if t.Days >= 2 && (p.Trend == nil || t.Days > p.Trend.Days || t.Days == p.Trend.Days && t.Delta > p.Trend.Delta) {
						p.Trend = &t
					}
				}
			} else {
				last.todayTrends = nil
			}
			last.today = &s
			byVolume[s.Root] = last
		}
		result = append(result, p)
	}
	slices.Reverse(result)
	return result, nil
}

type bucketKey struct{ category, path string }

func CompareSpace(previous, current *Entry) Balance {
	b, _ := compareSpace(previous, current)
	return b
}
func compareSpace(previous, current *Entry) (Balance, []Contributor) {
	deltas := map[bucketKey]int64{}
	for _, b := range previous.Buckets {
		deltas[bucketKey{b.Category, b.Path}] -= b.Bytes
	}
	for _, b := range current.Buckets {
		deltas[bucketKey{b.Category, b.Path}] += b.Bytes
	}
	var out []Contributor
	balance := Balance{UsedDelta: int64(current.Total-current.Free) - int64(previous.Total-previous.Free)}
	for k, d := range deltas {
		if d == 0 || partial(k.path, previous.Issues) || partial(k.path, current.Issues) {
			continue
		}
		out = append(out, Contributor{k.category, k.path, d})
		balance.Attributed += d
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
	for _, r := range out {
		if r.Delta <= 0 || len(balance.Growth) == 3 {
			break
		}
		balance.Growth = append(balance.Growth, r)
	}
	for i := len(out) - 1; i >= 0 && len(balance.Decrease) < 3; i-- {
		if out[i].Delta >= 0 {
			break
		}
		balance.Decrease = append(balance.Decrease, out[i])
	}
	balance.Unattributed = balance.UsedDelta - balance.Attributed
	return balance, out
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
