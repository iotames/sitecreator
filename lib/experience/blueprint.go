package experience

import (
	"fmt"
	"strings"
)

// Blueprint is the channel-neutral contract for planning a digital experience.
// Detailed domain-specific content schemas and UI components are referenced by ID;
// they are not collapsed into this shared object.
type Blueprint struct {
	SchemaVersion string       `json:"schema_version"`
	ProjectKey    string       `json:"project_key"`
	ExperienceKey string       `json:"experience_key"`
	Name          string       `json:"name"`
	Kind          Kind         `json:"kind"`
	Channels      []Channel    `json:"channels"`
	Goals         []Goal       `json:"goals"`
	Audiences     []Audience   `json:"audiences"`
	Journeys      []Journey    `json:"journeys"`
	Capabilities  []Capability `json:"capabilities,omitempty"`
	Constraints   []string     `json:"constraints,omitempty"`
}

// Goal expresses an outcome, not an implementation task.
type Goal struct {
	Key         string `json:"key"`
	Description string `json:"description"`
	Measure     string `json:"measure,omitempty"`
}

// Audience is a concise audience definition; detailed research evidence is stored separately.
type Audience struct {
	Key         string   `json:"key"`
	Name        string   `json:"name"`
	Needs       []string `json:"needs,omitempty"`
	Constraints []string `json:"constraints,omitempty"`
}

// Journey describes a user or machine journey across the experience.
type Journey struct {
	Key            string   `json:"key"`
	Name           string   `json:"name"`
	Actor          string   `json:"actor"`
	Trigger        string   `json:"trigger"`
	Steps          []string `json:"steps"`
	SuccessOutcome string   `json:"success_outcome"`
}

// Capability is a versioned reference to an independently governed capability pack.
type Capability struct {
	Key     string `json:"key"`
	Version string `json:"version"`
}

// Validate ensures a blueprint is structurally complete enough to enter design review.
func (b Blueprint) Validate(catalog *Catalog) error {
	if b.SchemaVersion != "1" {
		return fmt.Errorf("experience: unsupported blueprint schema version %q", b.SchemaVersion)
	}
	if !validToken(b.ProjectKey) || !validToken(b.ExperienceKey) {
		return fmt.Errorf("experience: project_key and experience_key must be lower-case tokens")
	}
	if strings.TrimSpace(b.Name) == "" {
		return fmt.Errorf("experience: name is required")
	}
	if _, ok := catalog.Lookup(b.Kind); !ok {
		return fmt.Errorf("experience: unknown experience kind %q", b.Kind)
	}
	if len(b.Channels) == 0 {
		return fmt.Errorf("experience: at least one delivery channel is required")
	}
	seenChannels := make(map[Channel]bool, len(b.Channels))
	for _, channel := range b.Channels {
		if !validChannel(channel) {
			return fmt.Errorf("experience: unsupported channel %q", channel)
		}
		if seenChannels[channel] {
			return fmt.Errorf("experience: duplicate channel %q", channel)
		}
		seenChannels[channel] = true
	}
	if len(b.Goals) == 0 {
		return fmt.Errorf("experience: at least one measurable goal is required")
	}
	if len(b.Audiences) == 0 {
		return fmt.Errorf("experience: at least one audience is required")
	}
	if err := validateKeys("goal", goalKeys(b.Goals)); err != nil {
		return err
	}
	if err := validateKeys("audience", audienceKeys(b.Audiences)); err != nil {
		return err
	}
	if err := validateKeys("journey", journeyKeys(b.Journeys)); err != nil {
		return err
	}
	for _, goal := range b.Goals {
		if strings.TrimSpace(goal.Description) == "" || strings.TrimSpace(goal.Measure) == "" {
			return fmt.Errorf("experience: goal %q requires a description and measure", goal.Key)
		}
	}
	for _, audience := range b.Audiences {
		if strings.TrimSpace(audience.Name) == "" {
			return fmt.Errorf("experience: audience %q has no name", audience.Key)
		}
	}
	for _, journey := range b.Journeys {
		if strings.TrimSpace(journey.Name) == "" ||
			strings.TrimSpace(journey.Actor) == "" ||
			strings.TrimSpace(journey.Trigger) == "" ||
			strings.TrimSpace(journey.SuccessOutcome) == "" ||
			len(journey.Steps) == 0 {
			return fmt.Errorf("experience: journey %q is incomplete", journey.Key)
		}
		for _, step := range journey.Steps {
			if strings.TrimSpace(step) == "" {
				return fmt.Errorf("experience: journey %q contains an empty step", journey.Key)
			}
		}
	}
	for _, capability := range b.Capabilities {
		if !validToken(capability.Key) || strings.TrimSpace(capability.Version) == "" {
			return fmt.Errorf("experience: capability references require a valid key and version")
		}
	}
	return nil
}

func validateKeys(kind string, keys []string) error {
	seen := make(map[string]bool, len(keys))
	for _, key := range keys {
		if !validToken(key) {
			return fmt.Errorf("experience: invalid %s key %q", kind, key)
		}
		if seen[key] {
			return fmt.Errorf("experience: duplicate %s key %q", kind, key)
		}
		seen[key] = true
	}
	return nil
}

func goalKeys(items []Goal) []string {
	keys := make([]string, 0, len(items))
	for _, item := range items {
		keys = append(keys, item.Key)
	}
	return keys
}

func audienceKeys(items []Audience) []string {
	keys := make([]string, 0, len(items))
	for _, item := range items {
		keys = append(keys, item.Key)
	}
	return keys
}

func journeyKeys(items []Journey) []string {
	keys := make([]string, 0, len(items))
	for _, item := range items {
		keys = append(keys, item.Key)
	}
	return keys
}
