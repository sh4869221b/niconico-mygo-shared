"""Inject only a synthetic input list into the same released viewer and stream."""
from pathlib import Path
import sys
p=Path(sys.argv[1])/'player_test.go'
s=p.read_text(encoding='utf-8')
old='messages:=rows(os.Args[3]); cues:=makeDanmakuCues(messages)'
assert s.count(old)==1
new="""
 count, tail := 640,1
 switch os.Args[3]{
 case "E":count=40
 case "A":count=160
 case "B":
 case "C":tail=16
 default:panic("caption input")
 }
 messages:=make([]timedComment,0,count+tail)
 for j:=range count{
   messages=append(messages,timedComment{Body:fmt.Sprintf("弾幕 %04d",j%5),VposMs:2100,Commands:[]string{[]string{"ue","shita"}[j%2]}})
 }
 messages=append(messages,timedComment{Body:"ABC",VposMs:3200,Commands:[]string{"#39c17f"}})
 for j:=1;j<tail;j++{
   messages=append(messages,timedComment{Body:fmt.Sprintf("後続%02d",j),VposMs:3200+int64(j)})
 }
 cues:=makeDanmakuCues(messages)
"""
p.write_text(s.replace(old,new),encoding='utf-8')
