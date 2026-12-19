"""After repeat-player: count recovery passes and label work in the two actual player views."""
from pathlib import Path
import sys,json
root,work=[Path(a).resolve()for a in sys.argv[1:3]]
def patch(file,old,new):
    src=file.read_text(encoding='utf-8')
    assert src.count(old)==1,(file,old)
    file.write_text(src.replace(old,new),encoding='utf-8')
# Added to temporary UI builds only. One recorder/window per process.
probe=work/'probe.go'
patch(probe,'if !labels.paintCachedLabel(l, r, fill, stroke) {','if !labels.paintCachedLabel(l, r, fill, stroke) { LabelCosts[0]++;')
with probe.open('a',encoding='utf-8') as f:
    f.write("""
var LabelCosts [7]int
func TakeLabelCosts() [7]int {p:=LabelCosts;LabelCosts=[7]int{};return p}
""")
text=work/'countGlyphs.go'
text.write_text("""package text
func(s *System) AtlasCounts()(int,int,int){
 s.mu.Lock()
 defer s.mu.Unlock()
 return len(s.outGlyphs),s.MaskAtlas.W,s.ColorAtlas.W
}
""",encoding='utf-8')
for filename in ['entry-overlay.json','overlay.json']:
    f=work/filename
    cfg=json.loads(f.read_text())
    cfg['Replace'][str(root/'mygo/internal/text/countGlyphs.go')]=str(text)
    rt=root/'mygo/ui/runtime.go'
    if str(rt) in cfg['Replace']:
        path=Path(cfg['Replace'][str(rt)])
    else:
        path=work/'entry-runtime.go'
        path.write_text(rt.read_text(encoding='utf-8'),encoding='utf-8')
        cfg['Replace'][str(rt)]=str(path)
    patch(path,'rt.text.MakeRoom()',"""count,mask,color:=rt.text.AtlasCounts()
 LabelCosts[1]++
 LabelCosts[2]+=count
 LabelCosts[3],LabelCosts[4]=mask,color
 rt.text.MakeRoom()
 _,LabelCosts[5],LabelCosts[6]=rt.text.AtlasCounts()""")
    f.write_text(json.dumps(cfg))
f=work/'player_test.go'
patch(f,'Stage int; GlyphCapacity,FlowHits,FixedHits int;', 'Stage int; Cost [7]int; GlyphCapacity,FlowHits,FixedHits int;')
patch(f,'last.FlowHits=ui.RepeatScrolling;', 'last.Cost=ui.TakeLabelCosts();last.FlowHits=ui.RepeatScrolling;')
f=work/'entry_test.go'
patch(f,'var measures [][4]int64', 'var measures [][4]int64;var costs [][7]int')
patch(f,'nsStart:=int64(i*rate*1000/60)','m:=ui.TakeLabelCosts(); nsStart:=int64(i*rate*1000/60)')
patch(f,'measures=append(measures,','costs=append(costs,m);measures=append(measures,')
patch(f,'"Timing":measures','"Timing":measures,"Cost":costs,"ColorWidth":recWidth')
patch(f,'var totals [4]int', 'var totals [4]int;var recWidth int')
patch(f,'m:=ui.TakeLabelCosts();', 'if f.ColorAtlas!=nil{recWidth=f.ColorAtlas.W};m:=ui.TakeLabelCosts();')
