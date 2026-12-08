package agentjobs

import (
	"context"
	"sort"
	"time"
)

// LoadedModel is one model the model server holds in memory. Ours marks the
// models this server's agent or query bridge uses.
type LoadedModel struct {
	Name      string    `json:"name"`
	SizeBytes int64     `json:"size_bytes"`
	VRAMBytes int64     `json:"vram_bytes"`
	ExpiresAt time.Time `json:"expires_at,omitempty"`
	Ours      bool      `json:"ours"`
}

// ModelRuntime reads and frees the memory of the model server.
// Implementations unload models through the model server's own API; they
// never stop the model server or any other process.
type ModelRuntime interface {
	Loaded(context.Context) ([]LoadedModel, error)
	UnloadMany(context.Context, []string) ([]string, error)
}

// RuntimeView is what the web shows about model memory.
type RuntimeView struct {
	Models     []LoadedModel `json:"models"`
	OurModels  []string      `json:"our_models"`
	Busy       bool          `json:"busy"`
	KeepAlive  string        `json:"keep_alive,omitempty"`
	IdleUnload string        `json:"idle_unload,omitempty"`
}

// ourModels lists the models the configured agent and the query bridge use.
func (s *Service) ourModels() []string {
	seen := map[string]bool{}
	var names []string
	add := func(name string) {
		if name != "" && !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	if named, ok := s.Model.(interface{ ModelNames() []string }); ok {
		for _, name := range named.ModelNames() {
			add(name)
		}
	}
	for _, name := range s.ExtraModels {
		add(name)
	}
	sort.Strings(names)
	return names
}

// ModelMemory reports the models in memory on the model server.
func (s *Service) ModelMemory(ctx context.Context) (RuntimeView, error) {
	s.mu.Lock()
	ours := s.ourModels()
	busy := s.active
	runtime := s.Runtime
	s.mu.Unlock()
	view := RuntimeView{OurModels: ours, Busy: busy, KeepAlive: s.KeepAlive}
	if s.IdleUnload > 0 {
		view.IdleUnload = s.IdleUnload.String()
	}
	if runtime == nil {
		return view, ErrConfiguration
	}
	loaded, err := runtime.Loaded(ctx)
	if err != nil {
		return view, err
	}
	mine := map[string]bool{}
	for _, name := range ours {
		mine[name], mine[name+":latest"] = true, true
	}
	for i := range loaded {
		loaded[i].Ours = mine[loaded[i].Name]
	}
	view.Models = loaded
	return view, nil
}

// FreeModelMemory unloads this server's models now. It refuses while a review
// runs, so a job never loses its model mid-turn, and holds the service lock so
// no job starts during the unload.
func (s *Service) FreeModelMemory(ctx context.Context) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.active {
		return nil, ErrBusy
	}
	if s.Runtime == nil {
		return nil, ErrConfiguration
	}
	return s.Runtime.UnloadMany(ctx, s.ourModels())
}

// unloadWhenIdle frees the models IdleUnload after a job ends, unless another
// job started in the meantime. Back-to-back evaluation runs therefore keep the
// model loaded, and an idle server frees GPU memory without waiting for the
// model server's keep-alive.
func (s *Service) unloadWhenIdle(generation int) {
	if s.Runtime == nil || s.IdleUnload <= 0 {
		return
	}
	s.idle.Add(1)
	go func() {
		defer s.idle.Done()
		timer := time.NewTimer(s.IdleUnload)
		defer timer.Stop()
		base := safeBase(s.Base)
		select {
		case <-timer.C:
		case <-base.Done():
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.active || s.generation != generation {
			return
		}
		ctx, cancel := context.WithTimeout(base, 30*time.Second)
		defer cancel()
		freed, err := s.Runtime.UnloadMany(ctx, s.ourModels())
		if err != nil && s.LogError != nil {
			s.LogError(err)
		}
		if len(freed) > 0 && s.LogInfo != nil {
			s.LogInfo("model memory freed after idle job end: " + joinNames(freed))
		}
	}()
}

func joinNames(names []string) string {
	out := ""
	for i, name := range names {
		if i > 0 {
			out += ", "
		}
		out += name
	}
	return out
}
