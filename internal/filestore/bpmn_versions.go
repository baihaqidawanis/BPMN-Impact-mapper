package filestore

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/bpmnver"
)

// BPMNVersionStore persists per-process BPMN revision history under Root:
//   - Root/processes/<process_id>.json  (process metadata + ordered version summaries)
//   - Root/versions/<version_id>.json   (immutable version record including XML)
type BPMNVersionStore struct {
	Root string
	mu   *sync.Mutex
}

func NewBPMNVersionStore(root string) *BPMNVersionStore {
	return &BPMNVersionStore{Root: root, mu: &sync.Mutex{}}
}

func (s *BPMNVersionStore) lock() func() {
	if s.mu == nil {
		return func() {}
	}
	s.mu.Lock()
	return s.mu.Unlock
}

func (s *BPMNVersionStore) processesDir() (string, error) {
	if strings.TrimSpace(s.Root) == "" {
		return "", errors.New("version store root is required")
	}
	root, err := filepath.Abs(s.Root)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "processes"), nil
}

func (s *BPMNVersionStore) versionsDir() (string, error) {
	if strings.TrimSpace(s.Root) == "" {
		return "", errors.New("version store root is required")
	}
	root, err := filepath.Abs(s.Root)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "versions"), nil
}

func (s *BPMNVersionStore) ListProcesses() ([]bpmnver.Process, error) {
	unlock := s.lock()
	defer unlock()
	dir, err := s.processesDir()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return []bpmnver.Process{}, nil
	}
	if err != nil {
		return nil, err
	}
	result := make([]bpmnver.Process, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if filepath.Ext(name) != ".json" {
			continue
		}
		id := strings.TrimSuffix(name, ".json")
		if !bpmnver.IsValidID(id) {
			continue
		}
		proc, err := s.readProcessLocked(id)
		if errors.Is(err, bpmnver.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		result = append(result, proc)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Repository != result[j].Repository {
			return strings.ToLower(result[i].Repository) < strings.ToLower(result[j].Repository)
		}
		if result[i].Name != result[j].Name {
			return strings.ToLower(result[i].Name) < strings.ToLower(result[j].Name)
		}
		return result[i].ID < result[j].ID
	})
	return result, nil
}

func (s *BPMNVersionStore) GetProcess(processID string) (bpmnver.Process, error) {
	unlock := s.lock()
	defer unlock()
	return s.readProcessLocked(processID)
}

func (s *BPMNVersionStore) CreateProcess(repository, repositoryPath, name string, level *int) (bpmnver.Process, error) {
	unlock := s.lock()
	defer unlock()
	return s.createProcessLocked(repository, repositoryPath, name, level)
}

func (s *BPMNVersionStore) createProcessLocked(repository, repositoryPath, name string, level *int) (bpmnver.Process, error) {
	repo, err := bpmnver.ValidateText("repository", repository, 160, true)
	if err != nil {
		return bpmnver.Process{}, err
	}
	repoPath, err := bpmnver.ValidateText("repository_path", repositoryPath, 400, false)
	if err != nil {
		return bpmnver.Process{}, err
	}
	procName, err := bpmnver.ValidateText("process_name", name, 160, true)
	if err != nil {
		return bpmnver.Process{}, err
	}
	lvl, err := bpmnver.ValidateLevel(level)
	if err != nil {
		return bpmnver.Process{}, err
	}
	id, err := bpmnver.NewID()
	if err != nil {
		return bpmnver.Process{}, err
	}
	now := bpmnver.NowUTC()
	proc := bpmnver.Process{
		ID:             id,
		Repository:     repo,
		RepositoryPath: repoPath,
		Name:           procName,
		Level:          lvl,
		CreatedAt:      now,
		UpdatedAt:      now,
		Versions:       []bpmnver.VersionSummary{},
	}
	if err := s.writeProcessLocked(proc); err != nil {
		return bpmnver.Process{}, err
	}
	return proc, nil
}

func (s *BPMNVersionStore) SaveVersion(input bpmnver.SaveVersionInput) (bpmnver.SaveVersionResult, error) {
	unlock := s.lock()
	defer unlock()

	if err := bpmnver.ValidateXML(input.XML); err != nil {
		return bpmnver.SaveVersionResult{}, err
	}
	label, err := bpmnver.ValidateText("label", input.Label, 80, false)
	if err != nil {
		return bpmnver.SaveVersionResult{}, err
	}
	note, err := bpmnver.ValidateText("note", input.Note, 300, false)
	if err != nil {
		return bpmnver.SaveVersionResult{}, err
	}
	fileName, err := bpmnver.ValidateText("file_name", input.FileName, 200, false)
	if err != nil {
		return bpmnver.SaveVersionResult{}, err
	}
	lvl, err := bpmnver.ValidateLevel(input.Level)
	if err != nil {
		return bpmnver.SaveVersionResult{}, err
	}
	repoPath, err := bpmnver.ValidateText("repository_path", input.RepositoryPath, 400, false)
	if err != nil {
		return bpmnver.SaveVersionResult{}, err
	}

	var proc bpmnver.Process
	if strings.TrimSpace(input.ProcessID) != "" {
		proc, err = s.readProcessLocked(strings.TrimSpace(input.ProcessID))
		if err != nil {
			return bpmnver.SaveVersionResult{}, err
		}
		if repoPath != "" && proc.RepositoryPath == "" {
			proc.RepositoryPath = repoPath
		}
		if lvl != nil && proc.Level == nil {
			proc.Level = lvl
		}
	} else {
		proc, err = s.createProcessLocked(input.Repository, repoPath, input.ProcessName, lvl)
		if err != nil {
			return bpmnver.SaveVersionResult{}, err
		}
	}

	xmlHash := bpmnver.XMLHash(input.XML)
	// Deduplicate identical XML within the same process.
	for _, existing := range proc.Versions {
		if existing.XMLSHA256 == xmlHash {
			return bpmnver.SaveVersionResult{
				Process:      proc,
				Version:      existing,
				Deduplicated: true,
			}, nil
		}
	}

	seq := 1
	for _, existing := range proc.Versions {
		if existing.Sequence >= seq {
			seq = existing.Sequence + 1
		}
	}
	if label == "" {
		label = fmt.Sprintf("v%d", seq)
	}
	verID, err := bpmnver.NewID()
	if err != nil {
		return bpmnver.SaveVersionResult{}, err
	}
	now := bpmnver.NowUTC()
	verLevel := lvl
	if verLevel == nil {
		verLevel = proc.Level
	}
	summary := bpmnver.VersionSummary{
		ID:        verID,
		ProcessID: proc.ID,
		Sequence:  seq,
		Label:     label,
		Note:      note,
		Level:     verLevel,
		FileName:  fileName,
		XMLSHA256: xmlHash,
		SavedAt:   now,
	}
	full := bpmnver.Version{
		VersionSummary: summary,
		XML:            input.XML,
	}
	if err := s.writeVersionLocked(full); err != nil {
		return bpmnver.SaveVersionResult{}, err
	}
	proc.Versions = append(proc.Versions, summary)
	proc.UpdatedAt = now
	if err := s.writeProcessLocked(proc); err != nil {
		return bpmnver.SaveVersionResult{}, err
	}
	return bpmnver.SaveVersionResult{
		Process:      proc,
		Version:      summary,
		Deduplicated: false,
	}, nil
}

func (s *BPMNVersionStore) GetVersion(versionID string) (bpmnver.Version, error) {
	unlock := s.lock()
	defer unlock()
	return s.readVersionLocked(versionID)
}

func (s *BPMNVersionStore) LinkAnalysis(processID, beforeVersionID, afterVersionID, analysisID, repositoryPath string) (bpmnver.Process, error) {
	unlock := s.lock()
	defer unlock()
	proc, err := s.readProcessLocked(processID)
	if err != nil {
		return bpmnver.Process{}, err
	}
	if repoPath, err := bpmnver.ValidateText("repository_path", repositoryPath, 400, false); err == nil && repoPath != "" && proc.RepositoryPath == "" {
		proc.RepositoryPath = repoPath
	}
	updated := false
	for i := range proc.Versions {
		id := proc.Versions[i].ID
		if id == beforeVersionID || id == afterVersionID {
			prevLen := len(proc.Versions[i].AnalysisIDs)
			proc.Versions[i].AnalysisIDs = bpmnver.AppendUnique(proc.Versions[i].AnalysisIDs, analysisID)
			if len(proc.Versions[i].AnalysisIDs) != prevLen {
				updated = true
			}
		}
	}
	if updated {
		proc.UpdatedAt = bpmnver.NowUTC()
		if err := s.writeProcessLocked(proc); err != nil {
			return bpmnver.Process{}, err
		}
	}
	return proc, nil
}

func (s *BPMNVersionStore) readProcessLocked(id string) (bpmnver.Process, error) {
	if !bpmnver.IsValidID(id) {
		return bpmnver.Process{}, bpmnver.ErrNotFound
	}
	dir, err := s.processesDir()
	if err != nil {
		return bpmnver.Process{}, err
	}
	target := filepath.Join(dir, id+".json")
	info, err := os.Lstat(target)
	if errors.Is(err, os.ErrNotExist) {
		return bpmnver.Process{}, bpmnver.ErrNotFound
	}
	if err != nil {
		return bpmnver.Process{}, err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Size() > 16<<20 {
		return bpmnver.Process{}, errors.New("invalid process history file")
	}
	f, err := os.Open(target)
	if err != nil {
		return bpmnver.Process{}, err
	}
	defer f.Close()
	var proc bpmnver.Process
	if err := json.NewDecoder(io.LimitReader(f, 16<<20)).Decode(&proc); err != nil {
		return bpmnver.Process{}, err
	}
	if proc.ID != id {
		return bpmnver.Process{}, errors.New("process ID mismatch")
	}
	if proc.Versions == nil {
		proc.Versions = []bpmnver.VersionSummary{}
	}
	sort.Slice(proc.Versions, func(i, j int) bool {
		if proc.Versions[i].Sequence != proc.Versions[j].Sequence {
			return proc.Versions[i].Sequence < proc.Versions[j].Sequence
		}
		return proc.Versions[i].SavedAt < proc.Versions[j].SavedAt
	})
	return proc, nil
}

func (s *BPMNVersionStore) writeProcessLocked(proc bpmnver.Process) error {
	if !bpmnver.IsValidID(proc.ID) {
		return errors.New("invalid process ID")
	}
	dir, err := s.processesDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	data, err := json.MarshalIndent(proc, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomicReplace(filepath.Join(dir, proc.ID+".json"), data)
}

func (s *BPMNVersionStore) readVersionLocked(id string) (bpmnver.Version, error) {
	if !bpmnver.IsValidID(id) {
		return bpmnver.Version{}, bpmnver.ErrNotFound
	}
	dir, err := s.versionsDir()
	if err != nil {
		return bpmnver.Version{}, err
	}
	target := filepath.Join(dir, id+".json")
	info, err := os.Lstat(target)
	if errors.Is(err, os.ErrNotExist) {
		return bpmnver.Version{}, bpmnver.ErrNotFound
	}
	if err != nil {
		return bpmnver.Version{}, err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Size() > 32<<20 {
		return bpmnver.Version{}, errors.New("invalid version file")
	}
	f, err := os.Open(target)
	if err != nil {
		return bpmnver.Version{}, err
	}
	defer f.Close()
	var ver bpmnver.Version
	if err := json.NewDecoder(io.LimitReader(f, 32<<20)).Decode(&ver); err != nil {
		return bpmnver.Version{}, err
	}
	if ver.ID != id {
		return bpmnver.Version{}, errors.New("version ID mismatch")
	}
	return ver, nil
}

func (s *BPMNVersionStore) writeVersionLocked(ver bpmnver.Version) error {
	if !bpmnver.IsValidID(ver.ID) {
		return errors.New("invalid version ID")
	}
	dir, err := s.versionsDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	data, err := json.Marshal(ver)
	if err != nil {
		return err
	}
	// Immutable version file: writeAtomic refuses to overwrite different content.
	return writeAtomic(filepath.Join(dir, ver.ID+".json"), data)
}

func writeAtomicReplace(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".ver-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpPath, path)
}
