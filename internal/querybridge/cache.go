package querybridge

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
)

// CacheStore keeps bridge answers across server restarts. A local model can
// answer the same prompt differently after a reload even at temperature 0,
// so without it two runs of one case could retrieve with different words.
// With it, every run after the first reuses the first answer for the same
// model, options, vocabulary and labels.
type CacheStore interface {
	Load(key string) (map[string][]string, bool)
	Save(key string, value map[string][]string) error
}

// DirCache stores one JSON file per cache key under Root. Deleting the
// directory makes the next analysis ask the model again.
type DirCache struct{ Root string }

var cacheKeyPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

func (c DirCache) path(key string) (string, bool) {
	if c.Root == "" || !cacheKeyPattern.MatchString(key) {
		return "", false
	}
	return filepath.Join(c.Root, key+".json"), true
}

// Load returns a stored answer; a missing or unreadable entry is a miss.
func (c DirCache) Load(key string) (map[string][]string, bool) {
	file, ok := c.path(key)
	if !ok {
		return nil, false
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, false
	}
	var entry struct {
		Words map[string][]string `json:"words"`
	}
	if json.Unmarshal(data, &entry) != nil || entry.Words == nil {
		return nil, false
	}
	return entry.Words, true
}

// Save writes the answer atomically, so a crash never leaves half an entry.
func (c DirCache) Save(key string, value map[string][]string) error {
	file, ok := c.path(key)
	if !ok {
		return errors.New("invalid bridge cache key")
	}
	if err := os.MkdirAll(c.Root, 0o750); err != nil {
		return err
	}
	data, err := json.Marshal(struct {
		Version string              `json:"version"`
		Words   map[string][]string `json:"words"`
	}{Version, value})
	if err != nil {
		return err
	}
	temp, err := os.CreateTemp(c.Root, ".entry-*")
	if err != nil {
		return err
	}
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		os.Remove(temp.Name())
		return err
	}
	if err := temp.Close(); err != nil {
		os.Remove(temp.Name())
		return err
	}
	if err := os.Rename(temp.Name(), file); err != nil {
		os.Remove(temp.Name())
		return err
	}
	return nil
}
