package diskgrowth

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

type Source struct {
	ID      string `json:"id"`
	Path    string `json:"path"`
	Project string `json:"project"`
	Volume  string `json:"volume"`
	Enabled bool   `json:"enabled"`
	Status  string `json:"status"`
}

func (h History) SelectedSources() ([]Source, error) {
	b, err := os.ReadFile(filepath.Join(h.Dir, "external-projects.json"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var list []Source
	err = json.Unmarshal(b, &list)
	return list, err
}
func (h History) Sources(homeVolume string, registered map[string]string) ([]Source, error) {
	saved, err := h.SelectedSources()
	if err != nil {
		return nil, err
	}
	found := map[string]Source{}
	for _, s := range saved {
		s.Status = "已取消登记"
		found[s.Path] = s
	}
	for path, name := range registered {
		path = filepath.Clean(path)
		s, known := found[path]
		info, err := os.Stat(path)
		if err != nil || !info.IsDir() {
			if known {
				s.Status = "目录不可读取"
				if errors.Is(err, os.ErrNotExist) {
					s.Status = "本次未连接或目录已移除"
				}
				found[path] = s
			}
			continue
		}
		real, err := filepath.EvalSymlinks(path)
		if err != nil {
			continue
		}
		volume := Volume(real)
		if volume == homeVolume {
			if known {
				s.Status = "原外置卷未连接"
				found[path] = s
			}
			continue
		}
		if !known {
			s = Source{ID: fmt.Sprintf("%x", sha256.Sum256([]byte(path))), Path: path, Volume: volume}
		}
		s.Project = name
		s.Status = "已连接"
		if s.Volume != volume {
			s.Status = "挂载位置已变化"
		}
		found[path] = s
	}
	out := make([]Source, 0, len(found))
	for _, s := range found {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}
func (h History) SelectSource(list []Source, id string, enable bool) error {
	var keep []Source
	matched := false
	for _, s := range list {
		if s.ID == id {
			if enable && s.Status != "已连接" {
				return fmt.Errorf("请先连接已登记的项目目录")
			}
			s.Enabled = enable
			matched = true
		}
		if s.Enabled || s.ID == id {
			keep = append(keep, s)
			continue
		}
		if _, err := os.Stat(h.SourceHistory(s).Dir); err == nil {
			keep = append(keep, s)
		}
	}
	if !matched {
		return fmt.Errorf("未找到已登记的外置目录")
	}
	return h.write("external-projects.json", keep)
}
func (h History) SourceHistory(s Source) History {
	return History{Dir: filepath.Join(h.Dir, "external", fmt.Sprintf("%x", sha256.Sum256([]byte(s.Path))))}
}

type Footprint struct {
	Bytes  int64     `json:"bytes"`
	Oldest time.Time `json:"oldest"`
}

func (h History) CaptureSource(ctx context.Context, s Source, trigger, planned string) error {
	now := time.Now()
	entry := Entry{Sample: Sample{Started: now, Finished: now, Root: s.Path, Trigger: trigger, Planned: planned}}
	if s.Status != "已连接" {
		entry.Error = s.Status
		return h.Write(entry)
	}
	scope := Scope{Root: s.Path, Projects: map[string]string{s.Path: s.Project}}
	sample, err := h.Capture(ctx, scope, now, trigger, planned)
	entry.Sample = sample
	if err != nil {
		entry.Error = err.Error()
		entry.Finished = time.Now()
	}
	return h.Write(entry)
}
func (h History) Footprint(now time.Time, days int) (Footprint, error) {
	var out Footprint
	stores := []History{h}
	ext, err := h.SelectedSources()
	if err != nil {
		return out, err
	}
	for _, s := range ext {
		stores = append(stores, h.SourceHistory(s))
	}
	for _, store := range stores {
		records, err := store.Records(now, days)
		if err != nil {
			return out, err
		}
		for _, r := range records {
			if out.Oldest.IsZero() || r.Started.Before(out.Oldest) {
				out.Oldest = r.Started
			}
			for _, suffix := range []string{"", ".files.gz"} {
				path := filepath.Join(store.Dir, r.ID+suffix)
				fi, err := os.Stat(path)
				if os.IsNotExist(err) {
					continue
				}
				if err != nil {
					return out, err
				}
				bytes, _, _, err := fileUsage(path, fi)
				if err != nil {
					return out, err
				}
				out.Bytes += bytes
			}
		}
	}
	return out, nil
}
