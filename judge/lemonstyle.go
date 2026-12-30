package main

import (
	"math"
	"strconv"
	"strings"
)

// This file holds the small parts of the Lemon GUI that the leaderboard of
// the server needs: the texts and the colors that Lemon shows for a result,
// the texts of the compile states, the color theme of the ranking and the
// escaping of the text.
//
// vendor/LemonLime/src/base/settings.cpp and
// vendor/LemonLime/src/component/exportutil/exportutil.cpp are the
// references.

// resultStyle is the text and the colors that Lemon shows for a result. It
// is the table of Settings::setTextAndColor().
type resultStyle struct {
	Text      string
	ForeColor string
	BackColor string
}

var resultStyles = map[ResultState]resultStyle{
	CorrectAnswer:                 {"Correct Answer", "rgb(0, 0, 0)", "rgb(192, 255, 192)"},
	WrongAnswer:                   {"Wrong Answer", "rgb(0, 0, 0)", "rgb(255, 192, 192)"},
	PartlyCorrect:                 {"Partly Correct", "rgb(0, 0, 0)", "rgb(192, 255, 255)"},
	PresentationError:             {"Presentation Error", "rgb(0, 0, 0)", "rgb(255, 216, 192)"},
	TimeLimitExceeded:             {"Time Limit Exceeded", "rgb(0, 0, 0)", "rgb(255, 255, 192)"},
	MemoryLimitExceeded:           {"Memory Limit Exceeded", "rgb(0, 0, 0)", "rgb(192, 192, 255)"},
	OutputLimitExceeded:           {"Output Limit Exceeded", "rgb(0, 0, 0)", "rgb(216, 192, 255)"},
	CannotStartProgram:            {"Cannot Start Program", "rgb(255, 64, 64)", "rgb(192, 192, 192)"},
	FileError:                     {"File Error", "rgb(255, 255, 64)", "rgb(192, 192, 192)"},
	RunTimeError:                  {"Run Time Error", "rgb(0, 0, 0)", "rgb(255, 192, 255)"},
	InvalidSpecialJudge:           {"Invalid Special Judge", "rgb(255, 255, 255)", "rgb(128, 0, 0)"},
	SpecialJudgeTimeLimitExceeded: {"Special Judge Time Limit Exceeded", "rgb(255, 255, 255)", "rgb(128, 128, 0)"},
	SpecialJudgeRunTimeError:      {"Special Judge Run Time Error", "rgb(255, 255, 255)", "rgb(128, 0, 128)"},
	Skipped:                       {"Skipped", "rgb(192, 192, 192)", "rgb(255, 255, 255)"},
	InteractorError:               {"Interactor Error", "rgb(255, 255, 255)", "rgb(0, 0, 128)"},
}

// Style returns the text and the colors of a result, the same way
// Settings::setTextAndColor() does. An unknown result has no text and the
// default colors.
func (s ResultState) Style() resultStyle {
	if style, ok := resultStyles[s]; ok {
		return style
	}
	return resultStyle{Text: "", ForeColor: "rgb(0, 0, 0)", BackColor: "rgb(255, 255, 255)"}
}

// DisplayName returns the text that Lemon shows for the result.
func (s ResultState) DisplayName() string {
	return s.Style().Text
}

// compileStateTexts are the texts that the exported results show for a task
// that could not be compiled.
var compileStateTexts = map[CompileState]string{
	NoValidGraderFile:        "Main grader (grader.*) cannot be found",
	NoValidSourceFile:        "Cannot find valid source file",
	CompileTimeLimitExceeded: "Compile time limit exceeded",
	InvalidCompiler:          "Cannot run given compiler",
	CompileError:             "Compile error",
}

// DisplayText returns the text that Lemon shows for the compile state.
func (s CompileState) DisplayText() string {
	if text, ok := compileStateTexts[s]; ok {
		return text
	}
	return ""
}

// hslColor is one color of the Lemon color theme. The hue is in degrees and
// the saturation and the lightness are in percent, the same way Lemon
// stores them and writes them into the HTML.
type hslColor struct {
	Hue        float64
	Saturation float64
	Lightness  float64
}

// themeTweak is one of the two triples that the color theme uses to bend
// the color of the total score. The first one shifts the color and the
// second one stretches it.
type themeTweak struct {
	Hue        float64
	Saturation float64
	Lightness  float64
}

// lemonTheme is the default color theme of Lemon, the one that is called
// "ranking.ioi2021.sg". The colors of the theme are the ones of
// ColorTheme::setColor().
var lemonTheme = struct {
	Max        hslColor
	Min        hslColor
	NoFile     hslColor
	CompileErr hslColor
	GrandComp  themeTweak
	GrandRate  themeTweak
}{
	Max:        hslColor{120, 28.9, 64.7},
	Min:        hslColor{120, 28.9, 100.0},
	NoFile:     hslColor{0, 0, 75.0},
	CompileErr: hslColor{320, 60.0, 75.0},
	GrandComp:  themeTweak{0.00, 1.10, 0.00},
	GrandRate:  themeTweak{1, 1, 64.7 / 55.0},
}

// makePer is the interpolation of the Lemon color theme, the same way
// makePer() of settings.cpp does.
func makePer(ratio, low, high, bound, distanceRate, resultComp float64) float64 {
	distance := distanceRate * (high - low) / bound / 110.0
	result := (resultComp+low)/bound + 100.0*ratio*distance
	if ratio > 0 {
		result += distance * 5
	}
	if ratio >= 1-1e-12 {
		result += distance * 5
	}
	for result < -1e-12 {
		result += 1
	}
	for result > 1+1e-12 {
		result -= 1
	}
	if result < 0 {
		result = 0
	}
	if result > 1 {
		result = 1
	}
	return result
}

// colorPer returns the color of the score of one task, the same way
// ColorTheme::getColorPer() does.
func colorPer(ratio float64) hslColor {
	if math.IsNaN(ratio) || math.IsInf(ratio, 0) {
		ratio = 0
	}
	return hslColor{
		Hue:        makePer(ratio, lemonTheme.Min.Hue, lemonTheme.Max.Hue, 360, 1, 0) * 360,
		Saturation: makePer(ratio, lemonTheme.Min.Saturation, lemonTheme.Max.Saturation, 100, 1, 0) * 100,
		Lightness:  makePer(ratio, lemonTheme.Min.Lightness, lemonTheme.Max.Lightness, 100, 1, 0) * 100,
	}
}

// colorGrand returns the color of the total score, the same way
// ColorTheme::getColorGrand() does.
func colorGrand(ratio float64) hslColor {
	if math.IsNaN(ratio) || math.IsInf(ratio, 0) {
		ratio = 0
	}
	return hslColor{
		Hue: makePer(ratio, lemonTheme.Min.Hue, lemonTheme.Max.Hue, 360,
			lemonTheme.GrandRate.Hue, lemonTheme.GrandComp.Hue) * 360,
		Saturation: makePer(ratio, lemonTheme.Min.Saturation, lemonTheme.Max.Saturation, 100,
			lemonTheme.GrandRate.Saturation, lemonTheme.GrandComp.Saturation) * 100,
		Lightness: makePer(ratio, lemonTheme.Min.Lightness, lemonTheme.Max.Lightness, 100,
			lemonTheme.GrandRate.Lightness, lemonTheme.GrandComp.Lightness) * 100,
	}
}

// String returns the color the way Lemon writes it into the HTML.
func (c hslColor) String() string {
	return qtNumber(c.Hue) + "," + qtNumber(c.Saturation) + "%," + qtNumber(c.Lightness) + "%"
}

// Darker returns the color with a lower lightness. Lemon uses it for the
// border of the cell of the total score.
func (c hslColor) Darker(delta float64) string {
	lightness := c.Lightness - delta
	if lightness < 0 {
		lightness = 0
	}
	return qtNumber(c.Hue) + "," + qtNumber(c.Saturation) + "%," + qtNumber(lightness) + "%"
}

// qtNumber formats a number the way QString::arg(double) does.
func qtNumber(value float64) string {
	return strconv.FormatFloat(value, 'g', 6, 64)
}

// escapeHTML escapes a text the way QString::toHtmlEscaped() does.
func escapeHTML(text string) string {
	replacer := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&#39;",
	)
	return replacer.Replace(text)
}
