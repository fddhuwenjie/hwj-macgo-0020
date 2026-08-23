package repository

import "errors"

var (
	RepoErrObjectMissing   = errors.New("repository: object missing")
	RepoErrVersionConflict = errors.New("repository: version conflict")
	RepoErrPathUnsafe      = errors.New("repository: unsafe path")
	RepoErrDecoding        = errors.New("repository: decoding failed")
	RepoErrClosed          = errors.New("repository: closed")
	RepoErrInvalidArgument = errors.New("repository: invalid argument")
)

func RepoIsNotFound(err error) bool {
	return errors.Is(err, RepoErrObjectMissing)
}

func RepoIsConflict(err error) bool {
	return errors.Is(err, RepoErrVersionConflict)
}
