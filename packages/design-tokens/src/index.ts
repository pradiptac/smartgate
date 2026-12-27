/** Colours shared by the web and mobile apps. src/theme.css of web-ui repeats them for CSS. */
export const colors = {
  page: "#f5f1ea",
  /** The page turns warmer towards its lower end. */
  glow: "#f5e6bd",
  card: "#fffcf7",
  /** Text, and what matters most: main buttons and the marks beside headings. */
  ink: "#171412",
  inkSoft: "#3d3730",
  muted: "#5f574c",
  line: "#e5dccd",
  /** The outline of what can be filled in. It has to stand out from the page. */
  edge: "#877d6e",
  /** Links, and what is chosen. */
  accent: "#5b3aa6",
  accentSoft: "#efe6fc",
  /** Pastels for tiles and states. Text on them is ink. */
  sand: "#eecf9f",
  sky: "#a5c3ef",
  lilac: "#c6a5ef",
  peach: "#f0b9a5",
  orchid: "#eea5e7",
  rose: "#eea4b9",
  /** The lanyard, and what waits. */
  strap: "#e6ad48",
  strapSoft: "#fbeed3",
  /** Only for "go" at the gate and for what went well. */
  green: "#1c6a4a",
  greenSoft: "#dff0e4",
  /** Only for "stop" and for what went wrong. */
  danger: "#a8201a",
  dangerSoft: "#fbe4e3",
} as const;
