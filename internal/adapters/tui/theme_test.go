package tui

import (
	"testing"

	"github.com/joaooliveiratech/monostack/internal/domain"
)

func TestCycleThemeVisitsEverySupportedTheme(t *testing.T) {
	model := Model{config: &domain.AWSConfig{Theme: string(ThemeDark)}}

	for _, want := range []Theme{ThemeDracula, ThemeNord, ThemeGruvbox, ThemeMonokai, ThemeOneDark, ThemeEmber, ThemeLight, ThemeDark} {
		if got := model.cycleTheme(); got != want {
			t.Fatalf("cycleTheme() = %q, want %q", got, want)
		}
		if got := Theme(model.config.Theme); got != want {
			t.Fatalf("stored theme = %q, want %q", got, want)
		}
	}
}

func TestThemeNormalizesUnknownConfigValues(t *testing.T) {
	model := Model{config: &domain.AWSConfig{Theme: "unknown"}}

	if got := model.currentTheme(); got != ThemeDark {
		t.Fatalf("currentTheme() = %q, want %q", got, ThemeDark)
	}

	model.ApplyTheme(Theme("unsupported"))
	if got := Theme(model.config.Theme); got != ThemeDark {
		t.Fatalf("ApplyTheme() stored %q, want %q", got, ThemeDark)
	}
}

func TestThemePalettesHaveDistinctSurfaces(t *testing.T) {
	seen := map[string]Theme{}
	for _, theme := range availableThemes() {
		palette := NewTheme(theme)
		if palette.Bg == "" || palette.Surface == "" || palette.Raised == "" || palette.Fg == "" {
			t.Fatalf("%q has an incomplete palette: %#v", theme, palette)
		}
		if prior, exists := seen[palette.Bg]; exists {
			t.Fatalf("%q and %q share background %q", prior, theme, palette.Bg)
		}
		seen[palette.Bg] = theme
	}
}
