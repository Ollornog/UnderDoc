// SPDX-License-Identifier: MIT

package transfer

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"path"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// WikiAddresses is the file beside the manifest that names the addresses the spaces of a wiki had (T-192): each old path,
// the space by its ref and the page or folder there it leads to, the space itself without one, or a file or folder of
// its store by its path there (`file`, `.` for the store itself), and, for an address that
// means another place for each person (their own private space), the code of the person it holds for. The import
// resolves them to the objects it makes; a request for an old path leads there, where the reader may read it.
//
//	format: 1
//	addresses:
//	    - {path: /old/company/Wiki/start.md, space: company, page: Wiki/start.md}
//	    - {path: /old/company/, space: company}
//	    - {path: /old/files/company/plan.pdf, space: company, file: dateien/plan.pdf}
//	    - {path: /old/mine/Wiki/notes.md, space: "me:AB", page: Wiki/notes.md, only: AB}
const WikiAddresses = "underdoc-addresses.yaml"

type wikiAddressFile struct {
	Format    int           `yaml:"format"`
	Addresses []wikiAddress `yaml:"addresses"`
}

type wikiAddress struct {
	Path  string `yaml:"path"`
	Space string `yaml:"space"`
	Page  string `yaml:"page,omitempty"`
	File  string `yaml:"file,omitempty"`
	Only  string `yaml:"only,omitempty"`
}

// addresses reads the old addresses of the wiki, where it has them, after its pages have their keys: each that finds
// its space, its page or folder (moved where .umzuege moved it) and its person goes into the import, any other is
// named and left out. A path is kept decoded, as a request names it.
func (r *wikiReader) addresses() ([]db.OldAddress, error) {
	data, err := fs.ReadFile(r.fsys, WikiAddresses)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var file wikiAddressFile
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&file); err != nil {
		return nil, fmt.Errorf("%s: %w", WikiAddresses, err)
	}
	if file.Format != 1 {
		return nil, fmt.Errorf("%s: format %d is not known, only 1", WikiAddresses, file.Format)
	}
	var out []db.OldAddress
	keys := 0
	for _, a := range file.Addresses {
		skip := func(why string) { r.warn(WikiAddresses, fmt.Sprintf("%s: %s, it is left out", a.Path, why)) }
		decoded, err := url.PathUnescape(strings.TrimSpace(a.Path))
		if err != nil || !strings.HasPrefix(decoded, "/") || len(decoded) > db.MaxOldAddress || strings.ContainsAny(decoded, "\x00\r\n") {
			skip("no path of a request")
			continue
		}
		area := r.byRef[a.Space]
		if area == nil {
			skip(fmt.Sprintf("no space %q", a.Space))
			continue
		}
		node := area.top
		if p := strings.Trim(path.Clean("/"+a.Page), "/"); p != "" {
			node = area.nodes[strings.ToLower(p)]
			if node == nil {
				if to, ok := area.moved(p); ok {
					node = area.nodes[strings.ToLower(to)]
				}
			}
		}
		if node == nil {
			skip(fmt.Sprintf("no page or folder %q in %s", a.Page, a.Space))
			continue
		}
		// A file, a folder or the root of the store of the space: by the ID its node brings (T-192).
		var file *db.FileNode
		if a.File != "" {
			if a.Page != "" {
				skip("a page and a file at once")
				continue
			}
			p := strings.Trim(path.Clean("/"+a.File), "/")
			if file = area.files[strings.ToLower(path.Join("ablage", p))]; p == "" {
				file = area.root
			}
			if file == nil {
				skip(fmt.Sprintf("no file or folder %q in the store of %s", a.File, a.Space))
				continue
			}
		}
		person := ""
		if a.Only != "" {
			var ok bool
			if r.rights == nil {
				skip(fmt.Sprintf("it holds for %q alone, and the wiki has no rights", a.Only))
				continue
			}
			if _, person, ok = r.rights.account(a.Only); !ok {
				skip(fmt.Sprintf("it holds for %q alone, who has no account", a.Only))
				continue
			}
		}
		if file != nil {
			out = append(out, db.OldAddress{Path: decoded, Object: file.ID, Person: person})
			continue
		}
		if node.Key == "" {
			keys++
			node.Key = fmt.Sprintf("address-%d", keys)
		}
		out = append(out, db.OldAddress{Path: decoded, Object: node.Key, Person: person})
	}
	return out, nil
}
