package core

// SkillSource is operator-managed input; a package is never executed while loading.
type CLIRequirement struct {
	Name    string `json:"name" yaml:"name"`
	Version string `json:"version,omitempty" yaml:"version,omitempty"`
}
type SkillRequirements struct {
	CLI []CLIRequirement `json:"cli,omitempty" yaml:"cli,omitempty"`
}

type PlatformSkillRef struct {
	ID         string `json:"id"`
	RevisionID string `json:"revision_id"`
}

type SkillSource struct {
	PlatformRef          *PlatformSkillRef `json:"platform_ref,omitempty"`
	PinnedContentVersion string            `json:"pinned_content_version,omitempty"`
	CLIRequirements      []CLIRequirement  `json:"cli_requirements,omitempty"`
	Path                 string            `json:"path,omitempty"`
	Alias                string            `json:"alias,omitempty"`
	Override             bool              `json:"override,omitempty"`
	Provenance           *SkillProvenance  `json:"provenance,omitempty"`
}
type SkillPackage struct {
	Requires    *SkillRequirements `json:"requires,omitempty"`
	Name        string             `json:"name"`
	Description string             `json:"description"`
	Version     string             `json:"version"`
	Files       map[string]string  `json:"files"`
}

// SkillProvenance describes an immutable imported package without credentials.
type SkillProvenance struct {
	Kind           string `json:"kind"`
	Repository     string `json:"repository,omitempty"`
	Ref            string `json:"ref,omitempty"`
	Commit         string `json:"commit,omitempty"`
	Path           string `json:"path,omitempty"`
	ContentVersion string `json:"content_version,omitempty"`
	ImportJobID    string `json:"import_job_id,omitempty"`
}
