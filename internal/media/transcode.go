package media

// SupportedAudioCodecs are codecs that ElevenLabs accepts directly.
var SupportedAudioCodecs = map[string]bool{
	"mp3":       true,
	"wav":       true, // pcm_*
	"flac":      true,
	"aac":       true,
	"vorbis":    true, // ogg
	"opus":      true,
	"pcm_s16le": true,
	"pcm_s24le": true,
	"pcm_f32le": true,
}

// SupportedAudioExtensions are file extensions ElevenLabs accepts.
var SupportedAudioExtensions = map[string]bool{
	".mp3":  true,
	".wav":  true,
	".flac": true,
	".m4a":  true,
	".aac":  true,
	".ogg":  true,
	".opus": true,
	".webm": true,
	".aiff": true,
}

// SupportedVideoExtensions are video file extensions we handle.
var SupportedVideoExtensions = map[string]bool{
	".mp4":  true,
	".mkv":  true,
	".avi":  true,
	".mov":  true,
	".wmv":  true,
	".flv":  true,
	".webm": true,
	".mpeg": true,
	".3gp":  true,
}

// NeedsTranscode returns true if the codec needs transcoding to MP3.
func NeedsTranscode(codecName string) bool {
	return !SupportedAudioCodecs[codecName]
}

// IsSupportedFile checks if a file extension is supported (audio or video).
func IsSupportedFile(ext string) bool {
	return SupportedAudioExtensions[ext] || SupportedVideoExtensions[ext]
}

// IsVideoFile checks if the extension is a video format.
func IsVideoFile(ext string) bool {
	return SupportedVideoExtensions[ext]
}
