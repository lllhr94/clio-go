// Package theme holds the Taotu design tokens and their MyGo bindings.
package theme

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/syntax"
)

const (
	WindowWidth, WindowHeight       = 1280, 800
	WindowMinWidth, WindowMinHeight = 720, 480
	SidebarWidth                    = 292
	ReadingWidth                    = 680
	BubbleWidth                     = 75 // percent of the reading column

	ControlFloat  float32 = 46
	ControlInline float32 = 36
	ControlChip   float32 = 28

	SpaceBaseline float32 = 4
	SpaceTight    float32 = 8
	SpaceBlock    float32 = 12
	SpaceCard     float32 = 16
	SpaceTurn     float32 = 24
	SpaceGroup    float32 = 28

	RadiusInner    float32 = 14
	RadiusBubble   float32 = 20
	RadiusCard     float32 = 24
	RadiusComposer float32 = 28
	RadiusPill     float32 = 9999

	HairlineWidth float32 = 0.5
	FocusWidth    float32 = 2
	FocusOffset   float32 = 2

	ComposerMinLines = 1
	ComposerMaxLines = 8
	FillWeight       = 1
	NoMinimum        = 0

	revealCatchUp = 240 * time.Millisecond
	revealFade    = 260 * time.Millisecond
)

const (
	fontUI       = "Microsoft YaHei UI"
	fontProse    = "Source Serif 4"
	fontFallback = "SimSun"
	fontCode     = "Maple Mono"
	fontBrand    = "EB Garamond"

	proseSize, proseLine = 15.5, 1.65
	codeSize, codeLine   = 12.5, 1.50
)

func pair(light, dark string) s.Color { return s.LightDark(s.Hex(light), s.Hex(dark)) }

var (
	Canvas        = pair("#F9F7F1", "#1F1D1A")
	Elevated      = pair("#FFFEFB", "#2A2723")
	Sunk          = pair("#F1EEE5", "#292621")
	Bubble        = pair("#F1EEE5", "#2F2C27")
	ApprovalFoot  = pair("#F5F2EA", "#23201D")
	Secondary     = pair("#FFFEFB", "#322E29")
	Pressed       = pair("#E8E4D8", "#322E29")
	Hairline      = pair("#E4DFD4", "#36322C")
	StrongBorder  = pair("#D0C9BC", "#4A443C")
	Prose         = pair("#1C1A17", "#F2EDE4")
	Text          = pair("#24211D", "#E3DDD2")
	TextSecondary = pair("#57524B", "#B5ADA1")
	Muted         = pair("#676158", "#9D9589")
	AccentText    = pair("#B44A22", "#F69A6A")
	PrimaryBG     = pair("#1C1A17", "#EFEAE0")
	PrimaryFG     = pair("#FCFBF7", "#1C1A17")
	StopBG        = pair("#EFECE3", "#35312B")
	StopBorder    = pair("#D0C9BC", "#504A41")
	StopFG        = pair("#1C1A17", "#F2EDE4")
	DisabledBG    = pair("#E8E4D8", "#322E29")
	DisabledFG    = Muted
	Focus         = Prose
	codeBG        = pair("#F1EEE5", "#171513")
	codeHead      = pair("#E8E4D8", "#211E1B")
	codeKey       = pair("#5A544C", "#AEA69A")
)

type typography struct {
	size, line float32
	weight     s.Weight
}

func (t typography) style() s.Attr {
	return s.Of(s.FontSize(t.size), s.LineHeight(t.line), s.FontWeight(t.weight))
}

var (
	BrandStyle   = s.Of(s.Font(fontBrand), s.Italic(true), typography{30, 1.05, s.Medium}.style(), s.TextColor(Prose))
	PageTitle    = s.Of(typography{17, 1, s.Semibold}.style(), s.TextColor(Prose))
	SidebarTitle = typography{16, 1.35, s.Regular}.style()
	Input        = typography{17, 1.35, s.Regular}.style()
	Title        = s.Of(typography{16, 1.35, s.Medium}.style(), s.TextColor(Prose))
	Body         = s.Of(typography{16, 1.45, s.Regular}.style(), s.TextColor(Text))
	Byline       = s.Of(typography{14, 1.20, s.Medium}.style(), s.TextColor(Prose))
	Button       = typography{14, 1.20, s.Medium}.style()
	MainButton   = typography{14, 1.20, s.Semibold}.style()
	Meta         = s.Of(typography{14, 1.35, s.Regular}.style(), s.TextColor(TextSecondary))
	Note         = s.Of(typography{13, 1.35, s.Regular}.style(), s.TextColor(Muted))
)

func Welcome(proseFont string) s.Attr {
	return s.Of(s.Font(proseFont), typography{23, 1.35, s.Regular}.style(), s.TextColor(Prose))
}

func ProseFont() string {
	for _, family := range ui.FontFamilies() {
		if family.Name == fontProse {
			return fontProse
		}
	}
	return fontFallback
}

func Apply(c *ui.Context) {
	light, dark := ui.LightTheme(), ui.DarkTheme()
	for _, t := range []*ui.Theme{light, dark} {
		t.Background, t.Surface, t.Text = Canvas, Elevated, Text
		t.TextMuted, t.SurfaceHover, t.SurfacePressed = Muted, Sunk, Pressed
		t.Border, t.BorderStrong = Hairline, StrongBorder
		t.Accent, t.AccentText, t.AccentHover, t.AccentPressed = PrimaryBG, PrimaryFG, PrimaryBG, PrimaryBG
		t.Focus, t.FocusRingWidth, t.FocusRingOffset = Focus, FocusWidth, FocusOffset
		t.Font, t.FontSize, t.Radius, t.Spacing = fontUI, 16, RadiusInner, SpaceBaseline
		t.Selection, t.Scrollbar = Sunk, StrongBorder
		t.DisableAutoDimming = true
	}
	c.SetThemes(light, dark)
}

func Markdown(proseFont string) *markdown.Options {
	code := &markdown.CodeColors{Text: Text}
	code.Tokens[syntax.TokenProperty].Color = codeKey
	code.Tokens[syntax.TokenNumber].Color = AccentText
	code.Tokens[syntax.TokenComment].Color = Muted
	return &markdown.Options{
		PreserveLineBreaks: true,
		Theme: &markdown.Theme{
			Font: proseFont, FontSize: proseSize, LineHeight: proseLine,
			Text: Prose, Muted: TextSecondary, Link: AccentText,
			CodeFont: fontCode, CodeSize: codeSize / proseSize, CodeLineHeight: codeLine,
			CodeBackground: codeBG, CodeBlockBackground: codeBG, CodeBlockBorder: Hairline,
			CodeBlockRadius: RadiusInner, BlockSpacing: SpaceBlock / proseSize,
			Rule: Hairline, QuoteBar: StrongBorder, QuoteText: TextSecondary,
			TableBorder: Hairline, TableHeader: codeHead,
			CodeColors: code, Alerts: [5]markdown.Color{TextSecondary, TextSecondary, TextSecondary, TextSecondary, TextSecondary},
			Headings: [6]markdown.HeadingStyle{
				{Size: 21 / proseSize, Weight: s.Bold}, {Size: 18.5 / proseSize, Weight: s.Bold},
				{Size: 16.5 / proseSize, Weight: s.Bold},
			},
		},
		Reveal: &markdown.Reveal{Unit: markdown.ByWord, CatchUp: revealCatchUp, Fade: revealFade},
	}
}
