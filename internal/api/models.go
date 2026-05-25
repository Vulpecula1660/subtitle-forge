package api

// TranscribeRequest holds parameters for a transcription API call.
type TranscribeRequest struct {
	FilePath              string   // local file to upload (mutually exclusive with SourceURL)
	SourceURL             string   // URL for server-side download
	ModelID               string   // "scribe_v1" or "scribe_v2"
	LanguageCode          string   // ISO-639-1/3, empty = auto-detect
	Diarize               bool
	NumSpeakers           int      // 0 = auto
	TagAudioEvents        bool
	TimestampsGranularity string   // "none", "word", "character"
	NoVerbatim            bool     // remove fillers (scribe_v2 only)
	Temperature           float64  // 0 = model default
	Keyterms              []string // bias terms (max 1000)
	EnableLogging         bool     // store transcript server-side
}

// TranscribeResponse is the API response.
type TranscribeResponse struct {
	LanguageCode        string  `json:"language_code"`
	LanguageProbability float64 `json:"language_probability"`
	Text                string  `json:"text"`
	Words               []Word  `json:"words"`
}

// Word is a single token from the API.
type Word struct {
	Text      string  `json:"text"`
	Start     float64 `json:"start"`
	End       float64 `json:"end"`
	Type      string  `json:"type"`       // "word", "spacing", "audio_event"
	SpeakerID string  `json:"speaker_id"` // only with diarize=true
}

// APIErrorResponse is the error body from ElevenLabs.
type APIErrorResponse struct {
	Detail APIErrorDetail `json:"detail"`
}

type APIErrorDetail struct {
	Status  string `json:"status"`
	Message string `json:"message"`
}
