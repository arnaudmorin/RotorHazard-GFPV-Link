# End-to-end check against a real RotorHazard

This runs RotorHazard 4.5.x with mock nodes. A test plugin (`scenario/`) builds a race day through RHAPI:

1. 16 pilots and a qualifier class with 4 raced heats.
2. An FAI 16 double-elimination bracket from RH's own generator.
3. The current heat set, and bracket Race 1 raced.

GFPV Link pushes to `recorder.py`, which writes every payload to a folder. `check_protocol.py` then checks the payloads against the protocol rules.

```sh
RH=~/dev/github/RotorHazard/src/server
WORK=$(mktemp -d)
python3 -m venv $WORK/venv && $WORK/venv/bin/pip install -r $RH/reqsNonPi.txt
mkdir -p $WORK/data/plugins $WORK/out
ln -s "$PWD/plugin/gfpvlink" $WORK/data/plugins/gfpvlink
cp -r plugin/dev/scenario $WORK/data/plugins/zz_scenario

python3 plugin/dev/recorder.py $WORK/out &                 # fake server on 127.0.0.1:8099
(cd $RH && timeout 50 $WORK/venv/bin/python server.py --data $WORK/data --mock-nodes 4)
kill %1
python3 plugin/dev/check_protocol.py $WORK/out/*.json
```

Expected: 3 snapshots and 3 deltas, all `OK`. The deltas are:
- the live state for heat 5;
- race 1's results with the bracket heats and class;
- the live state for heat 6.

To push to a real server instead of `recorder.py`, set `GFPV_SERVER`, `GFPV_EVENT` and `GFPV_TOKEN` before starting RotorHazard. Use the Event ID and token printed by `php bin/event.php create`.

The server tests can also run against MySQL:
`GFPV_TEST_DSN='mysql:host=…;dbname=…' GFPV_TEST_USER=… GFPV_TEST_PASS=… php server/tests/run.php`. This drops every table in that database, so only use a throwaway database.

Notes:
- `rhapi.db.option_set` does not fire `OPTION_SET` (only the settings page does), so the scenario fires the event itself.
- RH only switches heats when `calc_heat()` says it is safe; otherwise the race director confirms in the UI. The scenario forces the switch.
- Delete `$WORK/data/database.db` between runs.
