package repository

import (
	"os"
	"path/filepath"
	"time"
)

type RepoLocalOptions struct {
	Root           string
	TempPrefix     string
	DirMode        os.FileMode
	FileMode       os.FileMode
	SyncAfterWrite bool
	Now            func() time.Time
}

func RepoLocalOptionsDefault() RepoLocalOptions {
	return RepoLocalOptions{
		Root:           ".repo",
		TempPrefix:     ".tmp",
		DirMode:        0o755,
		FileMode:       0o644,
		SyncAfterWrite: true,
		Now:            time.Now,
	}
}

func (o RepoLocalOptions) Normalized() (RepoLocalOptions, error) {
	if o.Root == "" {
		o = RepoLocalOptionsDefault()
	}
	abs, err := filepath.Abs(o.Root)
	if err != nil {
		return RepoLocalOptions{}, err
	}
	if o.TempPrefix == "" {
		o.TempPrefix = ".tmp"
	}
	if o.DirMode == 0 {
		o.DirMode = 0o755
	}
	if o.FileMode == 0 {
		o.FileMode = 0o644
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	o.Root = abs
	if err := os.MkdirAll(abs, o.DirMode); err != nil {
		return RepoLocalOptions{}, err
	}
	return o, nil
}
