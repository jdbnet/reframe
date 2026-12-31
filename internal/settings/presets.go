package settings

import (
	"crypto/rand"
	"encoding/hex"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jdbnet/reframe/internal/model"
)

// Preset is a named set of conversion settings. Only the types it switches on are applied, so
// presets for different types can be combined.
type Preset struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	BuiltIn     bool           `json:"builtIn"`
	Profile     model.Sections `json:"profile"`
}

// maxPresets keeps the saved list inside one settings value on MariaDB.
const maxPresets = 40

func videoPreset(codec, resolution, crf, speed, container, audio string) model.Sections {
	return model.Sections{Video: model.VideoSection{
		Enabled: true, VideoCodec: codec, Resolution: resolution, CRF: crf, Preset: speed, AudioCodec: audio,
		Container: container, KeepExtraStreams: true, SkipMatching: true,
	}}
}

// keepOriginalIfLarger leaves the original alone when converting would not save anything.
func keepOriginalIfLarger(s model.Sections) model.Sections {
	s.Video.KeepOriginalIfLarger = true
	return s
}

func imagePreset(format string, size, quality int, removeLocation bool) model.Sections {
	return model.Sections{Image: model.ImageSection{
		Enabled: true, Format: format, Width: size, Height: size, FitMode: "fit", PreserveAspect: true,
		Quality: quality, SkipMatching: size == 0, RemoveLocation: removeLocation,
	}}
}

func audioPreset(codec, container, bitrate string) model.Sections {
	return model.Sections{Audio: model.AudioSection{
		Enabled: true, Codec: codec, Container: container, Bitrate: bitrate, SkipMatching: true,
	}}
}

// BuiltInPresets ship with Reframe and cannot be changed. The first of each type is the one the
// web app suggests.
func BuiltInPresets() []Preset {
	list := []Preset{
		{ID: "space", Name: "Save space", Description: "H.265 in MKV. Much smaller and looks the same to most people.",
			Profile: keepOriginalIfLarger(videoPreset("libx265", "", "22", "medium", "mkv", "copy"))},
		{ID: "archive", Name: "Best quality", Description: "H.265 at a higher quality. Slower, for films worth keeping.",
			Profile: videoPreset("libx265", "", "20", "slow", "mkv", "copy")},
		{ID: "web", Name: "Plays anywhere", Description: "H.264 MP4 up to 1080p, for browsers, TVs and old devices.",
			Profile: videoPreset("libx264", "1080p", "21", "medium", "mp4", "aac")},
		{ID: "phone", Name: "Phone sized", Description: "H.265 MP4 up to 720p.",
			Profile: videoPreset("libx265", "720p", "24", "medium", "mp4", "aac")},
		{ID: "small", Name: "Smallest video", Description: "AV1. The smallest files, but slow to make.",
			Profile: videoPreset("libsvtav1", "", "35", "6", "mkv", "copy")},

		{ID: "webp", Name: "Smaller pictures", Description: "WebP at full size. Usually less than half the space.",
			Profile: imagePreset("webp", 0, 85, false)},
		{ID: "web-images", Name: "Ready for the web", Description: "WebP up to 1920 pixels, with the location removed.",
			Profile: imagePreset("webp", 1920, 82, true)},
		{ID: "jpeg", Name: "JPEG everywhere", Description: "JPEG at full size, which everything can open.",
			Profile: imagePreset("jpeg", 0, 90, false)},
		{ID: "avif", Name: "Smallest pictures", Description: "AVIF. Smaller still, but older software cannot open it.",
			Profile: imagePreset("avif", 0, 70, false)},

		{ID: "mp3", Name: "MP3", Description: "320k, which plays on anything.",
			Profile: audioPreset("libmp3lame", "mp3", "320k")},
		{ID: "music", Name: "Phone music", Description: "AAC 192k. Good sound in less space.",
			Profile: audioPreset("aac", "m4a", "192k")},
		{ID: "opus", Name: "Small audio", Description: "Opus 128k, for speech and large libraries.",
			Profile: audioPreset("libopus", "opus", "128k")},
		{ID: "flac", Name: "Lossless", Description: "FLAC. No quality is lost.",
			Profile: audioPreset("flac", "flac", "")},
	}
	for i := range list {
		list[i].BuiltIn = true
	}
	return list
}

func (s *Store) saved() ([]Preset, error) {
	list := []Preset{}
	return list, s.load("presets", &list)
}

// Presets lists the built-in ones followed by those saved here.
func (s *Store) Presets() ([]Preset, error) {
	list, err := s.saved()
	return append(BuiltInPresets(), list...), err
}

// SavePreset adds a preset, or replaces the saved one with the same name.
func (s *Store) SavePreset(name string, profile model.Sections) (Preset, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 60 {
		return Preset{}, Invalid("give the preset a name of up to 60 characters")
	}
	if err := profile.Validate(); err != nil {
		return Preset{}, Invalid(err.Error())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.saved()
	if err != nil {
		return Preset{}, err
	}
	p := Preset{Name: name, Profile: profile}
	if i := slices.IndexFunc(list, func(o Preset) bool { return strings.EqualFold(o.Name, name) }); i >= 0 {
		p.ID = list[i].ID
		list[i] = p
	} else {
		if len(list) >= maxPresets {
			return Preset{}, Invalid("delete a preset before saving another")
		}
		id := make([]byte, 8)
		if _, err := rand.Read(id); err != nil {
			return Preset{}, err
		}
		p.ID = hex.EncodeToString(id)
		list = append(list, p)
	}
	return p, s.save("presets", list)
}

// DeletePreset removes a saved preset.
func (s *Store) DeletePreset(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.saved()
	if err != nil {
		return err
	}
	return s.save("presets", slices.DeleteFunc(list, func(p Preset) bool { return p.ID == id }))
}
