// Dev: run `next dev` and proxy /api to the Go server (rewrites do not work with a static export).
// Build: static export, copied into backend/internal/webui/dist and served by the Go binary on the same origin.
const api = process.env.MOON_API || "http://127.0.0.1:8787";

/** @type {import('next').NextConfig} */
module.exports =
  process.env.NODE_ENV === "development"
    ? { async rewrites() { return [{ source: "/api/:path*", destination: `${api}/api/:path*` }]; } }
    : { output: "export", trailingSlash: false };
