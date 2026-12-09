package models

import "time"

// PRState is what gitura keeps on one of a user's pull requests: the local checkout set or found for it, a
// desktop-only path.
type PRState struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	Owner     string    `json:"owner"`
	Repo      string    `json:"repo"`
	Number    int       `json:"number"`
	LocalPath string    `json:"local_path"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// TableName names PRState's table; the convention would split "PR".
func (PRState) TableName() string { return "pr_states" }

// ViewedSubmoduleFile is a user's viewed mark on a file inside a pull request's submodule bump that no
// submodule PR can hold; it lasts while the file's change matches Fingerprint. Submodule is the repo listing
// path, since one path can be in two (a directory turned into a nested submodule); Pointer tells a nested
// submodule's pointer row from a regular file at its path.
type ViewedSubmoduleFile struct {
	ID          int64     `json:"id"`
	UserID      int64     `json:"user_id"`
	Owner       string    `json:"owner"`
	Repo        string    `json:"repo"`
	Number      int       `json:"number"`
	Submodule   string    `json:"submodule"`
	Path        string    `json:"path"`
	Pointer     bool      `json:"pointer"`
	Fingerprint string    `json:"fingerprint"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}
