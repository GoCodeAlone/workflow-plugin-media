package internal

import (
	"errors"
	"slices"
	"sync"

	core "github.com/GoCodeAlone/workflow-plugin-compute-core/protocol"
)

type DestinationSet struct {
	mu           sync.Mutex
	destinations []core.StreamDestination
}

func NewDestinationSet() *DestinationSet {
	return &DestinationSet{}
}

func (s *DestinationSet) Add(destination core.StreamDestination) error {
	if destination.TargetRef == "" {
		return errors.New("target_ref is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.destinations {
		if s.destinations[i].TargetRef == destination.TargetRef {
			s.destinations[i] = destination
			return nil
		}
	}
	s.destinations = append(s.destinations, destination)
	return nil
}

func (s *DestinationSet) Remove(targetRef string) error {
	if targetRef == "" {
		return errors.New("target_ref is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := slices.IndexFunc(s.destinations, func(destination core.StreamDestination) bool {
		return destination.TargetRef == targetRef
	})
	if idx == -1 {
		return errors.New("destination not found")
	}
	s.destinations = slices.Delete(s.destinations, idx, idx+1)
	return nil
}

func (s *DestinationSet) List() []core.StreamDestination {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.destinations)
}
