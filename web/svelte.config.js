import adapter from '@sveltejs/adapter-node';

/** @type {import('@sveltejs/kit').Config} */
const config = {
  kit: {
    // The web container runs `node build` and is a plain HTTP app on :3000.
    // Everything is client-rendered (`ssr = false` in src/routes/+layout.js),
    // so adapter-node only has to serve the shell plus the client bundle and
    // hand unknown routes back to the SPA.
    adapter: adapter({
      out: 'build',
      precompress: false
    })
  }
};

export default config;
