// The Conn brand, drawn as inline SVG so it follows the theme. Colours come
// from classes in app.css (the page's Content-Security-Policy blocks <style>
// inside inline SVG). Both pieces are decorative: the link or heading around
// them carries the accessible name.

/**
 * The mark: three nodes joined by two stitched loops on a formaldehyde
 * tile. Two pieces of work (outer nodes) meeting on one shared subject
 * (the charged centre node).
 */
export function LogoMark({ size = 32, className }: { size?: number; className?: string }) {
  return (
    <svg
      className={["logo-mark", className].filter(Boolean).join(" ")}
      width={size}
      height={size}
      viewBox="0 0 48 48"
      aria-hidden="true"
      focusable="false"
    >
      <rect className="logo-tile" width="48" height="48" rx="12" />
      <path
        className="logo-thread"
        d="M11 24Q17.5 5 24 24Q30.5 43 37 24M11 24Q17.5 43 24 24Q30.5 5 37 24"
      />
      <path className="logo-ticks" d="M15.5 12.5l4 4M15.5 35.5l4-4M28.5 31.5l4 4M28.5 16.5l4-4" />
      <circle className="logo-node" cx="11" cy="24" r="4" />
      <circle className="logo-node" cx="37" cy="24" r="4" />
      <circle className="logo-spark" cx="24" cy="24" r="5.5" />
    </svg>
  );
}

/**
 * The wordmark: "Conn" in one monoline stroke, the "o" carrying a charged
 * node. `stitched` adds the voltage underline and the stitch beneath it,
 * for large sizes only.
 */
export function Wordmark({
  height = 22,
  stitched = false,
  className,
}: {
  height?: number;
  stitched?: boolean;
  className?: string;
}) {
  const viewBox = stitched ? "0 4 164 68" : "0 4 164 52";
  const [, , w, h] = viewBox.split(" ").map(Number) as [number, number, number, number];
  return (
    <svg
      className={["logo-wordmark", className].filter(Boolean).join(" ")}
      height={height}
      width={(height * w) / h}
      viewBox={viewBox}
      aria-hidden="true"
      focusable="false"
    >
      <path
        className="logo-letters"
        d="M37.4 16.1A20 20 0 1 0 37.4 45.9M91 25V51M91 38A13 13 0 0 1 117 38V51M131 25V51M131 38A13 13 0 0 1 157 38V51"
      />
      <circle className="logo-letters" cx="64" cy="38" r="13" />
      <circle className="logo-eye" cx="64" cy="38" r="3.4" />
      {stitched && (
        <>
          <path className="logo-underline" d="M6 64H58" />
          <path
            className="logo-stitch"
            d="M70 64l5-4 5 8 5-8 5 8 5-8 5 8 5-8 5 8 5-8 5 8 5-8 5 8 5-8 5 8 5-8 5 8 5-4"
          />
        </>
      )}
    </svg>
  );
}

/** Mark and wordmark together, as the top bar and sign-in page show them. */
export function Logo({ size = 32, stitched = false }: { size?: number; stitched?: boolean }) {
  return (
    <span className={stitched ? "logo logo-large" : "logo"}>
      <LogoMark size={size} />
      <Wordmark height={stitched ? size * 0.78 : size * 0.62} stitched={stitched} />
    </span>
  );
}
