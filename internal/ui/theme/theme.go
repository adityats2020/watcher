package theme

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/charmbracelet/lipgloss"
)

// Palette defines a complete color scheme for the Watcher TUI and Butterfly-W (>_ ) logo.
type Palette struct {
	Name           string
	CanvasBg       lipgloss.AdaptiveColor
	SurfaceBg      lipgloss.AdaptiveColor
	ActiveRow      lipgloss.AdaptiveColor
	PrimaryFrame   lipgloss.AdaptiveColor // Outer Butterfly-W frame & active borders
	AccentEyes     lipgloss.AdaptiveColor // Inner '> _' eyes & interactive highlights
	MintActive     lipgloss.AdaptiveColor
	AmberPending   lipgloss.AdaptiveColor
	RoseDanger     lipgloss.AdaptiveColor
	SlateMuted     lipgloss.AdaptiveColor
	BorderInactive lipgloss.AdaptiveColor
}

// Themes holds the built-in curated palettes that re-color both the logo and the TUI.
var Themes = []Palette{
	{
		Name:           "Industrial Carbon",
		CanvasBg:       lipgloss.AdaptiveColor{Dark: "#161615", Light: "#F7F5F0"},
		SurfaceBg:      lipgloss.AdaptiveColor{Dark: "#1E1E1C", Light: "#FFFFFF"},
		ActiveRow:      lipgloss.AdaptiveColor{Dark: "#32363F", Light: "#DCE3EC"},
		PrimaryFrame:   lipgloss.AdaptiveColor{Dark: "#F4F0EA", Light: "#1E1E1C"}, // Warm Bone Titanium
		AccentEyes:     lipgloss.AdaptiveColor{Dark: "#FF5500", Light: "#D9460F"}, // Signal Vermilion
		MintActive:     lipgloss.AdaptiveColor{Dark: "#74B49B", Light: "#0D9488"},
		AmberPending:   lipgloss.AdaptiveColor{Dark: "#E09F3E", Light: "#D97706"},
		RoseDanger:     lipgloss.AdaptiveColor{Dark: "#EF4444", Light: "#DC2626"},
		SlateMuted:     lipgloss.AdaptiveColor{Dark: "#8C8881", Light: "#64748B"},
		BorderInactive: lipgloss.AdaptiveColor{Dark: "#333330", Light: "#CBD5E1"},
	},
	{
		Name:           "Amber Phosphor",
		CanvasBg:       lipgloss.AdaptiveColor{Dark: "#141210", Light: "#FAF8F5"},
		SurfaceBg:      lipgloss.AdaptiveColor{Dark: "#1C1916", Light: "#FFFFFF"},
		ActiveRow:      lipgloss.AdaptiveColor{Dark: "#383028", Light: "#E8E2D5"},
		PrimaryFrame:   lipgloss.AdaptiveColor{Dark: "#E09F3E", Light: "#B45309"}, // Burnt Ochre / Copper Gold
		AccentEyes:     lipgloss.AdaptiveColor{Dark: "#F7F4EB", Light: "#1C1916"}, // Raw Ivory
		MintActive:     lipgloss.AdaptiveColor{Dark: "#84A98C", Light: "#059669"},
		AmberPending:   lipgloss.AdaptiveColor{Dark: "#F59E0B", Light: "#D97706"},
		RoseDanger:     lipgloss.AdaptiveColor{Dark: "#EF4444", Light: "#DC2626"},
		SlateMuted:     lipgloss.AdaptiveColor{Dark: "#9A8F82", Light: "#78716C"},
		BorderInactive: lipgloss.AdaptiveColor{Dark: "#362F28", Light: "#D6D3D1"},
	},
	{
		Name:           "Mineral Sage",
		CanvasBg:       lipgloss.AdaptiveColor{Dark: "#121715", Light: "#F4F7F5"},
		SurfaceBg:      lipgloss.AdaptiveColor{Dark: "#18201D", Light: "#FFFFFF"},
		ActiveRow:      lipgloss.AdaptiveColor{Dark: "#2A3D36", Light: "#D5E6DD"},
		PrimaryFrame:   lipgloss.AdaptiveColor{Dark: "#68B088", Light: "#1F6F50"}, // Oxide Mineral Jade
		AccentEyes:     lipgloss.AdaptiveColor{Dark: "#D4E157", Light: "#4D7C0F"}, // Acid Chartreuse
		MintActive:     lipgloss.AdaptiveColor{Dark: "#34D399", Light: "#059669"},
		AmberPending:   lipgloss.AdaptiveColor{Dark: "#EAB308", Light: "#CA8A04"},
		RoseDanger:     lipgloss.AdaptiveColor{Dark: "#F87171", Light: "#DC2626"},
		SlateMuted:     lipgloss.AdaptiveColor{Dark: "#7A9187", Light: "#64748B"},
		BorderInactive: lipgloss.AdaptiveColor{Dark: "#2A3B34", Light: "#CBD5E1"},
	},
	{
		Name:           "Hyperion Night",
		CanvasBg:       lipgloss.AdaptiveColor{Dark: "#0B0E14", Light: "#F8FAFC"},
		SurfaceBg:      lipgloss.AdaptiveColor{Dark: "#151921", Light: "#FFFFFF"},
		ActiveRow:      lipgloss.AdaptiveColor{Dark: "#253047", Light: "#DBEAFE"},
		PrimaryFrame:   lipgloss.AdaptiveColor{Dark: "#8B5CF6", Light: "#6D28D9"}, // Electric Violet
		AccentEyes:     lipgloss.AdaptiveColor{Dark: "#06B6D4", Light: "#0284C7"}, // Neon Cyan
		MintActive:     lipgloss.AdaptiveColor{Dark: "#10B981", Light: "#059669"},
		AmberPending:   lipgloss.AdaptiveColor{Dark: "#F59E0B", Light: "#D97706"},
		RoseDanger:     lipgloss.AdaptiveColor{Dark: "#EF4444", Light: "#DC2626"},
		SlateMuted:     lipgloss.AdaptiveColor{Dark: "#64748B", Light: "#94A3B8"},
		BorderInactive: lipgloss.AdaptiveColor{Dark: "#262E3D", Light: "#CBD5E1"},
	},
}

// CurrentThemeIdx tracks the active palette index.
var (
	themeMu         sync.RWMutex
	CurrentThemeIdx = 0
)

// Active Theme Colors (dynamically updated by ApplyTheme)
var (
	CanvasBg       lipgloss.AdaptiveColor
	SurfaceBg      lipgloss.AdaptiveColor
	ActiveRow      lipgloss.AdaptiveColor
	PrimaryViolet  lipgloss.AdaptiveColor
	ElectricCyan   lipgloss.AdaptiveColor
	MintActive     lipgloss.AdaptiveColor
	AmberPending   lipgloss.AdaptiveColor
	RoseDanger     lipgloss.AdaptiveColor
	SlateMuted     lipgloss.AdaptiveColor
	BorderInactive lipgloss.AdaptiveColor
)

// UI Component Styles (dynamically updated by ApplyTheme)
var (
	TitleStyle          lipgloss.Style
	HeaderBarStyle      lipgloss.Style
	ActivePanelBorder   lipgloss.Style
	InactivePanelBorder lipgloss.Style
	SelectedRowStyle    lipgloss.Style
	UnselectedRowStyle  lipgloss.Style
	HotkeyStyle         lipgloss.Style
	CommandBarStyle     lipgloss.Style
	ActivePill          lipgloss.Style
	PausedPill          lipgloss.Style
	ArchivedPill        lipgloss.Style
	TagPill             lipgloss.Style
)

func init() {
	ApplyTheme(0)
}

// CurrentTheme returns the active Palette.
func CurrentTheme() Palette {
	themeMu.RLock()
	defer themeMu.RUnlock()
	return Themes[CurrentThemeIdx]
}

// ApplyTheme sets all package-level colors and Lipgloss styles to the specified theme index.
func ApplyTheme(idx int) Palette {
	themeMu.Lock()
	defer themeMu.Unlock()

	if idx < 0 || idx >= len(Themes) {
		idx = 0
	}
	CurrentThemeIdx = idx
	p := Themes[idx]

	CanvasBg = p.CanvasBg
	SurfaceBg = p.SurfaceBg
	ActiveRow = p.ActiveRow
	PrimaryViolet = p.PrimaryFrame
	ElectricCyan = p.AccentEyes
	MintActive = p.MintActive
	AmberPending = p.AmberPending
	RoseDanger = p.RoseDanger
	SlateMuted = p.SlateMuted
	BorderInactive = p.BorderInactive

	TitleStyle = lipgloss.NewStyle().
		Bold(true).
		Foreground(ElectricCyan)

	HeaderBarStyle = lipgloss.NewStyle().
		Bold(true).
		Background(SurfaceBg).
		Padding(0, 1)

	ActivePanelBorder = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(PrimaryViolet).
		Padding(0, 1)

	InactivePanelBorder = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(BorderInactive).
		Padding(0, 1)

	SelectedRowStyle = lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#FFFFFF")).
		Background(ActiveRow)

	UnselectedRowStyle = lipgloss.NewStyle().
		Foreground(lipgloss.AdaptiveColor{Dark: "#E2E8F0", Light: "#1E293B"})

	HotkeyStyle = lipgloss.NewStyle().
		Bold(true).
		Foreground(ElectricCyan)

	CommandBarStyle = lipgloss.NewStyle().
		Foreground(SlateMuted).
		Padding(0, 1)

	ActivePill = lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#FFFFFF")).
		Background(MintActive).
		Padding(0, 1)

	PausedPill = lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#000000")).
		Background(AmberPending).
		Padding(0, 1)

	ArchivedPill = lipgloss.NewStyle().
		Foreground(lipgloss.Color("#FFFFFF")).
		Background(SlateMuted).
		Padding(0, 1)

	TagPill = lipgloss.NewStyle().
		Foreground(ElectricCyan).
		Background(ActiveRow).
		Padding(0, 1)

	return p
}

// NextTheme cycles to the next theme palette and returns it.
func NextTheme() Palette {
	themeMu.RLock()
	next := (CurrentThemeIdx + 1) % len(Themes)
	themeMu.RUnlock()
	return ApplyTheme(next)
}

// SaveThemePreference persists the selected theme name in .watcher/theme.
func SaveThemePreference(rootDir string) {
	if rootDir == "" {
		return
	}
	p := filepath.Join(rootDir, ".watcher", "theme")
	_ = os.WriteFile(p, []byte(CurrentTheme().Name+"\n"), 0644)
}

// LoadThemePreference loads the persisted theme from .watcher/theme if present.
func LoadThemePreference(rootDir string) {
	if rootDir == "" {
		return
	}
	p := filepath.Join(rootDir, ".watcher", "theme")
	data, err := os.ReadFile(p)
	if err != nil {
		return
	}
	name := strings.TrimSpace(string(data))
	for i, t := range Themes {
		if strings.EqualFold(t.Name, name) {
			ApplyTheme(i)
			return
		}
	}
}

// RenderInlineLogo returns the 1-line Butterfly-W (>_ ) mark colored by the active theme.
func RenderInlineLogo() string {
	return RenderInlineLogoAnimated(true)
}

// RenderInlineLogoAnimated returns the 1-line Butterfly-W (>_ ) mark with a blinking '_' terminal eye.
func RenderInlineLogoAnimated(cursorOn bool) string {
	frame := lipgloss.NewStyle().Bold(true).Foreground(PrimaryViolet)
	eyeLeft := lipgloss.NewStyle().Bold(true).Foreground(ElectricCyan)
	eyeRight := eyeLeft
	if !cursorOn {
		eyeRight = lipgloss.NewStyle().Foreground(BorderInactive)
	}
	return frame.Render("╰") + eyeLeft.Render(">·") + eyeRight.Render("_") + frame.Render("╯") + " " + frame.Render("WATCHER")
}

// butterflyBitmap is the 24x12 sub-pixel matrix sampled directly from the Watcher Butterfly-W (>_ ) logo.
// '1' = Butterfly-W wing frame (PrimaryViolet), '2' = '>' left eye (ElectricCyan), '3' = '_' blinking right eye, '.' = background.
var butterflyBitmap = [12]string{
	"111..................111",
	".111111111....111111111.",
	"..11.....111111.....11..",
	"..11..2....11.......11..",
	"..11...2...11.......11..",
	"..11....2..11.......11..",
	"..11...2...11.3333..11..",
	"..11..2....11.......11..",
	"...11.....1111.....11...",
	"....11...11..11...11....",
	".....11111....11111.....",
	"......111......111......",
}

func pixelColor(ch byte, cursorOn bool, cFrame, cEye lipgloss.AdaptiveColor) lipgloss.AdaptiveColor {
	switch ch {
	case '2':
		return cEye
	case '3':
		if cursorOn {
			return cEye
		}
		return BorderInactive
	default:
		return cFrame
	}
}

func renderHalfBlockRow(topRow, botRow string, cursorOn bool, cFrame, cEye lipgloss.AdaptiveColor) string {
	var sb strings.Builder
	for i := 0; i < len(topRow) && i < len(botRow); i++ {
		t := topRow[i]
		b := botRow[i]
		switch {
		case t == '.' && b == '.':
			sb.WriteString(" ")
		case t == b:
			col := pixelColor(t, cursorOn, cFrame, cEye)
			sb.WriteString(lipgloss.NewStyle().Foreground(col).Render("█"))
		case t != '.' && b == '.':
			col := pixelColor(t, cursorOn, cFrame, cEye)
			sb.WriteString(lipgloss.NewStyle().Foreground(col).Render("▀"))
		case t == '.' && b != '.':
			col := pixelColor(b, cursorOn, cFrame, cEye)
			sb.WriteString(lipgloss.NewStyle().Foreground(col).Render("▄"))
		default:
			fg := pixelColor(t, cursorOn, cFrame, cEye)
			bg := pixelColor(b, cursorOn, cFrame, cEye)
			sb.WriteString(lipgloss.NewStyle().Foreground(fg).Background(bg).Render("▀"))
		}
	}
	return sb.String()
}

// RenderBannerLogo renders the full 6-line half-block Butterfly-W mask with '>' left eye and '_' right eye.
func RenderBannerLogo() string {
	return RenderBannerLogoAnimated(true, 6)
}

// RenderBannerLogoAnimated renders the half-block Butterfly-W logo with a blinking '_' cursor eye
// and supports smooth vertical accordion slide-up/slide-down (visibleRows = 0..6).
func RenderBannerLogoAnimated(cursorOn bool, visibleRows int) string {
	if visibleRows <= 0 {
		return ""
	}
	if visibleRows > 6 {
		visibleRows = 6
	}

	w := lipgloss.NewStyle().Bold(true).Foreground(PrimaryViolet)
	e := lipgloss.NewStyle().Bold(true).Foreground(ElectricCyan)
	muted := lipgloss.NewStyle().Foreground(SlateMuted)

	labels := [6]string{
		"",
		"  " + w.Render("WATCHER") + " " + e.Render("v1.0"),
		"  " + muted.Render("Parallel AI Thread"),
		"  " + muted.Render("Mission Control"),
		"  " + muted.Render(fmt.Sprintf("Theme: %s [t]", CurrentTheme().Name)),
		"",
	}

	var allLines [6]string
	for r := 0; r < 6; r++ {
		art := renderHalfBlockRow(butterflyBitmap[r*2], butterflyBitmap[r*2+1], cursorOn, PrimaryViolet, ElectricCyan)
		allLines[r] = art + labels[r]
	}

	// Slice from bottom during slide-up / slide-down accordion transition
	startRow := 6 - visibleRows
	return strings.Join(allLines[startRow:], "\n")
}
