package core

// SkillSource is operator-managed input; a package is never executed while loading.
type SkillSource struct {
	Path       string           `json:"path"`
	Alias      string           `json:"alias,omitempty"`
	Override   bool             `json:"override,omitempty"`
	Provenance *SkillProvenance `json:"provenance,omitempty"`
}
type SkillPackage struct {
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Version     string            `json:"version"`
	Files       map[string]string `json:"files"`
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
