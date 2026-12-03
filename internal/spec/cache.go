package spec

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ProcessorVersion is the version of what the cache holds: the operation
// model, the TypeScript declarations and their encodings. Bump it whenever
// any of them changes, so that caches written by an older build are rebuilt.
// TestProcessorVersion fails when the golden files change without a bump.
const ProcessorVersion = 2

// cacheApp is the folder under the user cache directory that holds every
// instance's cache.
const cacheApp = "paperless-ngx-mcp-code-mode"

// The files of a cache entry. The manifest is written last, so an entry
// without one is incomplete.
const (
	manifestFile   = "manifest.json"
	operationsFile = "operations.json"
	dtsFile        = "api.d.ts"
)

// tmpPrefix starts the name of an entry being written.
const tmpPrefix = ".tmp-"

// lockPrefix starts the name of the lock file that serializes publishing and
// pruning the entries of one processor version.
const lockPrefix = ".lock-v"

// lockWait is how long Store waits for another server to release the lock.
var lockWait = 10 * time.Second

// staleTmp is how old an unfinished entry must be before Store removes it:
// a younger one may belong to a server that is starting now.
const staleTmp = time.Hour

// Artifacts are what the server builds from a schema.
type Artifacts struct {
	Model *Model
	DTS   []byte
}

// Cache stores Artifacts on disk for one Paperless-ngx instance, one entry
// per key. Its zero value caches nothing.
type Cache struct {
	dir string
}

// OpenCache returns the cache for instance under base, or under the user
// cache directory when base is empty. Each instance gets its own folder,
// named for a hash of its URL. Nothing is created until Store.
func OpenCache(base string, instance *url.URL) (Cache, error) {
	if instance == nil {
		return Cache{}, errors.New("no instance URL")
	}
	if base == "" {
		dir, err := os.UserCacheDir()
		if err != nil {
			return Cache{}, fmt.Errorf("finding the user cache directory: %w", err)
		}
		base = filepath.Join(dir, cacheApp)
	}
	sum := sha256.Sum256([]byte(instance.String()))
	return Cache{dir: filepath.Join(base, hex.EncodeToString(sum[:])[:12])}, nil
}

// Dir is the instance's cache folder, or "" for the zero Cache.
func (c Cache) Dir() string { return c.dir }

// Key is the cache key for doc: its hash and the processor version.
func Key(doc *Document) string {
	return doc.SHA256 + ":" + strconv.Itoa(ProcessorVersion)
}

// entryName is the folder name of the entry for key.
func entryName(key string) string {
	hash, version, _ := strings.Cut(key, ":")
	if len(hash) > 16 {
		hash = hash[:16]
	}
	return hash + "-v" + version
}

// manifest describes a cache entry.
type manifest struct {
	Key              string            `json:"key"`
	SchemaSHA256     string            `json:"schemaSha256"`
	InfoVersion      string            `json:"infoVersion"`
	ProcessorVersion int               `json:"processorVersion"`
	Created          time.Time         `json:"created"`
	Files            map[string]string `json:"files"` // name to hex SHA-256
}

// Load reads the entry for key. Any problem, from a missing entry to a file
// that doesn't match the manifest, is an error saying why it missed.
func (c Cache) Load(key string) (*Artifacts, error) {
	if c.dir == "" {
		return nil, errors.New("caching is off")
	}
	dir := filepath.Join(c.dir, entryName(key))
	raw, err := os.ReadFile(filepath.Join(dir, manifestFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, errors.New("no entry for this schema")
	}
	if err != nil {
		return nil, err
	}
	var m manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("%s: %w", manifestFile, err)
	}
	if m.Key != key {
		return nil, fmt.Errorf("%s: key %q, want %q", manifestFile, m.Key, key)
	}
	files := map[string][]byte{}
	for _, name := range []string{operationsFile, dtsFile} {
		want, ok := m.Files[name]
		if !ok {
			return nil, fmt.Errorf("%s doesn't list %s", manifestFile, name)
		}
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		if got := hash(b); got != want {
			return nil, fmt.Errorf("%s: sha256 %s, want %s", name, got, want)
		}
		files[name] = b
	}
	var model Model
	if err := json.Unmarshal(files[operationsFile], &model); err != nil {
		return nil, fmt.Errorf("%s: %w", operationsFile, err)
	}
	return &Artifacts{Model: &model, DTS: files[dtsFile]}, nil
}

// Store writes a as the entry for key, then removes the instance's other
// entries. The entry appears whole or not at all: it is written to a
// temporary folder and renamed into place.
func (c Cache) Store(key string, doc *Document, a *Artifacts) error {
	if c.dir == "" {
		return nil
	}
	if a == nil || a.Model == nil {
		return errors.New("nothing to store")
	}
	ops, err := json.Marshal(a.Model)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(c.dir, tmpPrefix+"*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp) // a no-op once renamed

	m := manifest{
		Key:              key,
		SchemaSHA256:     doc.SHA256,
		InfoVersion:      doc.InfoVersion,
		ProcessorVersion: ProcessorVersion,
		Created:          time.Now().UTC(),
		Files:            map[string]string{operationsFile: hash(ops), dtsFile: hash(a.DTS)},
	}
	man, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	for _, f := range []struct {
		name string
		data []byte
	}{{operationsFile, ops}, {dtsFile, a.DTS}, {manifestFile, man}} {
		if err := os.WriteFile(filepath.Join(tmp, f.name), f.data, 0o600); err != nil {
			return err
		}
	}

	entry := entryName(key)
	_, version, _ := strings.Cut(key, ":")
	release, err := c.lock(version)
	if err != nil {
		return err
	}
	defer release()
	if err := c.publish(tmp, key); err != nil {
		return err
	}
	return c.prune(entry)
}

// publish renames the finished entry tmp into place as key's entry. The
// caller holds the version's lock, so only servers of other versions, which
// use other entry names, can act at the same time.
func (c Cache) publish(tmp, key string) error {
	path := filepath.Join(c.dir, entryName(key))
	err := os.Rename(tmp, path)
	if err == nil {
		return nil
	}
	// The entry exists. If it loads, another server wrote it first.
	if _, lerr := c.Load(key); lerr == nil {
		return nil
	}
	// It is the corrupt entry that missed. Move it aside in one step, so
	// a server reading it sees a whole entry or none, then put ours there.
	aside := tmp + "-old"
	if err := os.Rename(path, aside); err != nil {
		return err
	}
	defer os.RemoveAll(aside)
	return os.Rename(tmp, path)
}

// lock takes the lock for version's entries, waiting up to lockWait for
// another server to release it. The returned func releases it.
func (c Cache) lock(version string) (func(), error) {
	name := filepath.Join(c.dir, lockPrefix+version)
	f, err := os.OpenFile(name, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(lockWait)
	for {
		ok, err := tryLock(f)
		if err != nil {
			f.Close()
			return nil, fmt.Errorf("locking %s: %w", name, err)
		}
		if ok {
			return func() {
				_ = unlock(f)
				f.Close()
			}, nil
		}
		if time.Now().After(deadline) {
			f.Close()
			return nil, fmt.Errorf("locking %s: another server held it for over %v", name, lockWait)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// prune removes the entries of keep's processor version other than keep, so
// each version keeps only its latest entry, and unfinished entries old enough
// to be abandoned. Entries of other versions belong to other builds of the
// server, which may run against the same instance, so they stay. The caller
// holds keep's version lock.
func (c Cache) prune(keep string) error {
	_, version, ok := entryParts(keep)
	if !ok {
		return fmt.Errorf("%q isn't an entry name", keep)
	}
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return err
	}
	var errs []error
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || name == keep {
			continue
		}
		switch {
		case strings.HasPrefix(name, tmpPrefix):
			info, err := e.Info()
			if err != nil || time.Since(info.ModTime()) < staleTmp {
				continue
			}
		default:
			if _, v, ok := entryParts(name); !ok || v != version {
				continue
			}
		}
		if err := os.RemoveAll(filepath.Join(c.dir, name)); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// entryParts splits an entry folder's name, 16 hex digits, "-v" and a
// version number, into its hash and version. ok is false for any other name.
func entryParts(name string) (hash, version string, ok bool) {
	hash, version, ok = strings.Cut(name, "-v")
	if !ok || len(hash) != 16 {
		return "", "", false
	}
	if _, err := hex.DecodeString(hash); err != nil {
		return "", "", false
	}
	if _, err := strconv.Atoi(version); err != nil {
		return "", "", false
	}
	return hash, version, true
}

// Outcome says how Process got its Artifacts.
type Outcome struct {
	// Hit is true when the Artifacts came from the cache.
	Hit bool
	// Miss says why the cache missed, when it did.
	Miss error
	// Warnings are Build's, on a rebuild only.
	Warnings []string
	// StoreErr is why the rebuilt Artifacts couldn't be cached. It isn't
	// fatal: the next start rebuilds them.
	StoreErr error
}

// Process returns the Artifacts for doc: from the cache when it has them,
// otherwise built from the schema and then cached. Only a failure to build
// them is an error.
func Process(ctx context.Context, c Cache, doc *Document) (*Artifacts, Outcome, error) {
	key := Key(doc)
	a, err := c.Load(key)
	if err == nil {
		return a, Outcome{Hit: true}, nil
	}
	out := Outcome{Miss: err}
	model, warnings, err := Build(ctx, doc.Raw)
	if err != nil {
		return nil, out, fmt.Errorf("building the operation model: %w", err)
	}
	out.Warnings = warnings
	dts, err := DTS(model)
	if err != nil {
		return nil, out, fmt.Errorf("generating the TypeScript declarations: %w", err)
	}
	a = &Artifacts{Model: model, DTS: dts}
	out.StoreErr = c.Store(key, doc, a)
	return a, out, nil
}

func hash(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
