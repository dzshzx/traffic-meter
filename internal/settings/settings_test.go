package settings

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/dzshzx/traffic-meter/internal/history"
	"github.com/dzshzx/traffic-meter/internal/strip"
)

func TestLoadAndSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "settings.json")
	if got := Load(path); !reflect.DeepEqual(got, Default()) {
		t.Fatalf("missing file: %+v", got)
	}
	s := Default()
	s.Toggle(strip.CPUTemp)
	s.Toggle(strip.Today)
	s.Connection = "Intel(R) Wi-Fi 6 AX201 160MHz"
	s.Period = history.ByMonth
	s.SkippedVersion = "0.2.0"
	if err := Save(path, s); err != nil {
		t.Fatal(err)
	}
	got := Load(path)
	if !reflect.DeepEqual(got, s) {
		t.Fatalf("got %+v\nwant %+v", got, s)
	}
	if got.Shows(strip.CPUTemp) || !got.Shows(strip.Today) || !got.Shows(strip.Up) {
		t.Fatalf("items %v", got.Items)
	}
}

func TestLoadDropsWhatItDoesNotKnow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	data := `{"items":["up","fan_speed","memory"],"history_period":9,"week_starts_sunday":false}`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	got := Load(path)
	if !reflect.DeepEqual(got.Items, []strip.Item{strip.Up, strip.Memory}) || got.Period != history.ByYear || got.WeekStartsSunday {
		t.Fatalf("got %+v", got)
	}
	if err := os.WriteFile(path, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := Load(path); !reflect.DeepEqual(got, Default()) {
		t.Fatalf("broken file: %+v", got)
	}
}

func TestToggleLeavesCopiesAlone(t *testing.T) {
	s := Default()
	before := slices.Clone(s.Items)
	c := s
	c.Toggle(strip.Up)
	c.Toggle(strip.Today)
	if !slices.Equal(s.Items, before) || c.Shows(strip.Up) || !c.Shows(strip.Today) {
		t.Fatalf("original %v, copy %v", s.Items, c.Items)
	}
}
