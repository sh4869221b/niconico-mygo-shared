"""Run in the shared checkout with the path to a compiled build44 overlay."""
import json,sys,subprocess
from pathlib import Path
overlay=Path(sys.argv[1]).resolve()
files=json.loads(overlay.read_text())["Replace"]
keep={"overlay.go","text_label.go","scene.go","gpu.go"}
tests={k:v for k,v in files.items() if Path(k).name in keep}
tests[str(Path.cwd()/"danmaku/command_replay_test.go")]=str(Path(__file__).resolve().with_name('equality44.go.in'))
out=overlay.with_name('command.json')
out.write_text(json.dumps({"Replace":tests}))
subprocess.run(["go","test","-count=1","-v","-run","TestCommandReplay","-overlay",out,"./danmaku",*sys.argv[2:]],check=True)
