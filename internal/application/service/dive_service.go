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

// diveBundleCard is the JSON shape embedded per card. The client renderer
// rebuilds the ECharts option from categories/series on every filter change;
// the server-built option is the validated initial render.
type diveBundleCard struct {
	Title      string           `json:"title"`
	ChartType  string           `json:"chartType"`
	XField     string           `json:"xField"`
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

// buildDiveBundle assembles the self-contained dashboard HTML. Everything the
// page needs travels in one file: ECharts, the embedded snapshot rows, and
// the filter/table UI. No network, no backend calls.
func buildDiveBundle(title string, version int, cards []interfaces.SavedDiveCard) (string, error) {
	if strings.TrimSpace(title) == "" {
		return "", fmt.Errorf("title is required")
	}
	if len(cards) == 0 {
		return "", fmt.Errorf("at least one card is required")
	}
	bundleCards := make([]diveBundleCard, 0, len(cards))
	for i, c := range cards {
		in := &tools.RenderChartInput{
			Title:     c.Title,
			ChartType: c.ChartType,
			XField:    c.XField,
			YFields:   c.YFields,
			Columns:   c.Columns,
			Rows:      c.Rows,
		}
		if _, _, _, err := tools.BuildChartOption(in); err != nil {
			return "", fmt.Errorf("card %d (%q): %v", i+1, c.Title, err)
		}
		// Rebuild the category/series arrays for the client renderer. The
		// builder already validated shapes and numbers.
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
				f, _ := tools.CoerceChartNumber(len(categories), y, row[y])
				series[si].Data = append(series[si].Data, f)
			}
		}
		tableNote := ""
		tableRows := c.Rows
		if len(tableRows) > diveMaxTableRows {
			tableRows = tableRows[:diveMaxTableRows]
			tableNote = fmt.Sprintf("Showing first %d of %d rows.", diveMaxTableRows, len(c.Rows))
		}
		bundleCards = append(bundleCards, diveBundleCard{
			Title:      c.Title,
			ChartType:  c.ChartType,
			XField:     c.XField,
			Categories: categories,
			Series:     series,
			Columns:    c.Columns,
			Rows:       tableRows,
			Truncated:  c.Truncated,
			TableNote:  tableNote,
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
body{font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,"PingFang SC","Microsoft YaHei",sans-serif;margin:0;padding:20px 24px;color:#1f2329;background:#f5f7fa}
.dive-head{max-width:1200px;margin:0 auto 16px}
.dive-head h1{font-size:20px;margin:0 0 4px}
.dive-head p{margin:0;color:#646a73;font-size:13px}
.dive-tabs{display:flex;gap:8px;flex-wrap:wrap;max-width:1200px;margin:0 auto 12px}
.dive-tab{border:1px solid #d9dee6;background:#fff;border-radius:8px;padding:6px 14px;cursor:pointer;font-size:14px}
.dive-tab.active{background:#0a6cff;border-color:#0a6cff;color:#fff}
.dive-card{display:none;max-width:1200px;margin:0 auto 16px;background:#fff;border:1px solid #e4e7ed;border-radius:12px;padding:16px 18px}
.dive-card.active{display:block}
.dive-card h2{font-size:16px;margin:0 0 8px}
.dive-controls{display:flex;gap:8px;align-items:center;flex-wrap:wrap;margin-bottom:8px;font-size:13px;color:#646a73}
.dive-controls select{padding:5px 8px;border:1px solid #d9dee6;border-radius:6px;max-width:320px}
.dive-chart{width:100%;height:360px}
.dive-table-toggle{border:1px solid #d9dee6;background:#fff;border-radius:6px;padding:5px 12px;cursor:pointer;font-size:13px}
.dive-table{width:100%;border-collapse:collapse;margin-top:8px;font-size:13px;display:none}
.dive-table.open{display:table}
.dive-table th,.dive-table td{border:1px solid #e4e7ed;padding:6px 10px;text-align:left;max-width:320px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.dive-table th{background:#f5f7fa}
.dive-note{color:#646a73;font-size:12px;margin:8px 0 0}
</style>
</head>
<body>
<div class="dive-head"><h1>`)
	b.WriteString(escapeHTMLAttr(title))
	b.WriteString(`</h1><p>Snapshot Dive · v`)
	b.WriteString(fmt.Sprintf("%d", version))
	b.WriteString(` · 快照数据，筛选在本地完成 · 生成于 `)
	b.WriteString(escapeHTMLAttr(time.Now().Format("2006-01-02 15:04")))
	b.WriteString(`</p></div>
<div class="dive-tabs" id="tabs"></div>
<div id="cards"></div>
<script>`)
	// Minified libs may contain a literal </script> inside a string; escape
	// it so the inline bundle cannot break out of its own script element.
	b.WriteString(strings.ReplaceAll(diveassets.EchartsLib, "</script", "<\\/script"))
	b.WriteString(`
</script>
<script>
(function(){
var DIVE = `)
	b.Write(dataRaw)
	b.WriteString(`;
var tabsEl = document.getElementById('tabs');
var cardsEl = document.getElementById('cards');
function esc(s){return String(s==null?'':s).replace(/[&<>"]/g,function(c){return {'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;'}[c];});}
function buildOption(card, idx){
  var base = {title:{text:card.title,left:'center'},tooltip:{trigger:card.chartType==='pie'?'item':'axis'},legend:{data:card.series.map(function(s){return s.name;})}};
  if(card.chartType==='pie'){
    var items = card.categories.map(function(name,i){return {name:name,value:card.series[0].data[i]};});
    base.series=[{name:card.title,type:'pie',radius:'55%',data:items}];
    return base;
  }
  base.xAxis={type:'category',data:idx};
  base.yAxis={type:'value'};
  base.series=card.series.map(function(s){return {name:s.name,type:card.chartType,data:s.data.map(function(_,j){return s.data[idx[j]];})};});
  return base;
}
function renderCard(card, ci){
  var wrap=document.createElement('div');wrap.className='dive-card'+(ci===0?' active':'');
  var h=document.createElement('h2');h.textContent=card.title;wrap.appendChild(h);
  var ctr=document.createElement('div');ctr.className='dive-controls';
  var lab=document.createElement('span');lab.textContent=card.xField+':';ctr.appendChild(lab);
  var sel=document.createElement('select');
  var all=document.createElement('option');all.value='__all__';all.textContent='全部';sel.appendChild(all);
  var seen={};
  card.categories.forEach(function(c){if(!seen[c]){seen[c]=1;var o=document.createElement('option');o.value=c;o.textContent=c;sel.appendChild(o);}});
  ctr.appendChild(sel);
  var tbtn=document.createElement('button');tbtn.className='dive-table-toggle';tbtn.textContent='数据';
  ctr.appendChild(tbtn);
  if(card.truncated){var tn=document.createElement('span');tn.textContent='图表仅显示前100点';ctr.appendChild(tn);}
  wrap.appendChild(ctr);
  var chel=document.createElement('div');chel.className='dive-chart';wrap.appendChild(chel);
  var tbl=document.createElement('table');tbl.className='dive-table';
  var thead='<thead><tr>'+card.columns.map(function(c){return '<th>'+esc(c)+'</th>';}).join('')+'</tr></thead>';
  var rows=card.rows.map(function(r){return '<tr>'+card.columns.map(function(c){return '<td>'+esc(r[c])+'</td>';}).join('')+'</tr>';}).join('');
  tbl.innerHTML=thead+'<tbody>'+rows+'</tbody>';
  if(card.tableNote){var pn=document.createElement('p');pn.className='dive-note';pn.textContent=card.tableNote;wrap.appendChild(pn);}
  wrap.appendChild(tbl);
  tbtn.onclick=function(){tbl.classList.toggle('open');};
  var chart=echarts.init(chel);
  function draw(filter){
    var idx=card.categories.map(function(_,i){return i;}).filter(function(i){return filter==='__all__'||String(card.categories[i])===filter;});
    if(card.chartType==='pie'){
      var items=idx.map(function(i){return {name:card.categories[i],value:card.series[0].data[i]};});
      chart.setOption({title:{text:card.title,left:'center'},tooltip:{trigger:'item'},legend:{type:'scroll'},series:[{name:card.title,type:'pie',radius:'55%',data:items}]},true);
      return;
    }
    chart.setOption({title:{text:card.title,left:'center'},tooltip:{trigger:'axis'},legend:{data:card.series.map(function(s){return s.name;})},xAxis:{type:'category',data:idx.map(function(i){return card.categories[i];})},yAxis:{type:'value'},series:card.series.map(function(s){return {name:s.name,type:card.chartType,data:idx.map(function(i){return s.data[i];})};})},true);
  }
  sel.onchange=function(){draw(sel.value);};
  draw('__all__');
  window.addEventListener('resize',function(){chart.resize();});
  return wrap;
}
DIVE.cards.forEach(function(card,ci){
  if(DIVE.cards.length>1){
    var t=document.createElement('button');t.className='dive-tab'+(ci===0?' active':'');t.textContent=card.title;
    t.onclick=function(){
      Array.prototype.forEach.call(tabsEl.children,function(x){x.classList.remove('active');});
      t.classList.add('active');
      Array.prototype.forEach.call(cardsEl.children,function(x,i){x.classList.toggle('active',i===ci);});
      window.dispatchEvent(new Event('resize'));
    };
    tabsEl.appendChild(t);
  }
  cardsEl.appendChild(renderCard(card,ci));
});
})();
</script>
</body>
</html>
`)
	return b.String(), nil
}

func (s *diveService) SaveDive(ctx context.Context, title string, cards []interfaces.SaveDiveCardInput, createdBy string) (*interfaces.SavedDive, error) {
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
	html, err := buildDiveBundle(strings.TrimSpace(title), version, saved)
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
