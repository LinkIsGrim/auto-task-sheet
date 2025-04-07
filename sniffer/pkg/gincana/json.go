package gincana

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"time"
)

type Set struct {
	M map[string]bool
}

func (s Set) merge(nS ...Set) Set {
	var set = Set{make(map[string]bool)}

	for k := range s.M {
		set.M[k] = true
	}

	for _, mS := range nS {
		if len(mS.M) > 0 {
			for k := range mS.M {
				set.M[k] = true
			}
		}
	}

	return set
}

type TaskJSON struct {
	Link             string    `json:"link"`
	Number           string    `json:"number"`
	Title            string    `json:"title"`
	Sector           string    `json:"sector"`
	LastUUID         string    `json:"last_uuid"`
	LastUpdated      time.Time `json:"last_updated"`
	LastRead         time.Time `json:"last_read"`
	LastPosted       time.Time `json:"last_posted"`
	Revisions        Set       `json:"revisions"` // as close to a set as we'll get
	BoardDescription string    `json:"description"`
	Batch            string
}

func (t *TaskJSON) Save(filepath string) error {
	slog.Info("saving task json", "path", filepath)
	if t.Revisions.M == nil {
		t.Revisions.M = map[string]bool{}
	}
	t.Revisions.M[t.LastUUID] = true

	_, err := os.Stat(filepath)
	if !errors.Is(err, fs.ErrNotExist) {
		var savedTask TaskJSON

		data, _ := os.ReadFile(filepath)
		json.Unmarshal(data, &savedTask)

		t.Revisions = t.Revisions.merge(savedTask.Revisions)
	}

	writeData, err := json.MarshalIndent(t, "", "    ")
	if err != nil {
		slog.Error("could not marshal json", "err", err)
		return err
	}

	slog.Debug("writing to file", "json", writeData)

	os.MkdirAll(path.Dir(filepath), os.ModePerm)
	err = os.WriteFile(filepath, writeData, os.ModePerm)
	if err != nil {
		slog.Error("could not write json file", "err", err)
	}

	return err
}
