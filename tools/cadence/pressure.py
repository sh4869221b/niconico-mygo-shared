"""Instrument a temporary source overlay to explain timing changes. Single-threaded synthetic workload."""
from pathlib import Path
import sys,json
h=Path(__file__).resolve().parent
root=Path(sys.argv[1]).resolve()
p=Path(sys.argv[2]).resolve()
p.mkdir(parents=True,exist_ok=True)
files={}
def put(name,s):
 path=p/Path(name).name
 assert not path.exists() or path.parent==p
 path.write_text(s,encoding='utf-8')
 files[str(root/name)]=str(path)
def replace(name,*changes,extra=''):
 s=(root/name).read_text(encoding='utf-8')
 for old,new in changes:
  assert s.count(old)==1,(name,old)
  s=s.replace(old,new)
 put(name,s+extra)
replace('mygo/ui/text_label.go',
 ('params := text.Params{Text: content, Style: font.style(), KeepSpaces: true}','text.Probe[0]++;params := text.Params{Text: content, Style: font.style(), KeepSpaces: true}'),
 ('if !labels.paintCachedLabel(l, r, fill, stroke) {','if !labels.paintCachedLabel(l, r, fill, stroke) { text.Probe[1]++;'),
 ('if labels.replay(repeated, stamp) {','if labels.replay(repeated, stamp) { text.Probe[2]++;'),
 ('return p.rt.text.Layout(params)','text.Probe[16]++;return p.rt.text.Layout(params)'),
 ('if join {\n\t\trun :=','if join {text.Probe[17]++;\n\t\trun :='),
 extra='\nfunc TakeProbe() [24]int { p:=text.Probe;text.Probe=[24]int{};return p }\n')
replace('mygo/internal/text/label.go',
 ('out := dst[:0]','Probe[3]++;out := dst[:0]'),
 ('if edge == nil {','if edge == nil { Probe[4]++;'),
 ('if e == nil {','if e == nil { Probe[5]++;'),
 ('if len(out) == len(dst) {','if len(out) == len(dst) { Probe[20]++;'),
 extra='\nvar Probe [24]int\n')
replace('mygo/internal/text/raster.go',
 ('\te := s.glyphs[key]\n\tif e == nil {','\tProbe[6]++;e := s.glyphs[key]\n\tif e == nil { Probe[8]++;'),
 ('if _, out := s.outGlyphs[key]; out {','if _, out := s.outGlyphs[key]; out {Probe[7]++;'),
 ('if !restored {','if restored {Probe[10]++};if !restored {'),
 ('s.full[i] = true','Probe[11]++;s.full[i] = true'),
 ('s.makeRoom(color, s.want[i], s.wantSize[i], s.rooms > 1)','Probe[12]++;s.makeRoom(color, s.want[i], s.wantSize[i], s.rooms > 1)'),
 ('s.MaskAtlas.ResetTransient()','Probe[13]=len(s.glyphs);Probe[14]=s.MaskAtlas.W;Probe[15]=s.ColorAtlas.W;Probe[18]++;s.MaskAtlas.ResetTransient()'),
 ('edge := s.glyphs[key]','Probe[19]++;edge := s.glyphs[key]'),
 ('if hint.key == key {','if hint.key == key { Probe[21]++;'),
 ('if g, ok := s.transient[key]; ok {','if g, ok := s.transient[key]; ok {Probe[22]++;'))
replace('mygo/internal/text/label_phases.go',
 ('b := s.engine().glyph(key.font','Probe[9]++;b := s.engine().glyph(key.font'))
replace('danmaku/overlay.go',('import (','import (\n"time"'),('labels := d.labels.Painter(p)','ts:=time.Now();defer func(){paintNS+=time.Since(ts).Nanoseconds()}();labels := d.labels.Painter(p)'),extra='\nvar paintNS int64\n')
test=(Path(sys.argv[3]) if len(sys.argv)>3 else h/'direct.go.in').read_text(encoding='utf-8')
test=test.replace('if frame < 60 {','sample:=ui.TakeProbe();fmt.Println("PROBE",spec,frame,ms,len(f.Glyphs),cap(f.Glyphs),f.MaskAtlas.Generation(),f.MaskAtlas.Version(),elapsed.Nanoseconds(),paintNS,sample);paintNS=0;if frame < 60 {')
test=test.replace('case "five":','case "noblank":body="弾幕000"+strconv.Itoa(i%5)\ncase "ascii": body="AB 000"+strconv.Itoa(i%5)\ncase "oneof":body="弾幕 0000"\ncase "still":body="弾幕 000"+strconv.Itoa(i%5)\ncase "five":')
test=test.replace('start := qpc()', 'if kind=="still"{ms=4100};start := qpc()')
put('danmaku/direct_test.go',test)
(p/'motion.json').write_text(json.dumps({'Replace':files}))
