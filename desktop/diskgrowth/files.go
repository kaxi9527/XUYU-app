package diskgrowth

import (
	"bufio"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// A header identifies the bucket and parent directory for the following filenames.
// This lets a directory comparison skip unrelated filenames without decoding them.
type fileWriter struct {
	out    *gzip.Writer
	json   *json.Encoder
	header [3]string
}

func (w *fileWriter) add(g group, path string, size int64) error {
	header := [3]string{g.Category, g.Path, filepath.Dir(path)}
	if header != w.header {
		if _, err := w.out.Write([]byte{'@'}); err != nil {
			return err
		}
		if err := w.json.Encode(header); err != nil {
			return err
		}
		w.header = header
	}
	return w.json.Encode(fileItem{filepath.Base(path), size})
}

type fileItem struct {
	Name string `json:"n"`
	Size int64  `json:"b"`
}

func (h History) Capture(ctx context.Context, scope Scope, started time.Time, trigger, planned string) (Sample, error) {
	s := Sample{Started: started, Trigger: trigger, Planned: planned, Root: scope.Root}
	if err := os.MkdirAll(h.Dir, 0700); err != nil {
		return s, err
	}
	target := filepath.Join(h.Dir, s.ID()+".files.gz")
	f, err := os.OpenFile(target+".pending", os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		return s, err
	}
	defer os.Remove(f.Name())
	z, err := gzip.NewWriterLevel(f, gzip.BestSpeed)
	if err != nil {
		f.Close()
		return s, err
	}
	s, err = scan(ctx, scope, started, trigger, planned, &fileWriter{out: z, json: json.NewEncoder(z)})
	zipErr := z.Close()
	closeErr := f.Close()
	if err != nil {
		return s, err
	}
	if zipErr != nil {
		return s, zipErr
	}
	if closeErr != nil {
		return s, closeErr
	}
	if err = os.Rename(f.Name(), target); err != nil {
		return s, err
	}
	s.FileIndex = true
	return s, nil
}

type FileChange struct {
	Path   string `json:"path"`
	Kind   string `json:"kind"`
	Before int64  `json:"before"`
	After  int64  `json:"after"`
}
type FileChanges struct {
	Grew, Shrank int
	Rows         []FileChange
}

func (h History) bucketFiles(s *Entry, category, path string) (map[string]int64, error) {
	f, err := os.Open(filepath.Join(h.Dir, s.ID()+".files.gz"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	files := map[string]int64{}
	reader := bufio.NewReader(z)
	var directory string
	for {
		line, err := reader.ReadSlice('\n')
		if err == bufio.ErrBufferFull {
			head := append([]byte(nil), line...)
			tail, e := reader.ReadBytes('\n')
			line, err = append(head, tail...), e
		}
		if err == io.EOF && len(line) == 0 {
			return files, nil
		}
		if err != nil {
			return nil, err
		}
		if line[0] == '@' {
			var header [3]string
			if err := json.Unmarshal(line[1:], &header); err != nil {
				return nil, err
			}
			directory = ""
			if header[0] == category && header[1] == path {
				directory = header[2]
			}
		} else if directory != "" {
			var item fileItem
			if err := json.Unmarshal(line, &item); err != nil {
				return nil, err
			}
			key := filepath.Join(directory, item.Name)
			if item.Size < 0 {
				delete(files, key)
			} else {
				files[key] = item.Size
			}
		}
	}
}

func (h History) Changes(before, after *Entry, category, path string) (FileChanges, error) {
	var result FileChanges
	if before == nil || after == nil || !before.FileIndex || !after.FileIndex {
		return result, fmt.Errorf("所选采样没有文件明细，可查看目录变化")
	}
	old, err := h.bucketFiles(before, category, path)
	if err != nil {
		return result, err
	}
	current, err := h.bucketFiles(after, category, path)
	if err != nil {
		return result, err
	}
	var up, down []FileChange
	for name, size := range current {
		previous, found := old[name]
		delete(old, name)
		if size == previous {
			continue
		}
		row := FileChange{name, "占用增加", previous, size}
		if !found {
			row.Kind = "新出现"
		}
		if size > previous {
			up = append(up, row)
		} else {
			row.Kind = "占用减少"
			down = append(down, row)
		}
	}
	for name, size := range old {
		if size > 0 {
			down = append(down, FileChange{name, "本次未见", size, 0})
		}
	}
	result.Grew, result.Shrank = len(up), len(down)
	for _, list := range [][]FileChange{up, down} {
		sort.Slice(list, func(i, j int) bool {
			a, b := list[i], list[j]
			x, y := a.After-a.Before, b.After-b.Before
			if x == y {
				return a.Path < b.Path
			}
			if x < 0 {
				return x < y
			}
			return x > y
		})
		result.Rows = append(result.Rows, list[:min(len(list), 100)]...)
	}
	return result, nil
}
