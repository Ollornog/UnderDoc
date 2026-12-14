// SPDX-License-Identifier: MIT

package transfer

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/store"
)

// The web tools in UnderDoc's own backup (T-60, docs/files.md): each tool in the manifest of the files, with the ID of the
// collection or folder it belongs to, every version it keeps and the records of where it came from; the content of its
// files lies under BlobsDir by its hash. A restore makes them again in their places, so a team wiki backed up and
// restored still writes its tools back as they came.

type backupTool struct {
	ID          string              `yaml:"id"`
	Place       string              `yaml:"place"`
	Name        string              `yaml:"name"`
	Title       string              `yaml:"title"`
	Description string              `yaml:"description,omitempty"`
	Source      string              `yaml:"source,omitempty"`
	Versions    []backupToolVersion `yaml:"versions"`
}

type backupToolVersion struct {
	Number int              `yaml:"number"`
	Start  string           `yaml:"start"`
	Author string           `yaml:"author,omitempty"`
	At     time.Time        `yaml:"at"`
	Source string           `yaml:"source,omitempty"`
	Files  []backupToolFile `yaml:"files"`
}

type backupToolFile struct {
	Path   string `yaml:"path"`
	SHA256 string `yaml:"sha256"`
	Size   int64  `yaml:"size"`
	Type   string `yaml:"type"`
}

// backupTools is the part of the manifest for the tools, by place and name; writeBlob writes the content of each file once.
func backupTools(tools map[string][]db.ToolRecord, writeBlob func(sha string) error) ([]backupTool, error) {
	var out []backupTool
	for _, place := range slices.Sorted(mapKeys(tools)) {
		for _, t := range tools[place] {
			m := backupTool{ID: t.ID, Place: t.Place, Name: t.Name, Title: t.Title, Description: t.Description, Source: string(t.Source)}
			for _, v := range t.Versions {
				vm := backupToolVersion{Number: v.Number, Start: v.Start, Author: v.AuthorLogin, At: v.At.UTC(), Source: string(v.Source)}
				for _, f := range v.Files {
					if err := writeBlob(f.Blob); err != nil {
						return nil, err
					}
					vm.Files = append(vm.Files, backupToolFile{Path: f.Path, SHA256: f.Blob, Size: f.Size, Type: f.Type})
				}
				m.Versions = append(m.Versions, vm)
			}
			out = append(out, m)
		}
	}
	return out, nil
}

// toolsOfBackup reads the tools of a manifest, checked as an import checks them; source notes where the content of each
// file lies (under BlobsDir).
func toolsOfBackup(tools []backupTool, source func(sha, current string)) (map[string][]db.ImportedTool, error) {
	out := map[string][]db.ImportedTool{}
	record := func(of, raw string) (json.RawMessage, error) {
		if raw == "" {
			return nil, nil
		}
		if len(raw) > db.MaxSource || !json.Valid([]byte(raw)) {
			return nil, fmt.Errorf("the web tool %s: the record of where it came from is no JSON or larger than %d MiB", of, db.MaxSource>>20)
		}
		return json.RawMessage(raw), nil
	}
	for _, m := range tools {
		t := db.ImportedTool{Name: m.Name, Title: m.Title, Description: m.Description}
		var err error
		if t.Source, err = record(m.ID, m.Source); err != nil {
			return nil, err
		}
		for _, vm := range m.Versions {
			v := db.ImportedToolVersion{Number: vm.Number, Start: vm.Start, Author: vm.Author, At: vm.At}
			if v.Source, err = record(m.ID, vm.Source); err != nil {
				return nil, err
			}
			for _, f := range vm.Files {
				if !store.ValidHash(f.SHA256) {
					return nil, fmt.Errorf("the web tool %s: %s has no valid hash", m.ID, f.Path)
				}
				source(f.SHA256, "")
				// The type is the one UnderDoc serves the path with, not what the manifest says.
				v.Files = append(v.Files, db.ToolFile{Path: f.Path, Blob: f.SHA256, Size: f.Size, Type: db.ToolType(f.Path)})
			}
			t.Versions = append(t.Versions, v)
		}
		if err := db.CheckImportedTool(t); err != nil {
			return nil, fmt.Errorf("the web tool %s: %w", m.ID, err)
		}
		out[m.Place] = append(out[m.Place], t)
	}
	return out, nil
}
