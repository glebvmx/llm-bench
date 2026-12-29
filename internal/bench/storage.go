package bench

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// All writes use a sibling temporary file. A reader sees a complete previous
// revision or the complete new one. benchmark.json is the last file committed.
func atomicWrite(name string, data []byte) error {
	dir := filepath.Dir(name)
	f, err := os.CreateTemp(dir, ".pending-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	if err := os.Rename(f.Name(), name); err != nil {
		return err
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
func writeJSON(path string, v any) error {
	raw, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		return e
	}
	return atomicWrite(path, append(raw, '\n'))
}
func readJSON(path string, v any) error {
	raw, e := os.ReadFile(path)
	if e != nil {
		return e
	}
	if json.Unmarshal(raw, v) != nil {
		return fmt.Errorf("invalid JSON in %s", path)
	}
	return nil
}
func lockDir(dir string) (*os.File, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("cannot acquire results lock in %s: %w", dir, err)
	}
	return f, nil
}
func removeOptional(name string) error {
	err := os.Remove(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func saveTest(dir string, t TestResult) error {
	path := filepath.Join(dir, t.Name)
	text := fmt.Sprintf("model: %s\ndate: %s\ntest: %s\ncategory: %s\nduration_sec: %.2f\nchars: %d\n\n=== PROMPT ===\n%s\n\n=== RESPONSE ===\n%s\n", t.Model, t.Date, t.Name, t.Category, t.DurationSec, t.Chars, t.Prompt, t.Response)
	if e := atomicWrite(path+".txt", []byte(text)); e != nil {
		return e
	}
	if t.ValidationLog != "" {
		if e := atomicWrite(path+".validate.log", []byte(t.ValidationLog)); e != nil {
			return e
		}
	} else if e := removeOptional(path + ".validate.log"); e != nil {
		return e
	}
	if t.Judge != nil {
		side := struct {
			*JudgeVerdict
			Model string `json:"judge_model"`
		}{t.Judge, t.JudgeModel}
		if e := writeJSON(path+".judge.json", side); e != nil {
			return e
		}
	} else if e := removeOptional(path + ".judge.json"); e != nil {
		return e
	}
	return writeJSON(path+".json", t)
}

func saveReports(dir string, b BenchmarkResult) error {
	html, e := RenderHTML(b)
	if e != nil {
		return e
	}
	if e = atomicWrite(filepath.Join(dir, "report.html"), []byte(html)); e != nil {
		return e
	}
	if e = atomicWrite(filepath.Join(dir, "report.md"), []byte(RenderMarkdown(b))); e != nil {
		return e
	}
	if e = writeJSON(filepath.Join(dir, "report.json"), b); e != nil {
		return e
	}
	return writeJSON(filepath.Join(dir, "benchmark.json"), b)
}
