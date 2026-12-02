// Package growthtrace reads completed local operations for the disk usage diary.
package growthtrace

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/kaxi9527/WorkShelf/internal/autoorganize"
	"github.com/kaxi9527/WorkShelf/internal/config"
	"github.com/kaxi9527/WorkShelf/internal/home"
	"github.com/kaxi9527/WorkShelf/internal/projectmemory"
	"github.com/kaxi9527/WorkShelf/internal/versions"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Move struct {
	From    string    `json:"from"`
	To      string    `json:"to"`
	Kind    string    `json:"kind"`
	At      time.Time `json:"at"`
	Size    *int64    `json:"size,omitempty"`
	Project string    `json:"project,omitempty"`
	Agent   string    `json:"agent,omitempty"`
	Session string    `json:"session,omitempty"`
	ID      string    `json:"id"`
	Receipt string    `json:"receipt"`
}
type Report struct {
	Moves    []Move   `json:"moves"`
	Warnings []string `json:"warnings,omitempty"`
}

func Read(ctx context.Context, cfg config.Config, since, until time.Time, includes func(string) bool) Report {
	var out Report
	control := filepath.Join(cfg.Root, cfg.Names.Control)
	inside := func(t time.Time) bool { return t.After(since) && !t.After(until) }
	add := func(m Move) {
		if inside(m.At) && (includes(m.From) || includes(m.To)) {
			out.Moves = append(out.Moves, m)
		}
	}
	ops, err := autoorganize.List(cfg)
	if err != nil {
		out.Warnings = append(out.Warnings, "部分自动整理来源未能读取")
	}
	type signalKey struct{ log, from, to string }
	type source struct{ project, agent, session string }
	signals := map[signalKey]source{}
	for _, op := range ops {
		if op.Summary == nil {
			continue
		}
		byPath := map[string]autoorganize.FileSignal{}
		for _, s := range op.Signals {
			byPath[s.Path] = s
		}
		type pair struct{ from, to string }
		logIDs := map[pair]string{}
		paths := op.UndoPaths
		if len(paths) == 0 && op.UndoPath != "" {
			paths = []string{op.UndoPath}
		}
		for _, p := range paths {
			if filepath.Dir(p) != filepath.Join(control, "整理撤销") {
				continue
			}
			var u struct {
				ID      string
				Entries []struct{ Mode, From, To string }
			}
			b, e := os.ReadFile(p)
			if e != nil || json.Unmarshal(b, &u) != nil {
				continue
			}
			for _, v := range u.Entries {
				if v.Mode == "move" {
					logIDs[pair{v.From, v.To}] = u.ID
				}
			}
		}
		for _, item := range op.Summary.Items {
			if item.Action != "搬走" {
				continue
			}
			sig := byPath[item.Source]
			s := source{project: op.Project}
			if sig.RecordSHA != "" {
				s.agent = sig.Agent
				s.session = sig.Session
			}
			id := logIDs[pair{item.Source, item.Target}]
			if id == "" {
				id = op.Summary.LogID
			}
			if id != "" {
				signals[signalKey{id, item.Source, item.Target}] = s
				signals[signalKey{id, item.Target, item.Source}] = s
			}
		}
	}
	dir := filepath.Join(control, cfg.Names.Logs)
	logs, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		out.Warnings = append(out.Warnings, "整理日志未能读取")
	}
	for _, f := range logs {
		n := f.Name()
		undo := strings.HasPrefix(n, "撤销-")
		if f.IsDir() || f.Type()&os.ModeSymlink != 0 || !strings.HasSuffix(n, ".json") || !(undo || strings.HasPrefix(n, "归位-") || strings.HasPrefix(n, "整理-")) {
			continue
		}
		meta, e := f.Info()
		if e != nil {
			continue
		}
		if meta.ModTime().Before(since) {
			continue
		}
		path := filepath.Join(dir, n)
		var log struct {
			home.Summary
			ID string `json:"id"`
		}
		b, e := os.ReadFile(path)
		if e != nil || json.Unmarshal(b, &log) != nil {
			out.Warnings = append(out.Warnings, "一份整理回执无法读取")
			continue
		}
		if log.DryRun {
			continue
		}
		if log.LogID == "" {
			log.LogID = log.ID
		}
		for _, item := range log.Items {
			if item.Action != "搬走" || item.Error != "" || item.KeptSource {
				continue
			}
			at := meta.ModTime()
			if item.OccurredAt != "" {
				at, _ = time.Parse(time.RFC3339Nano, item.OccurredAt)
			}
			src := signals[signalKey{log.LogID, item.Source, item.Target}]
			if src.project == "" {
				projectPath := item.Target
				if undo {
					projectPath = item.Source
				}
				if rel, e := filepath.Rel(cfg.Root, projectPath); e == nil && filepath.IsLocal(rel) {
					name, _, inside := strings.Cut(rel, string(filepath.Separator))
					if inside && name != cfg.Names.Control {
						src.project = name
					}
				}
			}
			kind := "整理搬迁"
			if undo {
				kind = "撤销搬迁"
			}
			add(Move{item.Source, item.Target, kind, at, item.Size, src.project, src.agent, src.session, log.LogID, path})
		}
	}
	catalog, err := versions.NewStore(filepath.Join(control, "作品版本"))
	if err == nil {
		var c versions.Catalog
		c, err = catalog.Read(ctx)
		for _, project := range c.Projects {
			store, e := projectmemory.NewStore(filepath.Join(control, "项目记忆"), projectmemory.Project{ID: project.ID, Name: project.Name, Path: project.Path})
			if e != nil {
				err = e
				continue
			}
			v, e := store.Read(ctx)
			if e != nil {
				err = e
				continue
			}
			origins := map[string][]projectmemory.FileOrigin{}
			for _, o := range v.State.Origins {
				if o.Binding == "snapshot_match" {
					origins[o.FileID] = append(origins[o.FileID], o)
				}
			}
			record := func(id, kind, from, to, occurred, file, event string) {
				at, e := time.Parse(time.RFC3339Nano, occurred)
				if e != nil || !inside(at) {
					return
				}
				rev, _, _ := strings.Cut(event, ":")
				i, e := strconv.ParseUint(rev, 10, 64)
				if e != nil {
					return
				}
				proof := filepath.Join(control, "项目记忆", project.ID, "events", fmt.Sprintf("%020d.json", i))
				var s source
				for _, o := range origins[file] {
					r, _, _ := strings.Cut(o.EventID, ":")
					originRev, e := strconv.ParseUint(r, 10, 64)
					if e != nil || originRev >= i {
						continue
					}
					candidate := source{project.Name, o.Claim.Agent, o.Claim.Session}
					if s.agent != "" && s != candidate {
						s = source{}
						break
					}
					s = candidate
				}
				add(Move{from, to, kind, at, nil, project.Name, s.agent, s.session, id, proof})
			}
			for _, p := range v.State.Placements {
				if p.Outcome == "moved" {
					record(p.OperationID, "项目搬迁", p.From, p.To, p.OccurredAt, p.SourceFileID, p.EventID)
				}
			}
			for _, u := range v.State.Undos {
				record(u.UndoID, "撤销搬迁", u.From, u.To, u.OccurredAt, u.FileID, u.EventID)
			}
		}
	}
	if err != nil {
		out.Warnings = append(out.Warnings, "部分项目记忆未能读取")
	}
	sort.SliceStable(out.Moves, func(i, j int) bool { return out.Moves[i].At.After(out.Moves[j].At) })
	return out
}
