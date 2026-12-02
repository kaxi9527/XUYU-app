package main

import (
	"context"
	"fmt"
	"github.com/kaxi9527/WorkShelf/desktop/diskgrowth"
	"github.com/kaxi9527/WorkShelf/internal/growthtrace"
	"github.com/kaxi9527/WorkShelf/internal/registry"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func growthSources(h diskgrowth.History) ([]diskgrowth.Source, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	cfg, _, err := loadConfig()
	if err != nil {
		return nil, err
	}
	projects := map[string]string{}
	reg, err := registry.Load(cfg)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if reg != nil {
		for _, p := range reg.Projects {
			for _, d := range p.Dirs() {
				projects[d] = p.Name
			}
		}
	}
	return h.Sources(diskgrowth.Volume(home), projects)
}
func (s *ShelfService) DiskGrowthMoves(source, end, base string) (growthtrace.Report, error) {
	h, records, err := growthRecords(source)
	if err != nil {
		return growthtrace.Report{}, err
	}
	after, before, err := h.Range(records, end, base)
	if err != nil || before == nil || after == nil {
		return growthtrace.Report{}, err
	}
	cfg, _, err := loadConfig()
	if err != nil {
		return growthtrace.Report{}, err
	}
	root := after.Root
	include := func(path string) bool {
		if source != "" {
			return stringsWithin(path, root)
		}
		if runtime.GOOS == "darwin" && root == "/System/Volumes/Data" {
			return !stringsWithin(path, "/Volumes") && filepath.IsAbs(path)
		}
		if !stringsWithin(path, root) {
			return false
		}
		ancestor := path
		for {
			if _, e := os.Stat(ancestor); e == nil {
				break
			}
			p := filepath.Dir(ancestor)
			if p == ancestor {
				return false
			}
			ancestor = p
		}
		return strings.EqualFold(diskgrowth.Volume(ancestor), root)
	}
	return growthtrace.Read(context.Background(), cfg, before.Finished, after.Finished, include), nil
}
func growthSource(h diskgrowth.History, id string) (diskgrowth.History, *diskgrowth.Source, []diskgrowth.Source, error) {
	sources, err := growthSources(h)
	if err != nil || id == "" {
		return h, nil, sources, err
	}
	for _, s := range sources {
		if s.ID == id {
			return h.SourceHistory(s), &s, sources, nil
		}
	}
	return h, nil, sources, fmt.Errorf("所选项目目录已不在采样范围内")
}
func (s *ShelfService) SetDiskGrowthSource(id string, enabled bool) error {
	s.growth.mu.Lock()
	defer s.growth.mu.Unlock()
	h, err := growthHistory()
	if err != nil {
		return err
	}
	sources, err := growthSources(h)
	if err != nil {
		return err
	}
	return h.SelectSource(sources, id, enabled)
}
func (s *ShelfService) RevealDiskGrowthReceipt(source, end, base, path string) error {
	report, err := s.DiskGrowthMoves(source, end, base)
	if err != nil {
		return err
	}
	for _, m := range report.Moves {
		if m.Receipt == path {
			return revealFile(path)
		}
	}
	return fmt.Errorf("此回执不在所选区间的搬迁记录中")
}
