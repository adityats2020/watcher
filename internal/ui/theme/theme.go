package theme

import (
	"github.com/charmbracelet/lipgloss"
)

// Hyperion Dark Theme Colors using AdaptiveColor for Dark/Light support
var (
	CanvasBg       = lipgloss.AdaptiveColor{Dark: "#0B0E14", Light: "#F8FAFC"}
	SurfaceBg      = lipgloss.AdaptiveColor{Dark: "#151921", Light: "#FFFFFF"}
	ActiveRow      = lipgloss.AdaptiveColor{Dark: "#1E232F", Light: "#E2E8F0"}
	PrimaryViolet  = lipgloss.AdaptiveColor{Dark: "#7C3AED", Light: "#6D28D9"}
	ElectricCyan   = lipgloss.AdaptiveColor{Dark: "#06B6D4", Light: "#0284C7"}
	MintActive     = lipgloss.AdaptiveColor{Dark: "#10B981", Light: "#059669"}
	AmberPending   = lipgloss.AdaptiveColor{Dark: "#F59E0B", Light: "#D97706"}
	RoseDanger     = lipgloss.AdaptiveColor{Dark: "#EF4444", Light: "#DC2626"}
	SlateMuted     = lipgloss.AdaptiveColor{Dark: "#64748B", Light: "#94A3B8"}
	BorderInactive = lipgloss.AdaptiveColor{Dark: "#262E3D", Light: "#CBD5E1"}
)

// UI Component Styles
var (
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
)
