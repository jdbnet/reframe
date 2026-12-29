// Package remote is what the server, the command line client and workers say to each other.
package remote

import "github.com/jdbnet/reframe/internal/model"

type ClaimRequest struct {
	Kinds []string `json:"kinds"`
}

// Job is a file a worker has been given.
type Job struct {
	ID    int64  `json:"id"`
	Lease string `json:"lease"`
	Kind  string `json:"kind"`
	Name  string `json:"name"`
	Size  int64  `json:"size"`
	// SourceExt and OutputExt are the file extensions, so the worker need not trust a name.
	SourceExt string         `json:"sourceExt"`
	OutputExt string         `json:"outputExt"`
	Sections  model.Sections `json:"sections"`
}

type Progress struct {
	Progress float64 `json:"progress"`
}

type Failure struct {
	Error   string `json:"error"`
	Command string `json:"command"`
}

// The note and command go with the uploaded result as base64 headers.
const (
	NoteHeader    = "Reframe-Note"
	CommandHeader = "Reframe-Command"
)
