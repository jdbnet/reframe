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
	ID      string         `json:"id"`
	Name    string         `json:"name"`
	BuiltIn bool           `json:"builtIn"`
	Profile model.Sections `json:"profile"`
}

// maxPresets keeps the saved list inside one settings value on MariaDB.
const maxPresets = 40

func videoPreset(codec, resolution, crf, speed, container, audio string) model.Sections {
	return model.Sections{Video: model.VideoSection{
		Enabled: true, VideoCodec: codec, Resolution: resolution, CRF: crf, Preset: speed, AudioCodec: audio,
		Container: container, KeepExtraStreams: true, SkipMatching: true,
	}}
}

// BuiltInPresets ship with Reframe and cannot be changed.
func BuiltInPresets() []Preset {
	list := []Preset{
		{ID: "archive", Name: "Video: archive (H.265, high quality)", Profile: videoPreset("libx265", "", "20", "slow", "mkv", "copy")},
		{ID: "web", Name: "Video: web (H.264 MP4, 1080p)", Profile: videoPreset("libx264", "1080p", "21", "medium", "mp4", "aac")},
		{ID: "phone", Name: "Video: phone (H.265 MP4, 720p)", Profile: videoPreset("libx265", "720p", "24", "medium", "mp4", "aac")},
		{ID: "small", Name: "Video: smallest (AV1)", Profile: videoPreset("libsvtav1", "", "35", "6", "mkv", "copy")},
		{ID: "web-images", Name: "Images: web (WebP, up to 1920px)", Profile: model.Sections{Image: model.ImageSection{
			Enabled: true, Format: "webp", Width: 1920, Height: 1920, FitMode: "fit", PreserveAspect: true, Quality: 82, RemoveLocation: true,
		}}},
		{ID: "music", Name: "Audio: phone music (AAC 192k)", Profile: model.Sections{Audio: model.AudioSection{
			Enabled: true, Codec: "aac", Container: "m4a", Bitrate: "192k", SkipMatching: true,
		}}},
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
