/** Below this, one person more or less would look like a big change. */
const enough = 20;

/** How much more or less it is than before, such as "+30%". Nothing if there is too little to tell. */
export function change(recent: number, before: number | null): string | undefined {
  if (before === null || before < enough) return undefined;
  const percent = Math.round(((recent - before) / before) * 100);
  if (percent === 0) return "±0%";
  return `${percent > 0 ? "+" : "\u2212"}${Math.abs(percent)}%`;
}
