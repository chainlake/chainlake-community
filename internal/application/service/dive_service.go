package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/Tencent/WeKnora/internal/agent/tools"
	"github.com/Tencent/WeKnora/internal/diveassets"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
)

// echartsLib is inlined into every Dive bundle so the artifact renders
// identically offline, in intranets, and after sharing. Pinned to the same
// echarts version the SPA renders with (frontend/package.json).
//
// diveMaxRows bounds the rows embedded per card. Charts still truncate to
// the render_chart point cap; the table and the filter dropdowns see the
// embedded slice.
const diveMaxRows = 500

// diveMaxTableRows bounds the rows rendered into the bundle's HTML tables.
const diveMaxTableRows = 200

type diveService struct {
	repo     interfaces.DiveRepository
	dataConn interfaces.DataConnectionService
	files    interfaces.FileService
}

// NewDiveService creates the dive service.
func NewDiveService(
	repo interfaces.DiveRepository,
	dataConn interfaces.DataConnectionService,
	files interfaces.FileService,
) interfaces.DiveService {
	return &diveService{repo: repo, dataConn: dataConn, files: files}
}

func slugifyTitle(title string) string {
	var b strings.Builder
	prevDash := true
	for _, r := range strings.ToLower(title) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash {
			b.WriteRune('-')
			prevDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func escapeHTMLAttr(s string) string {
	r := strings.NewReplacer(`&`, "&amp;", `<`, "&lt;", `>`, "&gt;", `"`, "&quot;")
	return r.Replace(s)
}

// diveBundleCard is the JSON shape embedded per card: everything the
// client-side renderer needs (pre-aggregated categories/series plus the raw
// rows for the table view). The server already validated the mapping with
// the same builder the chat preview path uses.
type diveBundleCard struct {
	Title      string           `json:"title"`
	Subtitle   string           `json:"subtitle,omitempty"`
	ChartType  string           `json:"chartType"`
	Categories []string         `json:"categories"`
	Series     []diveBundleSer  `json:"series"`
	Columns    []string         `json:"columns"`
	Rows       []map[string]any `json:"rows"`
	Truncated  bool             `json:"truncated"`
	TableNote  string           `json:"tableNote,omitempty"`
}

type diveBundleSer struct {
	Name string    `json:"name"`
	Data []float64 `json:"data"`
}

// buildDiveBundle assembles the self-contained dashboard HTML: title header
// with the agent-written summary, a responsive card grid (one card per row on
// narrow screens, two columns on wide screens), each card with its title,
// annotation subtitle, ECharts chart and an expandable data table. Everything
// travels in one file: ECharts, the embedded snapshot rows, no network calls.
func buildDiveBundle(title, summary, footer string, version int, cards []interfaces.SavedDiveCard) (string, error) {
	if strings.TrimSpace(title) == "" {
		return "", fmt.Errorf("title is required")
	}
	if len(cards) == 0 {
		return "", fmt.Errorf("at least one card is required")
	}
	bundleCards := make([]diveBundleCard, 0, len(cards))
	for i, c := range cards {
		in := &tools.RenderChartInput{
			Title: c.Title, ChartType: c.ChartType, XField: c.XField,
			YFields: c.YFields, Columns: c.Columns, Rows: c.Rows,
		}
		if _, _, _, err := tools.BuildChartOption(in); err != nil {
			return "", fmt.Errorf("card %d (%q): %v", i+1, c.Title, err)
		}
		categories := make([]string, 0, len(c.Rows))
		series := make([]diveBundleSer, len(c.YFields))
		for si, y := range c.YFields {
			series[si] = diveBundleSer{Name: y, Data: make([]float64, 0, len(c.Rows))}
		}
		for _, row := range c.Rows {
			label := ""
			if v, ok := row[c.XField]; ok && v != nil {
				label = fmt.Sprintf("%v", v)
			}
			categories = append(categories, label)
			for si, y := range c.YFields {
				f, err := tools.CoerceChartNumber(len(categories), y, row[y])
				if err != nil {
					return "", fmt.Errorf("card %d (%q): %v", i+1, c.Title, err)
				}
				series[si].Data = append(series[si].Data, f)
			}
		}
		tableRows := c.Rows
		tableNote := ""
		if len(tableRows) > diveMaxTableRows {
			tableRows = tableRows[:diveMaxTableRows]
			tableNote = fmt.Sprintf("Showing first %d of %d rows.", diveMaxTableRows, len(c.Rows))
		}
		bundleCards = append(bundleCards, diveBundleCard{
			Title: c.Title, Subtitle: c.Subtitle, ChartType: c.ChartType,
			Categories: categories, Series: series, Columns: c.Columns,
			Rows: tableRows, Truncated: c.Truncated, TableNote: tableNote,
		})
	}
	dataRaw, err := json.Marshal(map[string]any{"cards": bundleCards})
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>`)
	b.WriteString(escapeHTMLAttr(title))
	b.WriteString(`</title>
<style>
body{font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,"PingFang SC","Microsoft YaHei",sans-serif;margin:0;padding:20px 24px 40px;color:#1f2329;background:#f5f7fa}
.dive-head{max-width:1200px;margin:0 auto 4px}
.dive-head h1{font-size:22px;margin:0 0 4px}
.dive-head .meta{color:#646a73;font-size:13px;margin:0 0 8px}
.dive-summary{max-width:1200px;margin:0 auto 16px;background:#fff;border:1px solid #e4e7ed;border-radius:12px;padding:14px 18px;font-size:14px;line-height:1.7}
.dive-grid{max-width:1200px;margin:0 auto;display:grid;grid-template-columns:1fr;gap:16px}
@media (min-width:900px){.dive-grid.cols-2{grid-template-columns:1fr 1fr}}
.dive-card{background:#fff;border:1px solid #e4e7ed;border-radius:12px;padding:16px 18px;min-width:0}
.dive-card h2{font-size:15px;margin:0}
.dive-card h2 .chart-tag{font-weight:400;font-size:12px;color:#646a73;border:1px solid #d9dee6;border-radius:6px;padding:1px 8px;margin-left:8px;white-space:nowrap}
.dive-card .sub{color:#646a73;font-size:13px;margin:6px 0 4px;line-height:1.6}
.dive-card .chart{width:100%;height:340px}
.dive-card .toolbar{display:flex;gap:8px;margin-top:4px}
.dive-card .toolbar button{border:1px solid #d9dee6;background:#fff;border-radius:6px;padding:5px 12px;cursor:pointer;font-size:13px}
.dive-card table{width:100%;border-collapse:collapse;margin-top:8px;font-size:13px;display:none}
.dive-card table.open{display:table}
.dive-card th,.dive-card td{border:1px solid #e4e7ed;padding:6px 10px;text-align:left;max-width:280px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.dive-card th{background:#f5f7fa}
.dive-foot{max-width:1200px;margin:16px auto 0;color:#8a9199;font-size:12px}
</style>
</head>
<body>
<header class="dive-head"><h1>`)
	b.WriteString(escapeHTMLAttr(title))
	b.WriteString(`</h1><p class="meta">v`)
	b.WriteString(fmt.Sprintf("%d", version))
	b.WriteString(` · 快照数据 · 生成于 `)
	b.WriteString(escapeHTMLAttr(time.Now().Format("2006-01-02 15:04")))
	b.WriteString(`</p></header>
`)
	if strings.TrimSpace(summary) != "" {
		b.WriteString(`<section class="dive-summary">` + escapeHTMLAttr(summary) + `</section>
`)
	}
	gridClass := "dive-grid"
	if len(bundleCards) > 1 {
		gridClass += " cols-2"
	}
	b.WriteString(`<main class="` + gridClass + `">` + "\n")
	for i, c := range bundleCards {
		fmt.Fprintf(&b, `<section class="dive-card"><h2>%s<span class="chart-tag">%s</span></h2>`, escapeHTMLAttr(c.Title), escapeHTMLAttr(c.ChartType))
		b.WriteString("\n")
		if strings.TrimSpace(c.Subtitle) != "" {
			b.WriteString(`<p class="sub">` + escapeHTMLAttr(c.Subtitle) + "</p>\n")
		}
		fmt.Fprintf(&b, `<div class="chart" id="chart-%d"></div>
<div class="toolbar"><button data-table="tbl-%d">数据</button></div>
<table id="tbl-%d"><thead><tr>`, i, i, i)
		for _, col := range c.Columns {
			b.WriteString("<th>" + escapeHTMLAttr(col) + "</th>")
		}
		b.WriteString("</tr></thead><tbody>\n")
		for _, row := range c.Rows {
			b.WriteString("<tr>")
			for _, col := range c.Columns {
				v := ""
				if val, ok := row[col]; ok && val != nil {
					v = fmt.Sprintf("%v", val)
				}
				b.WriteString("<td>" + escapeHTMLAttr(v) + "</td>")
			}
			b.WriteString("</tr>\n")
		}
		b.WriteString("</tbody></table>\n")
		if c.TableNote != "" {
			b.WriteString(`<p class="sub">` + escapeHTMLAttr(c.TableNote) + "</p>\n")
		}
		if c.Truncated {
			b.WriteString("<p class=\"sub\">图表仅显示前 100 点；聚合查询全量后再看完整分布。</p>\n")
		}
		b.WriteString("</section>\n")
	}
	b.WriteString(`</main>
<footer class="dive-foot">`)
	b.WriteString(escapeHTMLAttr(footerText(footer)))
	b.WriteString(`</footer>
<script>`)
	b.WriteString(strings.ReplaceAll(diveassets.EchartsLib, "</script", "<\\/script"))
	b.WriteString(`
</script>
<script>
(function(){
var DIVE=`)
	b.Write(dataRaw)
	b.WriteString(`;
function baseOption(card){
  var opt={tooltip:{trigger:card.chartType==='pie'?'item':'axis'},legend:{bottom:0}};
  if(card.chartType==='pie'){
    opt.series=[{name:card.title,type:'pie',radius:'55%',data:card.categories.map(function(n,i){return {name:n,value:card.series[0].data[i]};})}];
    return opt;
  }
  opt.xAxis={type:'category',data:card.categories};
  opt.yAxis={type:'value'};
  opt.series=card.series.map(function(s){return {name:s.name,type:card.chartType,data:s.data};});
  if(card.categories.length>12){opt.dataZoom=[{type:'slider'}];}
  return opt;
}
DIVE.cards.forEach(function(card,i){
  var el=document.getElementById('chart-'+i);
  if(!el||typeof echarts==='undefined')return;
  var chart=echarts.init(el);
  chart.setOption(baseOption(card));
  window.addEventListener('resize',function(){chart.resize();});
  var btn=document.querySelector('button[data-table="tbl-'+i+'"]');
  if(btn){btn.onclick=function(){var t=document.getElementById('tbl-'+i);if(t)t.classList.toggle('open');};}
});
})();
</script>
</body>
</html>
`)
	return b.String(), nil
}

func footerText(footer string) string {
	if strings.TrimSpace(footer) != "" {
		return footer
	}
	return "快照看板：数据为保存时查询结果；用自然语言让智能体重新生成即可刷新。"
}

func (s *diveService) SaveDive(ctx context.Context, title, summary, footer string, cards []interfaces.SaveDiveCardInput, createdBy string) (*interfaces.SavedDive, error) {
	tenantID := types.MustTenantIDFromContext(ctx)
	if strings.TrimSpace(title) == "" {
		return nil, fmt.Errorf("title is required")
	}
	if len(cards) == 0 {
		return nil, fmt.Errorf("at least one card is required")
	}
	saved := make([]interfaces.SavedDiveCard, 0, len(cards))
	for i, c := range cards {
		if strings.TrimSpace(c.ConnectionID) == "" {
			return nil, fmt.Errorf("card %d: connection_id is required", i+1)
		}
		maxRows := c.MaxRows
		if maxRows <= 0 {
			maxRows = diveMaxRows
		}
		if maxRows > diveMaxRows {
			maxRows = diveMaxRows
		}
		result, err := s.dataConn.Execute(ctx, c.ConnectionID, c.SQL, maxRows)
		if err != nil {
			return nil, fmt.Errorf("card %d (%q): query failed: %v", i+1, c.Title, err)
		}
		chartType := strings.ToLower(strings.TrimSpace(c.ChartType))
		if chartType == "" {
			chartType = "bar"
		}
		in := &tools.RenderChartInput{
			Title:     c.Title,
			ChartType: chartType,
			XField:    c.XField,
			YFields:   c.YFields,
			Columns:   result.Columns,
			Rows:      result.Rows,
		}
		if _, _, _, err := tools.BuildChartOption(in); err != nil {
			return nil, fmt.Errorf("card %d (%q): %v", i+1, c.Title, err)
		}
		saved = append(saved, interfaces.SavedDiveCard{
			Title:        c.Title,
			Subtitle:     c.Subtitle,
			ConnectionID: c.ConnectionID,
			SQL:          c.SQL,
			ChartType:    chartType,
			XField:       c.XField,
			YFields:      c.YFields,
			Columns:      result.Columns,
			Rows:         result.Rows,
			Truncated:    result.Truncated,
		})
	}
	version, err := s.repo.NextVersion(ctx, tenantID, strings.TrimSpace(title))
	if err != nil {
		return nil, err
	}
	html, err := buildDiveBundle(strings.TrimSpace(title), summary, footer, version, saved)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256([]byte(html))
	slug := slugifyTitle(title)
	if slug == "" {
		slug = "dive"
	}
	versioned := fmt.Sprintf("dive-%s-v%d.html", slug, version)
	storagePath, err := s.files.SaveBytes(ctx, []byte(html), tenantID, versioned, false)
	if err != nil {
		return nil, fmt.Errorf("failed to persist dive bundle: %v", err)
	}
	now := time.Now().UTC()
	artifact := &types.MessageArtifact{
		URL:         storagePath,
		FileName:    versioned,
		FileType:    ".html",
		FileSize:    int64(len(html)),
		ContentHash: hex.EncodeToString(sum[:]),
		SourcePath:  "dives/" + versioned,
		ModTime:     now,
		CreatedAt:   now,
	}
	specCards := make([]types.DiveCard, 0, len(saved))
	for _, c := range saved {
		specCards = append(specCards, types.DiveCard{
			Title: c.Title, ConnectionID: c.ConnectionID, SQL: c.SQL,
			ChartType: c.ChartType, XField: c.XField, YFields: c.YFields,
		})
	}
	specRaw, err := json.Marshal(types.DiveSpec{Title: strings.TrimSpace(title), Cards: specCards})
	if err != nil {
		return nil, err
	}
	row := &types.Dive{
		TenantID:    tenantID,
		Title:       strings.TrimSpace(title),
		SpecJSON:    types.JSON(specRaw),
		ArtifactURL: storagePath,
		Version:     version,
		CreatedBy:   createdBy,
	}
	if err := s.repo.Create(ctx, row); err != nil {
		return nil, err
	}
	return &interfaces.SavedDive{Dive: row, Artifact: artifact, Cards: saved}, nil
}

func (s *diveService) List(ctx context.Context) ([]types.DivePreview, error) {
	tenantID := types.MustTenantIDFromContext(ctx)
	rows, err := s.repo.ListByTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make([]types.DivePreview, 0, len(rows))
	for _, row := range rows {
		var spec types.DiveSpec
		_ = json.Unmarshal(row.SpecJSON, &spec)
		out = append(out, row.Preview(len(spec.Cards)))
	}
	return out, nil
}

func (s *diveService) Get(ctx context.Context, id string) (types.DivePreview, error) {
	tenantID := types.MustTenantIDFromContext(ctx)
	row, err := s.repo.GetByID(ctx, tenantID, id)
	if err != nil {
		return types.DivePreview{}, err
	}
	var spec types.DiveSpec
	_ = json.Unmarshal(row.SpecJSON, &spec)
	return row.Preview(len(spec.Cards)), nil
}

func (s *diveService) Delete(ctx context.Context, id string) error {
	tenantID := types.MustTenantIDFromContext(ctx)
	return s.repo.Delete(ctx, tenantID, id)
}

func (s *diveService) Bundle(ctx context.Context, id string) (io.ReadCloser, string, error) {
	tenantID := types.MustTenantIDFromContext(ctx)
	row, err := s.repo.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, "", err
	}
	if strings.TrimSpace(row.ArtifactURL) == "" {
		return nil, "", fmt.Errorf("dive has no stored bundle")
	}
	rc, err := s.files.GetFile(ctx, row.ArtifactURL)
	if err != nil {
		return nil, "", err
	}
	return rc, fmt.Sprintf("dive-%s-v%d.html", slugifyTitle(row.Title), row.Version), nil
}
