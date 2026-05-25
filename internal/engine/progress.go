package engine

// Phase represents the current processing phase.
type Phase int

const (
	PhaseProbing    Phase = iota
	PhaseExtracting
	PhaseSplitting
	PhaseUploading
	PhaseMerging
	PhaseGenerating
	PhaseDone
	PhaseFailed
)

func (p Phase) String() string {
	switch p {
	case PhaseProbing:
		return "Probing media"
	case PhaseExtracting:
		return "Extracting audio"
	case PhaseSplitting:
		return "Splitting audio"
	case PhaseUploading:
		return "Uploading chunks"
	case PhaseMerging:
		return "Merging transcripts"
	case PhaseGenerating:
		return "Generating subtitles"
	case PhaseDone:
		return "Done"
	case PhaseFailed:
		return "Failed"
	default:
		return "Unknown"
	}
}

// ChunkStatus is the status of a single chunk upload.
type ChunkStatus int

const (
	ChunkPending   ChunkStatus = iota
	ChunkUploading
	ChunkDone
	ChunkFailed
	ChunkRetrying
)

func (c ChunkStatus) Symbol() string {
	switch c {
	case ChunkPending:
		return "·"
	case ChunkUploading:
		return "↑"
	case ChunkDone:
		return "✓"
	case ChunkFailed:
		return "✗"
	case ChunkRetrying:
		return "↻"
	default:
		return "?"
	}
}

// Progress reports transcription progress.
type Progress struct {
	Phase         Phase
	Percent       float64 // 0–100, used by PhaseExtracting
	ChunkTotal    int
	ChunkStatuses []ChunkStatus
	CurrentKey    string // masked key
	ActiveKeys    int
	Error         string
}

// ProgressCallback is called when progress changes.
type ProgressCallback func(Progress)
