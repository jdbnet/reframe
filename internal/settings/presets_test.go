package settings

import "testing"

func TestBuiltInPresetsAreValid(t *testing.T) {
	for _, p := range BuiltInPresets() {
		if err := p.Profile.Validate(); err != nil {
			t.Errorf("%s: %v", p.Name, err)
		}
	}
}
