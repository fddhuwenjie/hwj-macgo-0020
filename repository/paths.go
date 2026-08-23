package repository

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type RepoPathSet struct {
	Root        string
	Services    string
	Generations string
	Snapshots   string
	Journal     string
	Audit       string
	Recovery    string
}

var repoSegmentPattern = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9._-]*$")

func NewRepoPathSet(root string) (RepoPathSet, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return RepoPathSet{}, err
	}
	set := RepoPathSet{
		Root:        abs,
		Services:    filepath.Join(abs, "services"),
		Generations: filepath.Join(abs, "generations"),
		Snapshots:   filepath.Join(abs, "snapshots"),
		Journal:     filepath.Join(abs, "journal"),
		Audit:       filepath.Join(abs, "audit"),
		Recovery:    filepath.Join(abs, "recovery"),
	}
	if err := set.Ensure(); err != nil {
		return RepoPathSet{}, err
	}
	return set, nil
}

func (p RepoPathSet) Ensure() error {
	for _, dir := range []string{p.Root, p.Services, p.Generations, p.Snapshots, p.Journal, p.Audit, p.Recovery} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return nil
}

func repoSafeSegment(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", RepoErrInvalidArgument
	}
	if len(value) > 128 {
		return "", fmt.Errorf("repository: segment too long: %w", RepoErrPathUnsafe)
	}
	if !repoSegmentPattern.MatchString(value) {
		return "", fmt.Errorf("repository: unsafe segment: %w", RepoErrPathUnsafe)
	}
	return value, nil
}

func (p RepoPathSet) KindDir(kind string) (string, error) {
	seg, err := repoSafeSegment(kind)
	if err != nil {
		return "", err
	}
	switch seg {
	case "services":
		return p.Services, nil
	case "generations":
		return p.Generations, nil
	case "snapshots":
		return p.Snapshots, nil
	case "journal":
		return p.Journal, nil
	case "audit":
		return p.Audit, nil
	case "recovery":
		return p.Recovery, nil
	default:
		return "", fmt.Errorf("repository: unknown kind: %w", RepoErrPathUnsafe)
	}
}

func (p RepoPathSet) ObjectPath(kind, id string) (string, error) {
	dir, err := p.KindDir(kind)
	if err != nil {
		return "", err
	}
	seg, err := repoSafeSegment(id)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, seg+".json"), nil
}
