// Package manifest manages deterministic, safe regeneration of output
// directories using a .aepgen-manifest.json file so user-authored files are
// never overwritten and hand-edited generated files are detected.
package manifest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// FileName is the manifest file written to the root of each generated output directory.
const FileName = ".aepgen-manifest.json"

// FormatVersion is the current schema version of .aepgen-manifest.json.
const FormatVersion = 1

// File represents a single file emitted by a generator.
type File struct {
	// Path is a slash-separated path relative to the output directory.
	Path string
	// Content is the raw file payload to write to disk.
	Content []byte
	// Mode is the file permission mode. Zero defaults to 0o644.
	Mode fs.FileMode
}

// Manifest records the files owned by aepgen in an output directory.
type Manifest struct {
	// Version is the manifest schema format version.
	Version int `json:"version"`
	// Target is the generator target name (for example "go" or "terraform").
	Target string `json:"target"`
	// Files maps each managed slash-separated relative path to its checksum metadata.
	Files map[string]FileEntry `json:"files"`
}

// FileEntry records metadata for a single managed file.
type FileEntry struct {
	// SHA256 is the lowercase hex-encoded SHA-256 digest of the generated content.
	SHA256 string `json:"sha256"`
}

// WriteOptions controls how Write applies generated files to disk.
type WriteOptions struct {
	// Target is the generator target name recorded in the manifest.
	Target string
	// Force overwrites hand-modified generated files and colliding untracked files.
	Force bool
	// DryRun computes the WriteResult without creating, modifying, or deleting files on disk.
	DryRun bool
}

// WriteResult summarizes the actions performed by Write.
type WriteResult struct {
	// Created lists relative paths of newly created files.
	Created []string
	// Updated lists relative paths of existing files whose contents changed.
	Updated []string
	// Unchanged lists relative paths of files whose contents already matched disk.
	Unchanged []string
	// Deleted lists relative paths of stale generated files removed from disk.
	Deleted []string
}

// ModifiedFilesError is returned when previously generated files were edited on
// disk or untracked user files collide with generated output paths and Force is false.
type ModifiedFilesError struct {
	// Paths lists the sorted relative paths that would be overwritten.
	Paths []string
}

func (e *ModifiedFilesError) Error() string {
	return fmt.Sprintf("refusing to overwrite hand-modified or untracked files (re-run with --force to overwrite): %s", strings.Join(e.Paths, ", "))
}

// Read loads .aepgen-manifest.json from outDir. If it does not exist, Read
// returns (nil, nil).
func Read(outDir string) (*Manifest, error) {
	p := filepath.Join(outDir, FileName)
	data, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading manifest %s: %w", p, err)
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("parsing manifest %s: %w", p, err)
	}
	if m.Files == nil {
		m.Files = map[string]FileEntry{}
	}
	return &m, nil
}

// Write applies files to outDir using .aepgen-manifest.json to safely update
// managed files, remove stale generated files, and leave user-added files
// untouched.
func Write(outDir string, files []File, opts WriteOptions) (*WriteResult, error) {
	if strings.TrimSpace(outDir) == "" {
		return nil, fmt.Errorf("output directory must not be empty")
	}

	normalized, err := normalizeAndValidateFiles(files)
	if err != nil {
		return nil, err
	}

	prev, err := Read(outDir)
	if err != nil {
		return nil, err
	}

	// Pre-flight check: detect hand-modified managed files AND pre-existing
	// untracked files at generated output paths before writing anything to disk.
	if !opts.Force {
		conflicts := map[string]struct{}{}
		if prev != nil {
			for relPath, entry := range prev.Files {
				diskPath := filepath.Join(outDir, filepath.FromSlash(relPath))
				diskBytes, err := os.ReadFile(diskPath)
				if errors.Is(err, os.ErrNotExist) {
					continue
				}
				if err != nil {
					return nil, fmt.Errorf("checking managed file %s: %w", relPath, err)
				}
				if hashBytes(diskBytes) != entry.SHA256 {
					conflicts[relPath] = struct{}{}
				}
			}
		}
		for _, f := range normalized {
			if isTracked(prev, f.Path) {
				continue
			}
			diskPath := filepath.Join(outDir, filepath.FromSlash(f.Path))
			diskBytes, err := os.ReadFile(diskPath)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, fmt.Errorf("checking untracked file %s: %w", f.Path, err)
			}
			if hashBytes(diskBytes) != hashBytes(f.Content) {
				conflicts[f.Path] = struct{}{}
			}
		}
		if len(conflicts) > 0 {
			paths := make([]string, 0, len(conflicts))
			for p := range conflicts {
				paths = append(paths, p)
			}
			sort.Strings(paths)
			return nil, &ModifiedFilesError{Paths: paths}
		}
	}

	res := &WriteResult{}
	nextManifest := &Manifest{
		Version: FormatVersion,
		Target:  opts.Target,
		Files:   make(map[string]FileEntry, len(normalized)),
	}

	newSet := make(map[string]struct{}, len(normalized))
	for _, f := range normalized {
		newSet[f.Path] = struct{}{}
		newHash := hashBytes(f.Content)
		nextManifest.Files[f.Path] = FileEntry{SHA256: newHash}

		diskPath := filepath.Join(outDir, filepath.FromSlash(f.Path))
		existingBytes, readErr := os.ReadFile(diskPath)
		switch {
		case errors.Is(readErr, os.ErrNotExist):
			res.Created = append(res.Created, f.Path)
		case readErr != nil:
			return nil, fmt.Errorf("reading existing file %s: %w", f.Path, readErr)
		case hashBytes(existingBytes) == newHash:
			res.Unchanged = append(res.Unchanged, f.Path)
			continue
		default:
			res.Updated = append(res.Updated, f.Path)
		}

		if opts.DryRun {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(diskPath), 0o755); err != nil {
			return nil, fmt.Errorf("creating directory for %s: %w", f.Path, err)
		}
		mode := f.Mode
		if mode == 0 {
			mode = 0o644
		}
		if err := os.WriteFile(diskPath, f.Content, mode); err != nil {
			return nil, fmt.Errorf("writing %s: %w", f.Path, err)
		}
	}

	// Remove stale files that were previously generated by aepgen.
	if prev != nil {
		var stale []string
		for relPath := range prev.Files {
			if _, ok := newSet[relPath]; !ok {
				stale = append(stale, relPath)
			}
		}
		sort.Strings(stale)
		for _, relPath := range stale {
			diskPath := filepath.Join(outDir, filepath.FromSlash(relPath))
			res.Deleted = append(res.Deleted, relPath)
			if opts.DryRun {
				continue
			}
			if err := os.Remove(diskPath); err != nil && !errors.Is(err, os.ErrNotExist) {
				return nil, fmt.Errorf("removing stale file %s: %w", relPath, err)
			}
			pruneEmptyParents(filepath.Dir(diskPath), outDir)
		}
	}

	if !opts.DryRun {
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return nil, fmt.Errorf("creating output directory %s: %w", outDir, err)
		}
		manifestBytes, err := json.MarshalIndent(nextManifest, "", "  ")
		if err != nil {
			return nil, fmt.Errorf("marshaling manifest: %w", err)
		}
		manifestBytes = append(manifestBytes, '\n')
		if err := os.WriteFile(filepath.Join(outDir, FileName), manifestBytes, 0o644); err != nil {
			return nil, fmt.Errorf("writing manifest: %w", err)
		}
	}

	return res, nil
}

func isTracked(m *Manifest, relPath string) bool {
	if m == nil {
		return false
	}
	_, ok := m.Files[relPath]
	return ok
}

func normalizeAndValidateFiles(files []File) ([]File, error) {
	seen := make(map[string]struct{}, len(files))
	out := make([]File, 0, len(files))
	for _, f := range files {
		clean := filepath.ToSlash(filepath.Clean(f.Path))
		if clean == "" || clean == "." || strings.HasPrefix(clean, "/") || clean == ".." || strings.HasPrefix(clean, "../") {
			return nil, fmt.Errorf("invalid generated file path %q", f.Path)
		}
		if clean == FileName {
			return nil, fmt.Errorf("generator must not emit reserved manifest file %q", FileName)
		}
		if _, dup := seen[clean]; dup {
			return nil, fmt.Errorf("duplicate generated file path %q", clean)
		}
		seen[clean] = struct{}{}
		f.Path = clean
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Path < out[j].Path
	})
	return out, nil
}

func pruneEmptyParents(dir, stopAt string) {
	stopClean := filepath.Clean(stopAt)
	for {
		cur := filepath.Clean(dir)
		if cur == stopClean || cur == "." || cur == string(filepath.Separator) {
			return
		}
		entries, err := os.ReadDir(cur)
		if err != nil || len(entries) > 0 {
			return
		}
		if err := os.Remove(cur); err != nil {
			return
		}
		dir = filepath.Dir(cur)
	}
}

func hashBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
