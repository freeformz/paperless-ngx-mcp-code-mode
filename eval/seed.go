package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/paperlesstest"
)

// Seed is eval/seed/seed.yaml: the library every run starts from. Bump
// Version whenever it changes, so results from different seeds aren't
// compared as if they were alike.
type Seed struct {
	Version        int            `yaml:"version"`
	Tags           []string       `yaml:"tags"`
	Correspondents []string       `yaml:"correspondents"`
	DocumentTypes  []string       `yaml:"document_types"`
	CustomFields   []SeedField    `yaml:"custom_fields"`
	Documents      []SeedDocument `yaml:"documents"`
}

// SeedField is a custom field definition.
type SeedField struct {
	Name     string `yaml:"name"`
	DataType string `yaml:"data_type"`
}

// SeedDocument is one document: File (relative to the seed.yaml that
// lists it) or Text, and its metadata, by name.
type SeedDocument struct {
	File string `yaml:"file"`
	Text string `yaml:"text"`
	// Filename is a text document's original file name (default: its
	// title, slugged, with .txt).
	Filename      string            `yaml:"filename"`
	Title         string            `yaml:"title"`
	Created       string            `yaml:"created"`
	Correspondent string            `yaml:"correspondent"`
	DocumentType  string            `yaml:"document_type"`
	Tags          []string          `yaml:"tags"`
	CustomFields  map[string]string `yaml:"custom_fields"`
	// Notes are added to the document once it's loaded, in order.
	Notes []string `yaml:"notes"`
	// Trashed moves the document to the trash once it's loaded.
	Trashed bool `yaml:"trashed"`

	dir string // the directory File is in
}

// LoadSeed reads and checks seed.yaml in dir.
func LoadSeed(dir string) (*Seed, error) {
	s, err := readSeed(dir)
	if err != nil {
		return nil, err
	}
	if s.Version < 1 {
		return nil, fmt.Errorf("seed.yaml: no version")
	}
	return s, s.check()
}

// readSeed reads seed.yaml in dir without checking it: a task's overlay
// names tags and the like from the base seed, so it's checked once
// combined (With).
func readSeed(dir string) (*Seed, error) {
	b, err := os.ReadFile(filepath.Join(dir, "seed.yaml"))
	if err != nil {
		return nil, err
	}
	s := &Seed{}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(s); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Join(dir, "seed.yaml"), err)
	}
	for i := range s.Documents {
		s.Documents[i].dir = dir
	}
	return s, nil
}

// With is the seed with a task's overlay added: its tags, correspondents,
// document types, custom fields and documents, after the seed's own. The
// result keeps the seed's version and is checked.
func (s *Seed) With(overlay *Seed) (*Seed, error) {
	if overlay == nil {
		return s, nil
	}
	if overlay.Version != 0 {
		return nil, fmt.Errorf("a task's seed.yaml has no version: it is versioned with the task")
	}
	out := &Seed{
		Version:        s.Version,
		Tags:           slices.Concat(s.Tags, overlay.Tags),
		Correspondents: slices.Concat(s.Correspondents, overlay.Correspondents),
		DocumentTypes:  slices.Concat(s.DocumentTypes, overlay.DocumentTypes),
		CustomFields:   slices.Concat(s.CustomFields, overlay.CustomFields),
		Documents:      slices.Concat(s.Documents, overlay.Documents),
	}
	return out, out.check()
}

func (s *Seed) check() error {
	for kind, names := range map[string][]string{"tag": s.Tags, "correspondent": s.Correspondents, "document type": s.DocumentTypes} {
		seen := map[string]bool{}
		for _, n := range names {
			if seen[n] {
				return fmt.Errorf("seed.yaml: %s %q is listed twice", kind, n)
			}
			seen[n] = true
		}
	}
	known := func(kind string, names []string) func(string) error {
		set := map[string]bool{}
		for _, n := range names {
			set[n] = true
		}
		return func(n string) error {
			if n != "" && !set[n] {
				return fmt.Errorf("unknown %s %q", kind, n)
			}
			return nil
		}
	}
	tag, corr, typ := known("tag", s.Tags), known("correspondent", s.Correspondents), known("document type", s.DocumentTypes)
	fields := map[string]bool{}
	for _, f := range s.CustomFields {
		fields[f.Name] = true
	}
	titles := map[string]bool{}
	for i, d := range s.Documents {
		errf := func(err error) error { return fmt.Errorf("seed.yaml: document %d (%s): %w", i+1, d.Title, err) }
		if (d.File == "") == (d.Text == "") {
			return errf(fmt.Errorf("needs exactly one of file and text"))
		}
		if d.Title == "" || titles[d.Title] {
			return errf(fmt.Errorf("needs a unique title"))
		}
		titles[d.Title] = true
		if _, err := time.Parse(time.DateOnly, d.Created); err != nil {
			return errf(fmt.Errorf("created: %w", err))
		}
		if err := corr(d.Correspondent); err != nil {
			return errf(err)
		}
		if err := typ(d.DocumentType); err != nil {
			return errf(err)
		}
		for _, t := range d.Tags {
			if err := tag(t); err != nil {
				return errf(err)
			}
		}
		for f := range d.CustomFields {
			if !fields[f] {
				return errf(fmt.Errorf("unknown custom field %q", f))
			}
		}
		if d.File != "" {
			if d.Filename != "" {
				return errf(fmt.Errorf("filename is for text documents; a file keeps its own name"))
			}
			if _, err := os.Stat(filepath.Join(d.dir, d.File)); err != nil {
				return errf(err)
			}
		}
		for _, n := range d.Notes {
			if strings.TrimSpace(n) == "" {
				return errf(fmt.Errorf("an empty note"))
			}
		}
	}
	return nil
}

// Files returns the size and sha256 of each seed file, by name, for the
// checks' files variable.
func (s *Seed) Files() (map[string]any, error) {
	out := map[string]any{}
	for _, d := range s.Documents {
		if d.File == "" {
			continue
		}
		info, err := fileInfo(filepath.Join(d.dir, d.File))
		if err != nil {
			return nil, err
		}
		out[d.File] = info
	}
	return out, nil
}

func fileInfo(path string) (map[string]any, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return nil, err
	}
	return map[string]any{"size": n, "sha256": hex.EncodeToString(h.Sum(nil))}, nil
}

// seedUploads is how many documents are uploaded at once. paperless
// consumes them one at a time anyway; this only overlaps the round trips.
const seedUploads = 4

// Apply loads the seed into a fresh instance through the API.
func (s *Seed) Apply(ctx context.Context, in *paperlesstest.Instance) error {
	ids := map[string]map[string]int{}
	for kind, names := range map[string][]string{
		"tags": s.Tags, "correspondents": s.Correspondents, "document_types": s.DocumentTypes,
	} {
		ids[kind] = map[string]int{}
		for _, n := range names {
			id, err := create(ctx, in, "/api/"+kind+"/", map[string]any{"name": n})
			if err != nil {
				return err
			}
			ids[kind][n] = id
		}
	}
	fieldIDs := map[string]int{}
	for _, f := range s.CustomFields {
		id, err := create(ctx, in, "/api/custom_fields/", map[string]any{"name": f.Name, "data_type": f.DataType})
		if err != nil {
			return err
		}
		fieldIDs[f.Name] = id
	}

	gctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		errs []error
		sem  = make(chan struct{}, seedUploads)
	)
	for _, d := range s.Documents {
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			if err := s.upload(gctx, in, d, ids, fieldIDs); err != nil {
				mu.Lock()
				// After the first failure the rest fail with "context
				// canceled", which says nothing.
				if len(errs) == 0 || !errors.Is(err, context.Canceled) {
					errs = append(errs, err)
				}
				mu.Unlock()
				cancel()
			}
		})
	}
	wg.Wait()
	return errors.Join(errs...)
}

func (s *Seed) upload(ctx context.Context, in *paperlesstest.Instance, d SeedDocument, ids map[string]map[string]int, fieldIDs map[string]int) (err error) {
	name, contentType, data := d.File, "", []byte(d.Text)
	if d.File == "" {
		name, contentType = d.Filename, "text/plain"
		if name == "" {
			name = slug(d.Title) + ".txt"
		}
	} else {
		var err error
		if data, err = os.ReadFile(filepath.Join(d.dir, d.File)); err != nil {
			return err
		}
		contentType = mime.TypeByExtension(filepath.Ext(d.File))
		if strings.EqualFold(filepath.Ext(d.File), ".eml") {
			contentType = "message/rfc822" // not in every system's table
		}
	}
	fields := map[string][]string{"title": {d.Title}, "created": {d.Created}}
	if d.Correspondent != "" {
		fields["correspondent"] = []string{strconv.Itoa(ids["correspondents"][d.Correspondent])}
	}
	if d.DocumentType != "" {
		fields["document_type"] = []string{strconv.Itoa(ids["document_types"][d.DocumentType])}
	}
	for _, t := range d.Tags {
		fields["tags"] = append(fields["tags"], strconv.Itoa(ids["tags"][t]))
	}
	doc, err := in.Upload(ctx, name, contentType, data, fields)
	if err != nil {
		return fmt.Errorf("seed %s: %w", d.Title, err)
	}
	if d.Trashed {
		defer func() {
			if err == nil {
				_, err = send(ctx, in, http.MethodDelete, fmt.Sprintf("/api/documents/%d/", doc), nil)
			}
		}()
	}
	for _, n := range d.Notes {
		if _, err := send(ctx, in, http.MethodPost, fmt.Sprintf("/api/documents/%d/notes/", doc), map[string]any{"note": n}); err != nil {
			return fmt.Errorf("seed %s: note: %w", d.Title, err)
		}
	}
	if len(d.CustomFields) == 0 {
		return nil
	}
	var cf []map[string]any
	for _, f := range s.CustomFields { // in definition order, for stable requests
		if v, ok := d.CustomFields[f.Name]; ok {
			cf = append(cf, map[string]any{"field": fieldIDs[f.Name], "value": v})
		}
	}
	_, err = send(ctx, in, http.MethodPatch, fmt.Sprintf("/api/documents/%d/", doc), map[string]any{"custom_fields": cf})
	if err != nil {
		return fmt.Errorf("seed %s: custom fields: %w", d.Title, err)
	}
	return nil
}

func create(ctx context.Context, in *paperlesstest.Instance, path string, body any) (int, error) {
	out, err := send(ctx, in, http.MethodPost, path, body)
	if err != nil {
		return 0, err
	}
	var obj struct {
		ID int `json:"id"`
	}
	if err := json.Unmarshal(out, &obj); err != nil || obj.ID == 0 {
		return 0, fmt.Errorf("POST %s: no id in %s", path, out)
	}
	return obj.ID, nil
}

// send makes one JSON request and returns the body of a 2xx response.
func send(ctx context.Context, in *paperlesstest.Instance, method, path string, body any) ([]byte, error) {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		r = bytes.NewReader(b)
	}
	req, err := in.NewRequest(ctx, method, path, r)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("%s %s: %s: %s", method, path, resp.Status, out)
	}
	return out, nil
}

func slug(s string) string {
	b := []byte(s)
	for i, c := range b {
		if !('a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9') {
			b[i] = '-'
		}
	}
	return string(b)
}
