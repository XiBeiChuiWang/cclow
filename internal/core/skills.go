package core

// SkillSource is operator-managed input; a package is never executed while loading.
type SkillSource struct {
	Path     string `json:"path"`
	Alias    string `json:"alias,omitempty"`
	Override bool   `json:"override,omitempty"`
}
type SkillPackage struct {
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Version     string            `json:"version"`
	Files       map[string]string `json:"files"`
}
