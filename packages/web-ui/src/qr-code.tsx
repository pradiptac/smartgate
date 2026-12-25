import QRCode from "qrcode";

/** A code to scan from the screen: black on white, with the margin that scanners need. */
export function QrCode({
  text,
  label,
  className = "",
}: {
  text: string;
  label: string;
  className?: string;
}) {
  const { size, data } = QRCode.create(text).modules;
  let path = "";
  data.forEach((dark, i) => {
    if (dark) path += `M${i % size} ${Math.floor(i / size)}h1v1h-1z`;
  });
  return (
    <svg
      role="img"
      aria-label={label}
      viewBox={`-4 -4 ${size + 8} ${size + 8}`}
      shapeRendering="crispEdges"
      className={`bg-card ${className}`}
    >
      <path d={path} fill="#000" />
    </svg>
  );
}
