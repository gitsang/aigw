import { redirect } from '@sveltejs/kit';

// The console landing page used to live at /logs; keep old links working.
export function load() {
  throw redirect(307, '/observability/logs');
}
