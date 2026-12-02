package diskgrowth

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/kaxi9527/WorkShelf/internal/autoorganize"
	"github.com/kaxi9527/WorkShelf/internal/config"
	"github.com/kaxi9527/WorkShelf/internal/growthtrace"
	"github.com/kaxi9527/WorkShelf/internal/home"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestMoveAndUndoDiary(t *testing.T) {
	root := t.TempDir()
	if p, e := filepath.EvalSymlinks(root); e == nil {
		root = p
	}
	h := History{Dir: filepath.Join(root, "history")}
	cfg := config.Default(root)
	src := filepath.Join(root, "Downloads", "poster.psd")
	dst := filepath.Join(cfg.Root, "Poster", "Source", "poster.psd")
	if e := os.MkdirAll(filepath.Dir(src), 0700); e != nil {
		t.Fatal(e)
	}
	size := int64(512 << 10)
	if os.Getenv("XUYU_DIARY_LARGE_MOVE") == "1" {
		size = 800 << 20
	}
	f, e := os.Create(src)
	if e != nil {
		t.Fatal(e)
	}
	block := bytes.Repeat([]byte{9, 8, 7, 6}, 65536)
	for n := int64(0); n < size; n += int64(len(block)) {
		if _, e = f.Write(block); e != nil {
			t.Fatal(e)
		}
	}
	if e = f.Close(); e != nil {
		t.Fatal(e)
	}
	snap, e := home.Snapshot(src)
	if e != nil {
		t.Fatal(e)
	}
	capture := func() *Entry {
		s, err := h.Capture(context.Background(), Scope{Root: root, Home: root, HistoryDir: h.Dir, Projects: map[string]string{filepath.Dir(filepath.Dir(dst)): "Poster"}}, time.Now(), "manual", "")
		if err != nil {
			t.Fatal(err)
		}
		v := &Entry{Sample: s}
		if err = h.Write(*v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	a := capture()
	info, e := os.Stat(src)
	if e != nil {
		t.Fatal(e)
	}
	allocated, _, _, e := fileUsage(src, info)
	if e != nil {
		t.Fatal(e)
	}
	summary, e := home.ApplyExact(cfg, []home.ExactMove{{Source: src, Target: dst, SourceRoot: root, Snapshot: snap}})
	if e != nil || summary.Moved != 1 {
		t.Fatal(summary, e)
	}
	b := capture()
	read := func(l, r *Entry) growthtrace.Report {
		return growthtrace.Read(context.Background(), cfg, l.Finished, r.Finished, func(string) bool { return true })
	}
	report := read(a, b)
	if len(report.Moves) != 1 || report.Moves[0].From != src || report.Moves[0].To != dst || report.Moves[0].Size == nil || *report.Moves[0].Size != size || report.Moves[0].Session != "" {
		t.Fatalf("incorrect move receipt: %+v", report)
	}
	if _, e = os.Stat(report.Moves[0].Receipt); e != nil {
		t.Fatal(e)
	}
	bal := CompareSpace(a, b)
	if len(bal.Growth) == 0 || len(bal.Decrease) == 0 || bal.Growth[0].Delta != allocated || bal.Decrease[0].Delta != -allocated || bal.Attributed+bal.Unattributed != bal.UsedDelta {
		t.Fatal("growth balance", bal)
	}
	restore, e := home.Undo(cfg, summary.UndoPath)
	if e != nil || restore.Restored != 1 {
		t.Fatal(restore, e)
	}
	replay, e := home.Undo(cfg, summary.UndoPath)
	if e != nil || replay.Restored != 0 {
		t.Fatal(replay, e)
	}
	c := capture()
	undo := read(b, c)
	if len(undo.Moves) != 1 || undo.Moves[0].Kind != "撤销搬迁" || undo.Moves[0].From != dst || undo.Moves[0].To != src {
		t.Fatal("undo receipt", undo)
	}
	t.Logf("Verified actual move and undo of %d bytes, one receipt each; repeated undo generated no move", size)
	if out := os.Getenv("XUYU_DIARY_TEST_OUTPUT"); out != "" {
		rec, e := h.Records(time.Now(), 14)
		if e != nil {
			t.Fatal(e)
		}
		timeline, e := h.Timeline(rec, time.Local)
		if e != nil {
			t.Fatal(e)
		}
		files, e := h.Changes(a, b, "下载", filepath.Dir(src))
		if e != nil {
			t.Fatal(e)
		}
		fp, e := h.Footprint(time.Now(), 14)
		if e != nil {
			t.Fatal(e)
		}
		fixture := map[string]any{"a": a, "b": b, "c": c, "records": rec, "timeline": timeline, "balance": bal, "moves": report, "undo": undo, "files": files, "storage": fp}
		data, e := json.Marshal(fixture)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(out, data, 0600); e != nil {
			t.Fatal(e)
		}
	}
}

func TestAgentReceiptKeepsSessionThroughUndo(t *testing.T) {
	root := t.TempDir()
	cfg := config.Default(root)
	if e := os.MkdirAll(cfg.Root, 0700); e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(root, "Downloads", "poster.psd")
	if e := os.Mkdir(filepath.Dir(p), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(p, []byte("poster"), 0600); e != nil {
		t.Fatal(e)
	}
	since := time.Now()
	candidate := autoorganize.Candidate{Project: "Poster", WorkType: "设计·UI原型", Files: []string{p}, Signals: []autoorganize.FileSignal{{Path: p, Agent: "designer-agent", Session: "test-session", RecordSHA: "test-evidence"}}}
	op, e := autoorganize.Execute(context.Background(), cfg, root, autoorganize.Policy{Enabled: true, Roots: []string{root}}, candidate)
	if e != nil || op.Summary == nil || op.Summary.Moved != 1 {
		t.Fatal(op.Status, e)
	}
	if _, e = autoorganize.Restore(cfg, op.ID); e != nil {
		t.Fatal(e)
	}
	report := growthtrace.Read(context.Background(), cfg, since, time.Now(), func(string) bool { return true })
	if len(report.Moves) != 2 {
		t.Fatalf("expected two moves, got %+v", report)
	}
	for _, m := range report.Moves {
		if m.Agent != "designer-agent" || m.Session != "test-session" || m.Project != "Poster" {
			t.Fatal("lost operation source", m)
		}
	}
}

func TestTrendsRespectDatesAndCoverage(t *testing.T) {
	h := History{Dir: t.TempDir()}
	now := time.Now()
	for i, day := range []int{-5, -4, -4, -3, -1, 0} {
		stamp := time.Date(now.Year(), now.Month(), now.Day()+day, 8+i, 0, 0, 0, time.Local)
		s := Sample{Started: stamp, Finished: stamp, Root: "disk", Trigger: "manual", Total: 100000, Free: 90000 - uint64(10*i), Buckets: []Bucket{{Category: "项目", Path: "A", Bytes: int64(100 + i*8)}, {Category: "项目", Path: "B", Bytes: int64(100 - i*10)}}}
		if i == 5 {
			s.Issues = []Issue{{"A", "未授权读取"}}
		}
		if e := h.Write(Entry{Sample: s}); e != nil {
			t.Fatal(e)
		}
	}
	records, e := h.Records(now, 7)
	if e != nil {
		t.Fatal(e)
	}
	p, e := h.Timeline(records, time.Local)
	if e != nil {
		t.Fatal(e)
	}
	if p[2].Trend == nil || p[2].Trend.Days != 2 || p[2].Trend.Delta != 24 || p[2].Trend.Path != "A" || p[2].Growth[0].Delta != 8 || p[2].Decrease[0].Delta != -10 || p[2].Unattributed != 12 || p[0].Trend != nil || p[1].Yesterday != "" || p[3].Trend != nil {
		t.Fatalf("unreliable daily attribution %+v", p)
	}
}

func TestRegisteredExternalHistory(t *testing.T) {
	h := History{Dir: t.TempDir()}
	mount := t.TempDir()
	realVolume := runtime.GOOS == "darwin" && os.Getenv("XUYU_DIARY_TEST_MOUNT") == "1"
	homeVolume := "test-home-volume"
	attached := false
	if realVolume {
		homeVolume = Volume(h.Dir)
		image := filepath.Join(t.TempDir(), "diary.dmg")
		if out, e := exec.Command("hdiutil", "create", "-size", "32m", "-fs", "HFS+", "-volname", "XUYUDiaryTest", "-ov", image).CombinedOutput(); e != nil {
			t.Fatal(string(out), e)
		}
		if out, e := exec.Command("hdiutil", "attach", "-nobrowse", "-mountpoint", mount, image).CombinedOutput(); e != nil {
			t.Fatal(string(out), e)
		}
		attached = true
		defer func() {
			if attached {
				exec.Command("hdiutil", "detach", mount).Run()
			}
		}()
	}
	path := filepath.Join(mount, "Poster")
	if e := os.Mkdir(path, 0700); e != nil {
		t.Fatal(e)
	}
	registry := map[string]string{path: "Poster"}
	sources, e := h.Sources(homeVolume, registry)
	if e != nil || len(sources) != 1 || sources[0].Enabled {
		t.Fatal(sources, e)
	}
	s := sources[0]
	if e = h.SelectSource(sources, s.ID, true); e != nil {
		t.Fatal(e)
	}
	data := h.SourceHistory(s)
	if e = os.WriteFile(filepath.Join(path, "draft"), bytes.Repeat([]byte{1}, 65536), 0600); e != nil {
		t.Fatal(e)
	}
	if e = data.CaptureSource(context.Background(), s, "daily", ""); e != nil {
		t.Fatal(e)
	}
	if realVolume {
		if out, e := exec.Command("hdiutil", "detach", mount).CombinedOutput(); e != nil {
			t.Fatal(string(out), e)
		}
		attached = false
	} else {
		if e = os.Rename(path, path+".disconnected"); e != nil {
			t.Fatal(e)
		}
	}
	sources, e = h.Sources(homeVolume, registry)
	if e != nil || len(sources) != 1 || !sources[0].Enabled || sources[0].Status == "已连接" {
		t.Fatal(sources, e)
	}
	if e = data.CaptureSource(context.Background(), sources[0], "manual", ""); e != nil {
		t.Fatal(e)
	}
	records, e := data.Records(time.Now(), 7)
	if e != nil || len(records) != 2 {
		t.Fatal(records, e)
	}
	offline, last, e := data.Pair(records, "")
	if e != nil || offline.Error == "" || last != nil {
		t.Fatal("disconnect interpreted as measured", e)
	}
	previous, e := data.Read(records[1])
	if e != nil || previous.Free == 0 || !previous.FileIndex {
		t.Fatal("lost prior sample")
	}
	f, e := h.Footprint(time.Now(), 7)
	if e != nil || f.Bytes <= 0 || f.Oldest.IsZero() {
		t.Fatal(f, e)
	}
	t.Logf("Separate project scope retained prior capacity and recorded %s; real mounted volume=%t", offline.Error, realVolume)
}
