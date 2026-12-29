package queue

import (
	"strings"
	"testing"

	"github.com/jdbnet/reframe/internal/notify"
)

func TestSummarise(t *testing.T) {
	one := notify.Event{Kind: notify.KindSuccess, FilePath: "a.mkv", SizeSaved: 10}
	if got := summarise([]notify.Event{one}); got.Headline != "" || got.FilePath != "a.mkv" {
		t.Errorf("a single result should be sent as it is: %+v", got)
	}
	got := summarise([]notify.Event{one, {Kind: notify.KindSkip}, {Kind: notify.KindFailed, FilePath: "/x/b.mp4", Detail: "broken"}})
	if got.Kind != notify.KindFailed || got.Title() != "Finished 3 files" {
		t.Errorf("kind %q, title %q", got.Kind, got.Title())
	}
	for _, want := range []string{"1 converted, saved 10 B", "1 skipped", "1 failed", "b.mp4: broken"} {
		if !strings.Contains(got.Message(), want) {
			t.Errorf("message %q is missing %q", got.Message(), want)
		}
	}
}
