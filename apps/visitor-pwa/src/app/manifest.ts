import type { MetadataRoute } from "next";

export default function manifest(): MetadataRoute.Manifest {
  return {
    name: "GatePass",
    short_name: "GatePass",
    description: "Your visit and your gate pass",
    start_url: "/",
    display: "standalone",
    background_color: "#f1f5f4",
    theme_color: "#f1f5f4",
    icons: [{ src: "/icon.svg", sizes: "any", type: "image/svg+xml" }],
  };
}
