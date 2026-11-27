// A shared clock ticking every second, for "updated 3s ago" style labels.
let now = $state(Date.now());
setInterval(() => (now = Date.now()), 1000);

export const clock = {
  get now() {
    return now;
  },
};
