package reports

import (
	"fmt"
	"unicode/utf8"

	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"
)

const (
	formatAmount       = `#,##0.00`
	formatSignedAmount = `+#,##0.00;-#,##0.00;0.00`
	formatPercent      = `0.0%`
	formatSignedPct    = `+0.0%;-0.0%;0.0%`

	fontFamily = "Calibri"

	colorInk    = "1F2937"
	colorMuted  = "6B7280"
	colorRule   = "D9DEE7"
	colorHeader = "E8EEF9"
	colorTotal  = "F4F6FA"
	colorGood   = "15803D"
	colorBad    = "B91C1C"
)

type xlsxStyles struct {
	Title, Section, Header, HeaderLeft, Label, LabelBold, Text, Muted int
	Amount, Money, Percent, Count, Decimal, Date                      int
	TotalAmount, TotalMoney, TotalBlank                               int
	GoodAmount, BadAmount, FlatAmount, GoodPercent, BadPercent        int
}

type xlsxStyleDef struct {
	id    *int
	style *excelize.Style
}

type xlsxCell struct {
	value any
	style int
}

// xlsxWriter keeps the first error, so a sheet is written in full and checked once.
type xlsxWriter struct {
	f      *excelize.File
	sheet  string
	styles xlsxStyles
	row    int
	err    error
}

func (w *xlsxWriter) check(err error) {
	if w.err == nil && err != nil {
		w.err = err
	}
}

func (w *xlsxWriter) put(cells ...xlsxCell) int {
	row := w.row
	for i, c := range cells {
		ref := cellRef(i+1, row)
		if c.value != nil {
			w.check(w.f.SetCellValue(w.sheet, ref, c.value))
		}
		w.check(w.f.SetCellStyle(w.sheet, ref, ref, c.style))
	}
	w.row++
	return row
}

func (w *xlsxWriter) header(leftCols int, labels ...string) int {
	cells := make([]xlsxCell, len(labels))
	for i, l := range labels {
		cells[i] = xlsxCell{l, w.styles.Header}
		if i < leftCols {
			cells[i].style = w.styles.HeaderLeft
		}
	}
	return w.put(cells...)
}

// finish runs last, because adding an autofilter resets the fit-to-page setting.
func (w *xlsxWriter) finish(widths ...float64) {
	for i, width := range widths {
		col := columnName(i + 1)
		w.check(w.f.SetColWidth(w.sheet, col, col, width))
	}

	hidden, fit := false, true
	paper, wide, tall, orientation := 9, 1, 0, "landscape"
	w.check(w.f.SetSheetView(w.sheet, 0, &excelize.ViewOptions{ShowGridLines: &hidden}))
	w.check(w.f.SetSheetProps(w.sheet, &excelize.SheetPropsOptions{FitToPage: &fit}))
	w.check(w.f.SetPageLayout(w.sheet, &excelize.PageLayoutOptions{
		Size: &paper, Orientation: &orientation, FitToWidth: &wide, FitToHeight: &tall,
	}))
}

func (w *xlsxWriter) freeze(cols, rows int) {
	pane := "bottomRight"
	if cols == 0 {
		pane = "bottomLeft"
	}
	w.check(w.f.SetPanes(w.sheet, &excelize.Panes{
		Freeze: true, XSplit: cols, YSplit: rows,
		TopLeftCell: cellRef(cols+1, rows+1), ActivePane: pane,
	}))
}

func (w *xlsxWriter) change(diff decimal.Decimal, lowerIsBetter bool) xlsxCell {
	return xlsxCell{amount(diff), pickChangeStyle(diff, lowerIsBetter, w.styles.GoodAmount, w.styles.BadAmount, w.styles.FlatAmount)}
}

func (w *xlsxWriter) changePercent(diff, prev decimal.Decimal, lowerIsBetter bool) xlsxCell {
	if prev.IsZero() {
		return w.dash()
	}
	return xlsxCell{
		diff.Div(prev.Abs()).InexactFloat64(),
		pickChangeStyle(diff, lowerIsBetter, w.styles.GoodPercent, w.styles.BadPercent, w.styles.Percent),
	}
}

func (w *xlsxWriter) dash() xlsxCell { return xlsxCell{"-", w.styles.Muted} }

func pickChangeStyle(diff decimal.Decimal, lowerIsBetter bool, good, bad, flat int) int {
	if diff.IsZero() {
		return flat
	}
	if diff.IsNegative() == lowerIsBetter {
		return good
	}
	return bad
}

func newXLSXStyles(f *excelize.File, currency string) (xlsxStyles, error) {
	money := formatAmount
	if currency != "" {
		money = fmt.Sprintf(`%s "%s"`, formatAmount, currency)
	}

	rule := []excelize.Border{{Type: "bottom", Color: colorRule, Style: 1}}
	totalRule := []excelize.Border{{Type: "top", Color: colorMuted, Style: 1}, {Type: "bottom", Color: colorRule, Style: 1}}

	style := func(format, align, color string, bold bool, fill string) *excelize.Style {
		s := &excelize.Style{
			Font:      &excelize.Font{Family: fontFamily, Bold: bold, Size: 11, Color: color},
			Border:    rule,
			Alignment: &excelize.Alignment{Horizontal: align, Vertical: "center"},
		}
		if format != "" {
			s.CustomNumFmt = &format
		}
		if fill != "" {
			s.Fill = excelize.Fill{Type: "pattern", Color: []string{fill}, Pattern: 1}
		}
		return s
	}
	total := func(format, align string) *excelize.Style {
		s := style(format, align, colorInk, true, colorTotal)
		s.Border = totalRule
		return s
	}
	text := style("", "left", colorInk, false, "")
	text.Alignment.WrapText = true
	text.Alignment.Vertical = "top"

	var s xlsxStyles
	for _, def := range []xlsxStyleDef{
		{&s.Title, &excelize.Style{Font: &excelize.Font{Family: fontFamily, Bold: true, Size: 16, Color: colorInk}}},
		{&s.Section, &excelize.Style{Font: &excelize.Font{Family: fontFamily, Bold: true, Size: 13, Color: colorInk}}},
		{&s.Header, style("", "right", colorInk, true, colorHeader)},
		{&s.HeaderLeft, style("", "left", colorInk, true, colorHeader)},
		{&s.Label, style("", "left", colorInk, false, "")},
		{&s.LabelBold, total("", "left")},
		{&s.Text, text},
		{&s.Muted, style("", "right", colorMuted, false, "")},
		{&s.Amount, style(formatAmount, "right", colorInk, false, "")},
		{&s.Money, style(money, "right", colorInk, false, "")},
		{&s.Percent, style(formatPercent, "right", colorInk, false, "")},
		{&s.Count, style("#,##0", "right", colorInk, false, "")},
		{&s.Decimal, style("#,##0.0", "right", colorInk, false, "")},
		{&s.Date, style("yyyy-mm-dd", "left", colorInk, false, "")},
		{&s.TotalAmount, total(formatAmount, "right")},
		{&s.TotalMoney, total(money, "right")},
		{&s.TotalBlank, total("", "right")},
		{&s.GoodAmount, style(formatSignedAmount, "right", colorGood, false, "")},
		{&s.BadAmount, style(formatSignedAmount, "right", colorBad, false, "")},
		{&s.FlatAmount, style(formatSignedAmount, "right", colorInk, false, "")},
		{&s.GoodPercent, style(formatSignedPct, "right", colorGood, false, "")},
		{&s.BadPercent, style(formatSignedPct, "right", colorBad, false, "")},
	} {
		id, err := f.NewStyle(def.style)
		if err != nil {
			return s, err
		}
		*def.id = id
	}
	return s, nil
}

func amount(d decimal.Decimal) float64 { return d.Round(2).InexactFloat64() }

func columnName(col int) string {
	name, _ := excelize.ColumnNumberToName(col)
	return name
}

func cellRef(col, row int) string {
	return fmt.Sprintf("%s%d", columnName(col), row)
}

// Excel does not fit row heights to merged cells, so the height comes from the text length.
func wrappedRowHeight(text string) float64 {
	const charsPerLine, lineHeight = 95, 15
	return float64(lineHeight * (1 + utf8.RuneCountInString(text)/charsPerLine))
}
