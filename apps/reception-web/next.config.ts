import path from "node:path";

import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  poweredByHeader: false,
  // Containers get only the files that the app needs. See deploy/web.Dockerfile.
  output: process.env.GATEPASS_CONTAINER ? "standalone" : undefined,
  outputFileTracingRoot: path.join(import.meta.dirname, "../.."),
  transpilePackages: [
    "@gatepass/api-client",
    "@gatepass/language",
    "@gatepass/visits",
    "@gatepass/web-ui",
  ],
  turbopack: {
    root: path.join(import.meta.dirname, "../.."),
    rules: { "*.css": { loaders: ["@tailwindcss/turbopack"], as: "*.css" } },
  },
};

export default nextConfig;
