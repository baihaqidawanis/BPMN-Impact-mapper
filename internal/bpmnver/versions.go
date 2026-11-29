// Package bpmnver owns per-process BPMN revision history contracts and validation.
package bpmnver

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/bpmn"
)

var (
	ErrNotFound     = errors.New("bpmn version or process not found")
	ErrInvalidInput = errors.New("invalid bpmn version input")
)

// Process groups ordered BPMN revisions for a single logical business process
// within a repository. Processes have stable IDs so display names can evolve
// without merging unrelated diagrams that happen to share a filename.
type Process struct {
	ID             string           `json:"id"`
	Repository     string           `json:"repository"`
	RepositoryPath string           `json:"repository_path,omitempty"`
	Name           string           `json:"name"`
	Level          *int             `json:"level,omitempty"`
	CreatedAt      string           `json:"created_at"`
	UpdatedAt      string           `json:"updated_at"`
	Versions       []VersionSummary `json:"versions"`
}

// VersionSummary is the lightweight metadata returned in process listings.
type VersionSummary struct {
	ID          string   `json:"id"`
	ProcessID   string   `json:"process_id"`
	Sequence    int      `json:"sequence"`
	Label       string   `json:"label"`
	Note        string   `json:"note,omitempty"`
	Level       *int     `json:"level,omitempty"`
	FileName    string   `json:"file_name,omitempty"`
	XMLSHA256   string   `json:"xml_sha256"`
	SavedAt     string   `json:"saved_at"`
	AnalysisIDs []string `json:"analysis_ids,omitempty"`
}

// Version is the immutable stored BPMN revision including its full XML payload.
type Version struct {
	VersionSummary
	XML string `json:"xml"`
}

// SaveVersionInput describes a request to save a BPMN revision into an existing
// process (when ProcessID is set) or a newly confirmed process (when ProcessID
// is empty and Repository + ProcessName are set).
type SaveVersionInput struct {
	ProcessID      string `json:"process_id,omitempty"`
	Repository     string `json:"repository,omitempty"`
	RepositoryPath string `json:"repository_path,omitempty"`
	ProcessName    string `json:"process_name,omitempty"`
	Label          string `json:"label,omitempty"`
	Note           string `json:"note,omitempty"`
	Level          *int   `json:"level,omitempty"`
	FileName       string `json:"file_name,omitempty"`
	XML            string `json:"xml"`
}

// SaveVersionResult returns the persisted (or deduplicated existing) version
// together with its updated process summary.
type SaveVersionResult struct {
	Process      Process        `json:"process"`
	Version      VersionSummary `json:"version"`
	Deduplicated bool           `json:"deduplicated"`
}

// Store persists per-process BPMN version history locally.
type Store interface {
	ListProcesses() ([]Process, error)
	GetProcess(processID string) (Process, error)
	CreateProcess(repository, repositoryPath, name string, level *int) (Process, error)
	SaveVersion(input SaveVersionInput) (SaveVersionResult, error)
	GetVersion(versionID string) (Version, error)
	LinkAnalysis(processID, beforeVersionID, afterVersionID, analysisID, repositoryPath string) (Process, error)
}

func NewID() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]), nil
}

func IsValidID(id string) bool {
	if len(id) != 32 {
		return false
	}
	for _, r := range id {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
			return false
		}
	}
	return true
}

func XMLHash(xml string) string {
	sum := sha256.Sum256([]byte(xml))
	return hex.EncodeToString(sum[:])
}

func ValidateText(field, value string, maxLen int, required bool) (string, error) {
	trimmed := strings.TrimSpace(value)
	if required && trimmed == "" {
		return "", fmt.Errorf("%w: %s is required", ErrInvalidInput, field)
	}
	if len(trimmed) > maxLen || strings.ContainsAny(trimmed, "\x00\r\n") {
		return "", fmt.Errorf("%w: %s must be single-line text up to %d bytes", ErrInvalidInput, field, maxLen)
	}
	return trimmed, nil
}

func ValidateLevel(level *int) (*int, error) {
	if level == nil {
		return nil, nil
	}
	if *level < 0 || *level > 3 {
		return nil, fmt.Errorf("%w: BPMN level must be between 0 and 3", ErrInvalidInput)
	}
	v := *level
	return &v, nil
}

func ValidateXML(xml string) error {
	if strings.TrimSpace(xml) == "" {
		return fmt.Errorf("%w: BPMN XML is required", ErrInvalidInput)
	}
	if _, err := bpmn.Parse([]byte(xml), bpmn.Limits{}); err != nil {
		return fmt.Errorf("%w: invalid BPMN XML: %v", ErrInvalidInput, err)
	}
	return nil
}

func NowUTC() string {
	return time.Now().UTC().Format(time.RFC3339)
}

func AppendUnique(list []string, value string) []string {
	if value == "" {
		return list
	}
	for _, item := range list {
		if item == value {
			return list
		}
	}
	return append(list, value)
}
