// Production web bundles must not ship the QA seed database or the API
// snapshot: the snapshot contains every demo account credential. The QA
// flavour (VITE_OFFLINE_DEMO=1) is the only one that needs them.
import { rmSync } from 'node:fs';
import { join } from 'node:path';

if (process.env.VITE_OFFLINE_DEMO === '1') process.exit(0);
for (const file of ['j3-demo.db', 'j3-demo-data.json']) {
  rmSync(join('build', file), { force: true });
}
