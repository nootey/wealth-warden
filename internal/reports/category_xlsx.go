package reports

import (
	"bytes"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"wealth-warden/internal/models"
	"wealth-warden/pkg/utils"

	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"
)

const (
	sheetSummary      = "Summary"
	sheetAllTime      = "All Time"
	sheetTransactions = "Transactions"

	definedReportName = "ReportName"
	definedReportNote = "ReportDescription"

	chartPrimary   = "257DE0"
	chartSecondary = "F47230"
	chartEffective = "00B894"
)

var monthAbbr = [...]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}

type CategoryReportInput struct {
	Name          string
	Scope         string
	GeneratedAt   time.Time
	Params        models.CategoryReportParams
	CategoryNames map[int64]string
	Rows          []models.CategoryReportDataRow
	Transactions  []models.CategoryReportTxn
}

type categoryWorkbook struct {
	f             *excelize.File
	styles        xlsxStyles
	in            CategoryReportInput
	years         []int
	hasSecondary  bool
	lowerIsBetter bool
}

type catKey struct{ name, classification string }

type categorySeries struct {
	key      catKey
	class    string
	byPeriod map[int]decimal.Decimal
	txnCount int
}

type periodSheet struct {
	name           string
	title          string
	unit           string
	changeLabel    string
	periods        []int
	labels         []string
	rows           []models.CategoryReportDataRow
	periodOf       func(models.CategoryReportDataRow) int
	calendarMonths int
	// averageAll divides a category by every period, not only by those with data.
	averageAll bool
}

type chartSource struct {
	sheet                             string
	title                             string
	header, primary, secondary, total int
	periods                           int
}

func BuildCategoryXLSX(in CategoryReportInput) (data []byte, err error) {
	f := excelize.NewFile()
	defer func() {
		if cerr := f.Close(); cerr != nil && err == nil {
			data, err = nil, cerr
		}
	}()

	wb := &categoryWorkbook{f: f, in: in, lowerIsBetter: true}
	byYear := make(map[int][]models.CategoryReportDataRow)
	for _, r := range in.Rows {
		byYear[r.Year] = append(byYear[r.Year], r)
		if r.Classification != "inflow" {
			wb.hasSecondary = true
		}
		if r.Classification != "inflow" || r.CategoryClassification != "expense" {
			wb.lowerIsBetter = false
		}
	}
	for y := range byYear {
		wb.years = append(wb.years, y)
	}
	sort.Ints(wb.years)

	if wb.styles, err = newXLSXStyles(f, singleCurrency(in.Transactions)); err != nil {
		return nil, err
	}
	if err = f.SetSheetName("Sheet1", sheetSummary); err != nil {
		return nil, err
	}

	var charts []chartSource
	if len(wb.years) > 1 {
		chart, err := wb.writePeriodSheet(wb.allTimeSheet())
		if err != nil {
			return nil, err
		}
		charts = append(charts, chart)
	}
	for _, year := range wb.years {
		chart, err := wb.writePeriodSheet(yearSheet(year, byYear[year]))
		if err != nil {
			return nil, err
		}
		charts = append(charts, chart)
	}
	if err = wb.writeTransactionsSheet(); err != nil {
		return nil, err
	}
	if err = wb.writeSummarySheet(byYear, charts[0]); err != nil {
		return nil, err
	}

	return workbookBytes(f)
}

// StampCategoryXLSX writes the current name and description into a finished report,
// because both can change after the file is built. Files without the names are left as they are.
func StampCategoryXLSX(data []byte, name, description string) (out []byte, err error) {
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer func() {
		if cerr := f.Close(); cerr != nil && err == nil {
			out, err = nil, cerr
		}
	}()

	values := map[string]string{definedReportName: name, definedReportNote: orNone(description)}
	stamped := false
	for _, dn := range f.GetDefinedName() {
		value, ok := values[dn.Name]
		if !ok {
			continue
		}
		_, ref, _ := strings.Cut(strings.ReplaceAll(dn.RefersTo, "$", ""), "!")
		if err := f.SetCellValue(sheetSummary, ref, value); err != nil {
			return nil, err
		}
		if dn.Name == definedReportNote {
			_, row, err := excelize.CellNameToCoordinates(ref)
			if err != nil {
				return nil, err
			}
			if err := f.SetRowHeight(sheetSummary, row, wrappedRowHeight(value)); err != nil {
				return nil, err
			}
		}
		stamped = true
	}
	if !stamped {
		return data, nil
	}
	return workbookBytes(f)
}

func yearSheet(year int, rows []models.CategoryReportDataRow) periodSheet {
	calendarMonths := utils.CalendarMonths(year)
	last := calendarMonths
	for _, r := range rows {
		last = max(last, r.Month)
	}

	months := make([]int, last)
	for i := range months {
		months[i] = i + 1
	}
	return periodSheet{
		name: strconv.Itoa(year), title: fmt.Sprintf("Category Breakdown - %d", year),
		unit: "Month", changeLabel: "MoM",
		periods: months, labels: monthAbbr[:last], rows: rows,
		periodOf:       func(r models.CategoryReportDataRow) int { return r.Month },
		calendarMonths: calendarMonths,
	}
}

func (wb *categoryWorkbook) allTimeSheet() periodSheet {
	calendarMonths := 0
	for _, y := range wb.years {
		calendarMonths += utils.CalendarMonths(y)
	}
	return periodSheet{
		name: sheetAllTime, title: "All-Time Category Comparison",
		unit: "Year", changeLabel: "YoY",
		periods: wb.years, labels: utils.YearStrings(wb.years), rows: wb.in.Rows,
		periodOf:       func(r models.CategoryReportDataRow) int { return r.Year },
		calendarMonths: calendarMonths,
		averageAll:     true,
	}
}

func (wb *categoryWorkbook) newSheet(name string) (*xlsxWriter, error) {
	if _, err := wb.f.NewSheet(name); err != nil {
		return nil, err
	}
	return wb.writer(name), nil
}

func (wb *categoryWorkbook) writer(name string) *xlsxWriter {
	return &xlsxWriter{f: wb.f, sheet: name, styles: wb.styles, row: 1}
}

func (wb *categoryWorkbook) writePeriodSheet(p periodSheet) (chartSource, error) {
	w, err := wb.newSheet(p.name)
	if err != nil {
		return chartSource{}, err
	}
	st := wb.styles

	primary, secondary, active := groupSeries(p)
	primaryTotals, secondaryTotals := sumSeries(primary), sumSeries(secondary)
	effective := make(map[int]decimal.Decimal)
	for _, per := range p.periods {
		effective[per] = primaryTotals[per].Sub(secondaryTotals[per])
	}
	calendarMonths := decimal.NewFromInt(int64(p.calendarMonths))
	activeCount := decimal.NewFromInt(int64(len(active)))

	headers := func(first, second string) []string {
		out := append([]string{first, second}, p.labels...)
		return append(out, "Total", "Share", "Avg/Active "+p.unit, "Avg/Calendar Month")
	}

	w.put(xlsxCell{p.title, st.Section})
	w.header(2, headers("Category", "Classification")...)

	writeCategories := func(list []*categorySeries, groupTotal decimal.Decimal, heat string) {
		for _, s := range list {
			cells := []xlsxCell{{s.key.name, st.Label}, {s.class, st.Label}}
			total, withData := decimal.Zero, 0
			var lowest, highest decimal.Decimal
			for _, per := range p.periods {
				v := s.byPeriod[per]
				cells = append(cells, xlsxCell{amount(v), st.Amount})
				total = total.Add(v)
				if v.IsZero() {
					continue
				}
				if withData == 0 {
					lowest, highest = v, v
				}
				lowest, highest = decimal.Min(lowest, v), decimal.Max(highest, v)
				withData++
			}
			if p.averageAll {
				withData = len(p.periods)
			}
			cells = append(cells,
				xlsxCell{amount(total), st.Money},
				xlsxCell{ratio(total, groupTotal).InexactFloat64(), st.Percent},
				xlsxCell{amount(ratio(total, decimal.NewFromInt(int64(withData)))), st.Money},
				xlsxCell{amount(total.Div(calendarMonths)), st.Money},
			)
			row := w.put(cells...)
			// Empty periods stay white, so they do not flatten the scale of the others.
			if highest.GreaterThan(lowest) {
				w.check(wb.f.SetConditionalFormat(w.sheet, cellRef(3, row)+":"+cellRef(2+len(p.periods), row),
					[]excelize.ConditionalFormatOptions{{
						Type: "2_color_scale", Criteria: "=",
						MinType: "num", MinValue: lowest.StringFixed(2), MinColor: "#FFFFFF",
						MaxType: "num", MaxValue: highest.StringFixed(2), MaxColor: heat,
					}}))
			}
		}
	}
	writeCategories(primary, totalOf(primaryTotals), "#9DC8F7")
	if len(primary) > 0 && len(secondary) > 0 {
		w.row++
	}
	writeCategories(secondary, totalOf(secondaryTotals), "#FBC9AE")

	w.row++
	w.put(xlsxCell{p.unit + "ly Summary", st.Section})
	chart := chartSource{sheet: w.sheet, title: wb.chartTitle(p.unit), periods: len(p.periods)}
	sumHeaders := headers("", "")
	sumHeaders[len(sumHeaders)-3] = ""
	chart.header = w.header(2, sumHeaders...)

	sumRow := func(label string, totals map[int]decimal.Decimal, bold bool) int {
		labelStyle, blank, amountStyle, money := st.Label, st.Label, st.Amount, st.Money
		if bold {
			labelStyle, blank, amountStyle, money = st.LabelBold, st.TotalBlank, st.TotalAmount, st.TotalMoney
		}
		cells := []xlsxCell{{label, labelStyle}, {nil, blank}}
		for _, per := range p.periods {
			cells = append(cells, xlsxCell{amount(totals[per]), amountStyle})
		}
		total := totalOf(totals)
		return w.put(append(cells,
			xlsxCell{amount(total), money}, xlsxCell{nil, blank},
			xlsxCell{amount(ratio(total, activeCount)), money},
			xlsxCell{amount(total.Div(calendarMonths)), money},
		)...)
	}
	if wb.hasSecondary {
		chart.primary = sumRow("Total Primary", primaryTotals, false)
		chart.secondary = sumRow("Total Secondary", secondaryTotals, false)
		chart.total = sumRow("Effective (Primary - Secondary)", effective, true)
	} else {
		chart.total = sumRow("Total", effective, true)
	}

	changes := []xlsxCell{{p.changeLabel + " Change", st.Label}, {nil, st.Label}, w.dash()}
	percents := []xlsxCell{{p.changeLabel + " % Change", st.Label}, {nil, st.Label}, w.dash()}
	for i := 1; i < len(p.periods); i++ {
		cur, prev := p.periods[i], p.periods[i-1]
		// A year that was not selected leaves a gap, and a change across it would mislead.
		if cur != prev+1 {
			changes, percents = append(changes, w.dash()), append(percents, w.dash())
			continue
		}
		diff := effective[cur].Sub(effective[prev])
		changes = append(changes, w.change(diff, wb.lowerIsBetter))
		percents = append(percents, w.changePercent(diff, effective[prev], wb.lowerIsBetter))
	}
	w.put(changes...)
	w.put(percents...)

	w.row++
	statsRow := w.row
	w.put(xlsxCell{"Statistics", st.Section})
	w.header(1, "Metric", "Value", "")
	wb.writeStatistics(w, p, effective, active, append(primary, secondary...))

	wb.addChart(w, cellRef(5, statsRow), chart)

	widths := []float64{32, 17}
	for range p.periods {
		widths = append(widths, 12)
	}
	w.finish(append(widths, 17, 9, 18, 20)...)
	w.freeze(2, 2)

	return chart, w.err
}

func (wb *categoryWorkbook) writeStatistics(w *xlsxWriter, p periodSheet, effective map[int]decimal.Decimal, active []int, series []*categorySeries) {
	st := wb.styles

	best, worst := active[0], active[0]
	values := make([]decimal.Decimal, len(active))
	total := decimal.Zero
	for i, per := range active {
		v := effective[per]
		values[i] = v
		total = total.Add(v)
		higher, lower := v.GreaterThan(effective[best]), v.LessThan(effective[worst])
		if wb.lowerIsBetter {
			higher, lower = v.LessThan(effective[best]), v.GreaterThan(effective[worst])
		}
		if higher {
			best = per
		}
		if lower {
			worst = per
		}
	}

	// Empty periods before the first and after the last entry would bend the trend.
	var span []decimal.Decimal
	for _, per := range p.periods {
		if per >= active[0] && per <= active[len(active)-1] {
			span = append(span, effective[per])
		}
	}
	slope := utils.LinearTrend(span)

	txns := 0
	for _, s := range series {
		txns += s.txnCount
	}
	labelOf := func(period int) string {
		for i, per := range p.periods {
			if per == period {
				return p.labels[i]
			}
		}
		return ""
	}

	activeCount := decimal.NewFromInt(int64(len(active)))
	rows := [][]xlsxCell{
		{{"Best " + p.unit, st.Label}, {amount(effective[best]), st.Money}, {labelOf(best), st.Muted}},
		{{"Worst " + p.unit, st.Label}, {amount(effective[worst]), st.Money}, {labelOf(worst), st.Muted}},
		{{"Median " + p.unit, st.Label}, {amount(medianDecimal(values)), st.Money}, {nil, st.Muted}},
		{{"Avg / Active " + p.unit, st.Label}, {amount(ratio(total, activeCount)), st.Money}, {nil, st.Muted}},
		{{"Avg / Calendar Month", st.Label}, {amount(ratio(total, decimal.NewFromInt(int64(p.calendarMonths)))), st.Money}, {nil, st.Muted}},
		{{"Trend per " + p.unit, st.Label}, w.change(slope.Round(2), wb.lowerIsBetter), {utils.TrendDirection(slope), st.Muted}},
		{{"Total Transactions", st.Label}, {txns, st.Count}, {nil, st.Muted}},
		{{"Avg Transactions / Active " + p.unit, st.Label}, {float64(txns) / float64(len(active)), st.Decimal}, {nil, st.Muted}},
		{{"Active " + p.unit + "s", st.Label}, {len(active), st.Count}, {nil, st.Muted}},
		{{"Calendar Months", st.Label}, {p.calendarMonths, st.Count}, {nil, st.Muted}},
	}
	for _, r := range rows {
		w.put(r...)
	}
}

func (wb *categoryWorkbook) writeSummarySheet(byYear map[int][]models.CategoryReportDataRow, chart chartSource) error {
	w := wb.writer(sheetSummary)
	st, params := wb.styles, wb.in.Params
	const lastCol = 9

	w.put(xlsxCell{wb.in.Name, st.Title})
	w.check(wb.f.SetRowHeight(w.sheet, 1, 26))
	w.row++

	years := "All time"
	if !params.AllTime {
		selected := append([]int(nil), params.Years...)
		sort.Ints(selected)
		years = strings.Join(utils.YearStrings(selected), ", ")
	}
	noteRow := w.row
	settings := [][2]string{
		{"Description", orNone(params.Note)},
		{"Primary categories", wb.categoryNames(params.InflowCategoryIDs)},
		{"Secondary categories", wb.categoryNames(params.OutflowCategoryIDs)},
		{"Years", years},
		{"Accounts", wb.in.Scope},
		{"Description filter", orNone(params.Description)},
		{"Created", wb.in.GeneratedAt.UTC().Format("2006-01-02 15:04") + " UTC"},
	}
	for _, s := range settings {
		row := w.put(xlsxCell{s[0], st.Text}, xlsxCell{s[1], st.Text})
		w.check(wb.f.MergeCell(w.sheet, cellRef(2, row), cellRef(lastCol, row)))
		w.check(wb.f.SetCellStyle(w.sheet, cellRef(2, row), cellRef(lastCol, row), st.Text))
		w.check(wb.f.SetRowHeight(w.sheet, row, wrappedRowHeight(s[1])))
	}
	for name, ref := range map[string]string{definedReportName: "$A$1", definedReportNote: fmt.Sprintf("$B$%d", noteRow)} {
		w.check(wb.f.SetDefinedName(&excelize.DefinedName{Name: name, RefersTo: sheetSummary + "!" + ref}))
	}

	w.row++
	w.put(xlsxCell{"Totals per Year", st.Section})
	headers := []string{"Year", "Total"}
	if wb.hasSecondary {
		headers = []string{"Year", "Primary", "Secondary", "Effective"}
	}
	headers = append(headers, "Avg/Active Month", "Avg/Calendar Month", "Active Months")
	if len(wb.years) > 1 {
		headers = append(headers, "YoY Change", "YoY % Change")
	}
	w.header(1, headers...)

	var prev decimal.Decimal
	for i, year := range wb.years {
		primary, secondary := decimal.Zero, decimal.Zero
		months := make(map[int]struct{})
		for _, r := range byYear[year] {
			months[r.Month] = struct{}{}
			if r.Classification == "inflow" {
				primary = primary.Add(r.Total)
			} else {
				secondary = secondary.Add(r.Total)
			}
		}
		effective := primary.Sub(secondary)

		cells := []xlsxCell{{strconv.Itoa(year), st.Label}}
		if wb.hasSecondary {
			cells = append(cells, xlsxCell{amount(primary), st.Money}, xlsxCell{amount(secondary), st.Money})
		}
		cells = append(cells,
			xlsxCell{amount(effective), st.Money},
			xlsxCell{amount(ratio(effective, decimal.NewFromInt(int64(len(months))))), st.Money},
			xlsxCell{amount(ratio(effective, decimal.NewFromInt(int64(utils.CalendarMonths(year))))), st.Money},
			xlsxCell{len(months), st.Count},
		)
		switch {
		case len(wb.years) == 1:
		case i == 0 || wb.years[i-1] != year-1:
			cells = append(cells, w.dash(), w.dash())
		default:
			diff := effective.Sub(prev)
			cells = append(cells, w.change(diff, wb.lowerIsBetter), w.changePercent(diff, prev, wb.lowerIsBetter))
		}
		w.put(cells...)
		prev = effective
	}

	w.row++
	wb.addChart(w, cellRef(1, w.row), chart)
	w.finish(24, 20, 20, 20, 20, 20, 16, 18, 18)

	idx, err := wb.f.GetSheetIndex(sheetSummary)
	w.check(err)
	wb.f.SetActiveSheet(idx)
	return w.err
}

func (wb *categoryWorkbook) writeTransactionsSheet() error {
	if len(wb.in.Transactions) == 0 {
		return nil
	}
	w, err := wb.newSheet(sheetTransactions)
	if err != nil {
		return err
	}
	st := wb.styles

	w.put(
		xlsxCell{"Date", st.HeaderLeft}, xlsxCell{"Account", st.HeaderLeft}, xlsxCell{"Category", st.HeaderLeft},
		xlsxCell{"Group", st.HeaderLeft}, xlsxCell{"Type", st.HeaderLeft}, xlsxCell{"Description", st.HeaderLeft},
		xlsxCell{"Amount", st.Header}, xlsxCell{"Currency", st.HeaderLeft},
	)
	groups := map[string]string{"inflow": "Primary", "outflow": "Secondary"}
	for _, t := range wb.in.Transactions {
		w.put(
			xlsxCell{t.TxnDate, st.Date}, xlsxCell{t.AccountName, st.Label}, xlsxCell{t.CategoryName, st.Label},
			xlsxCell{groups[t.Classification], st.Label}, xlsxCell{string(t.Direction), st.Label}, xlsxCell{t.Description, st.Label},
			xlsxCell{amount(t.Amount), st.Amount}, xlsxCell{t.Currency, st.Label},
		)
	}

	w.check(wb.f.AutoFilter(w.sheet, "A1:"+cellRef(8, w.row-1), nil))
	w.check(wb.f.SetDefinedName(&excelize.DefinedName{
		Name: "_xlnm.Print_Titles", RefersTo: sheetTransactions + "!$1:$1", Scope: sheetTransactions,
	}))
	w.finish(13, 24, 26, 13, 11, 48, 15, 11)
	w.freeze(0, 1)
	return w.err
}

func (wb *categoryWorkbook) addChart(w *xlsxWriter, anchor string, src chartSource) {
	first, last := columnName(3), columnName(2+src.periods)
	ref := func(row int) string {
		return fmt.Sprintf("'%s'!$%s$%d:$%s$%d", src.sheet, first, row, last, row)
	}
	series := func(row int, color string) excelize.ChartSeries {
		return excelize.ChartSeries{
			Name: fmt.Sprintf("'%s'!$A$%d", src.sheet, row), Categories: ref(src.header), Values: ref(row),
			Fill: excelize.Fill{Type: "pattern", Color: []string{color}, Pattern: 1},
		}
	}

	gap := uint(60)
	if src.periods < 6 {
		gap = 200
	}
	font := excelize.Font{Family: fontFamily, Size: 9, Color: colorMuted}
	chart := &excelize.Chart{
		Type:      excelize.Col,
		Dimension: excelize.ChartDimension{Width: 760, Height: 320},
		Legend:    excelize.ChartLegend{Position: "none"},
		Title:     excelize.ChartTitle{Paragraph: []excelize.RichTextRun{{Text: src.title, Font: &excelize.Font{Bold: true, Size: 12, Color: colorInk}}}},
		XAxis:     excelize.ChartAxis{Font: font, TickLabelPosition: excelize.ChartTickLabelLow},
		YAxis:     excelize.ChartAxis{Font: font, MajorGridLines: true, NumFmt: excelize.ChartNumFmt{CustomNumFmt: "#,##0"}},
		GapWidth:  &gap,
		Series:    []excelize.ChartSeries{series(src.total, chartPrimary)},
	}
	if !wb.hasSecondary {
		w.check(wb.f.AddChart(w.sheet, anchor, chart))
		return
	}

	chart.Legend = excelize.ChartLegend{Position: "bottom"}
	chart.Series = []excelize.ChartSeries{series(src.primary, chartPrimary), series(src.secondary, chartSecondary)}
	line := series(src.total, chartEffective)
	line.Line = excelize.LineOptions{Width: 2, Fill: line.Fill}
	line.Marker = excelize.ChartMarker{Symbol: "circle", Size: 7, Fill: line.Fill}
	w.check(wb.f.AddChart(w.sheet, anchor, chart, &excelize.Chart{
		Type: excelize.Line, XAxis: chart.XAxis, YAxis: chart.YAxis, Series: []excelize.ChartSeries{line},
	}))
}

func (wb *categoryWorkbook) chartTitle(unit string) string {
	if wb.hasSecondary {
		return "Primary, secondary and effective per " + strings.ToLower(unit)
	}
	names := make(map[string]struct{})
	for _, r := range wb.in.Rows {
		names[r.CategoryName] = struct{}{}
	}
	if len(names) == 1 {
		return wb.in.Rows[0].CategoryName + " per " + strings.ToLower(unit)
	}
	return "Total per " + strings.ToLower(unit)
}

func (wb *categoryWorkbook) categoryNames(ids []int64) string {
	names := make([]string, len(ids))
	for i, id := range ids {
		names[i] = "Deleted category"
		if name, ok := wb.in.CategoryNames[id]; ok {
			names[i] = name
		}
	}
	sort.Strings(names)
	return orNone(strings.Join(names, ", "))
}

func groupSeries(p periodSheet) (primary, secondary []*categorySeries, active []int) {
	byKey := make(map[catKey]*categorySeries)
	periods := make(map[int]struct{})
	for _, r := range p.rows {
		k := catKey{r.CategoryName, r.Classification}
		s, ok := byKey[k]
		if !ok {
			s = &categorySeries{key: k, class: r.CategoryClassification, byPeriod: make(map[int]decimal.Decimal)}
			byKey[k] = s
			if r.Classification == "inflow" {
				primary = append(primary, s)
			} else {
				secondary = append(secondary, s)
			}
		}
		period := p.periodOf(r)
		periods[period] = struct{}{}
		s.byPeriod[period] = s.byPeriod[period].Add(r.Total)
		s.txnCount += r.TxnCount
	}
	for _, list := range [][]*categorySeries{primary, secondary} {
		sort.Slice(list, func(i, j int) bool { return list[i].key.name < list[j].key.name })
	}
	return primary, secondary, utils.SortedInts(periods)
}

func sumSeries(list []*categorySeries) map[int]decimal.Decimal {
	totals := make(map[int]decimal.Decimal)
	for _, s := range list {
		for period, v := range s.byPeriod {
			totals[period] = totals[period].Add(v)
		}
	}
	return totals
}

func totalOf(byPeriod map[int]decimal.Decimal) decimal.Decimal {
	total := decimal.Zero
	for _, v := range byPeriod {
		total = total.Add(v)
	}
	return total
}

func ratio(value, by decimal.Decimal) decimal.Decimal {
	if by.IsZero() {
		return decimal.Zero
	}
	return value.Div(by)
}

func medianDecimal(vals []decimal.Decimal) decimal.Decimal {
	if len(vals) == 0 {
		return decimal.Zero
	}
	sorted := append([]decimal.Decimal(nil), vals...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].LessThan(sorted[j]) })
	n := len(sorted)
	if n%2 == 0 {
		return sorted[n/2-1].Add(sorted[n/2]).Div(decimal.NewFromInt(2))
	}
	return sorted[n/2]
}

// singleCurrency returns "" for mixed currencies, so a total never claims one it does not have.
func singleCurrency(txns []models.CategoryReportTxn) string {
	currency := ""
	for _, t := range txns {
		if currency != "" && t.Currency != currency {
			return ""
		}
		currency = t.Currency
	}
	return currency
}

func orNone(s string) string {
	if s == "" {
		return "None"
	}
	return s
}

func workbookBytes(f *excelize.File) ([]byte, error) {
	var buf bytes.Buffer
	if _, err := f.WriteTo(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
