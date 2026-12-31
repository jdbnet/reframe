package settings

import "testing"

func TestBuiltInPresetsAreValid(t *testing.T) {
	for _, p := range BuiltInPresets() {
		if err := p.Profile.Validate(); err != nil {
			t.Errorf("%s: %v", p.Name, err)
		}
	}
}

func TestOnlySaveSpaceKeepsASmallerOriginal(t *testing.T) {
	for _, p := range BuiltInPresets() {
		if got, want := p.Profile.Video.KeepOriginalIfLarger, p.ID == "space"; got != want {
			t.Errorf("%s: keeps the original = %v, want %v", p.Name, got, want)
		}
	}
}
