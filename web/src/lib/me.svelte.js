// "Who are you?": the pilot chosen on this device, per event.
// The callsign is also remembered across events, so the next race day picks it up.
import { load, save } from './storage.js';

export function createMe(slug) {
  let id = $state(load(`gfpv.me.${slug}`));
  let callsign = load('gfpv.callsign');

  return {
    get id() {
      return id;
    },
    /** Pilot id for this event, falling back to the remembered callsign. */
    resolve(model) {
      if (!model) return null;
      if (id != null && model.pilotById.has(id)) return id;
      if (callsign) {
        const want = callsign.toLocaleLowerCase();
        for (const p of model.pilotById.values()) {
          if (p.callsign.toLocaleLowerCase() === want) return p.id;
        }
      }
      return null;
    },
    set(pilot) {
      id = pilot ? pilot.id : null;
      callsign = pilot ? pilot.callsign : null;
      save(`gfpv.me.${slug}`, id);
      save('gfpv.callsign', callsign);
    },
  };
}
