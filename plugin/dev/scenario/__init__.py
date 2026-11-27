"""Test-only plugin: builds a race day through RHAPI so GFPV Link has something to sync."""
import logging
import os
from types import SimpleNamespace as NS

import gevent
from eventmanager import Evt

logger = logging.getLogger("scenario")
CALLSIGNS = ["Vortex", "Kestrel", "Blaze", "Orbit", "Nova", "Riptide", "Falco", "Zenith",
             "Drift", "Pixel", "Havoc", "Spark", "Turbo", "Manta", "Echo", "Glitch"]


def initialize(rhapi):
    db = rhapi.db

    def save_race(heat, class_id, round_id=1):
        """Save a fake race: node n gets slower laps, first crossing is the holeshot."""
        race = db.race_add(round_id, heat.id, class_id, rhapi.race.raceformat.id, 0, "2026-11-27 10:00:00.000")
        for s in db.slots_by_heat(heat.id):
            if not s.pilot_id:
                continue
            n = s.node_index
            t, laps = 0.0, []
            for i, lt in enumerate([2500, 19000 + n * 300 + s.pilot_id * 7, 18800 + n * 250, 19100 + n * 200]):
                t += lt
                laps.append(NS(lap_time_stamp=t, lap_time=lt, lap_time_formatted=str(lt), source=0,
                               deleted=(i == 2 and n == 3), peak_rssi=0))
            db.pilotrun_add(race.id, n, s.pilot_id, "", "", 0, 0, 5658, laps)
        rhapi.events.trigger(Evt.LAPS_SAVE, {"race_id": race.id})
        return race

    def run():
        logger.info("SCENARIO start")
        # Defaults match recorder.py; override to push to a real server.
        db.option_set("gfpvlink_server", os.environ.get("GFPV_SERVER", "http://127.0.0.1:8099"))
        db.option_set("gfpvlink_event", os.environ.get("GFPV_EVENT", "test-ev"))
        db.option_set("gfpvlink_token", os.environ.get("GFPV_TOKEN", "tok-123"))
        db.option_set("gfpvlink_enabled", "1")
        # The settings page fires OPTION_SET; rhapi.db.option_set does not.
        rhapi.events.trigger(Evt.OPTION_SET, {"option": "gfpvlink_enabled", "value": "1"})
        gevent.sleep(2)

        pilots = [db.pilot_add(callsign=c, name=f"Real {c}") for c in CALLSIGNS]
        qual = db.raceclass_add(name="Qualification")
        for h in range(4):
            heat = db.heat_add(name=f"Heat {h + 1}", raceclass=qual.id)
            for n, s in enumerate(db.slots_by_heat(heat.id)[:4]):
                db.slot_alter(s.id, method=0, pilot=pilots[h * 4 + n].id)
            save_race(db.heat_by_id(heat.id), qual.id)
        logger.info("SCENARIO qualifier raced")
        gevent.sleep(2)

        bracket = rhapi.heatgen.generate("Regulation_bracket__double_elimination",
                                         {"standard": "fai16", "input_class": qual.id})
        logger.info("SCENARIO bracket generated: class %s", bracket)
        gevent.sleep(2)

        bheats = sorted(db.heats_by_class(bracket), key=lambda h: h.id)
        rhapi._racecontext.race.set_heat(bheats[0].id, force=True)  # as if the RD confirmed in the UI
        logger.info("SCENARIO current heat -> %s", bheats[0].id)
        gevent.sleep(2)

        save_race(db.heat_by_id(bheats[0].id), bracket)
        logger.info("SCENARIO bracket race 1 saved")
        gevent.sleep(2)
        rhapi._racecontext.race.set_heat(bheats[1].id, force=True)
        gevent.sleep(3)
        logger.info("SCENARIO done")

    rhapi.events.on(Evt.STARTUP, lambda args: gevent.spawn_later(3, run), priority=900, name="zz_scenario")
