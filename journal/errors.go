package journal

import "errors"

var (
	JournalErrClosed          = errors.New("journal: closed")
	JournalErrChecksum        = errors.New("journal: checksum mismatch")
	JournalErrTruncated       = errors.New("journal: truncated record")
	JournalErrCorrupt         = errors.New("journal: corrupt record")
	JournalErrSequence        = errors.New("journal: sequence mismatch")
	JournalErrInvalidArgument = errors.New("journal: invalid argument")
)
