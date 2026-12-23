"""Read aggregates only. No user or media data is logged."""
import json,sys,statistics as stats
rows={}
for path in sys.argv[1:]:
    for line in open(path,encoding="utf8"):
        label,app,kind,rate,j,r=json.loads(line)
        rows.setdefault((app,kind,rate,label),[]).append(r)
print("player workload rate build n video firstOverlay firstCPU build99 GPU99 present99 CPU GPU MiB MFdrop seekF seekB tried adopted fixed bad moved bytes skipped anchors bytesPerDraw hz actualSpeed lag99 draws")
for key,items in sorted(rows.items()):
    def get(r):
        return [r['video'],r['first'],r['firstWork'],r['fullWork'][2],r['gpu'][2],r['submit'][2],r['cpu'],r['gpuPct'],r['peakMiB'],r['dropped'],r['forward'],r['back'],r['attempts'],r['adopted'],*r['probe'],r['probe'][3]/max(1,r['frames']-1),r['hz'],r['rate'],r['lag'],r['frames']]
    print(*key,len(items),*['-' if None in x else round(stats.median(x),3) for x in zip(*map(get,items))])
