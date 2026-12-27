import { QRCodeSVG } from "qrcode.react";
import { forwardRef } from "react";

/** The URL a QR code encodes: the short link with ?qr=1, so scans show up as their own trigger in analytics. */
export function qrValue(url: string): string {
  return url + (url.includes("?") ? "&" : "?") + "qr=1";
}

/** The Tern mark (components/brand/logo.tsx) as a data URL, for the middle of the code. */
const MARK =
  "data:image/svg+xml;utf8," +
  encodeURIComponent(
    '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 128 128"><rect width="128" height="128" rx="28" fill="#e8553a"/><g fill="#ffffff" transform="translate(0 -3)"><path d="M16 30 L64 44 L112 30 L100 50 L64 60 L28 50 Z"/><path d="M55 56 H73 V106 L64 95 L55 106 Z"/></g></svg>',
  );

/** Colors a QR code can be drawn in: all dark enough on white for phone cameras to read. */
export const QR_COLORS = ["#0d110f", "#b8381f", "#1d4ed8", "#166534", "#6b21a8"] as const;

type Props = {
  url: string;
  size?: number;
  title?: string;
  /** The Tern mark in the middle. On by default. */
  logo?: boolean;
  color?: string;
};

/**
 * A real, scannable QR code for a short URL. With the logo it uses the
 * highest error correction (H, 30%), so the modules under the mark can be
 * left out and the code still reads.
 */
export const LinkQr = forwardRef<SVGSVGElement, Props>(function LinkQr({ url, size = 176, title, logo = true, color = QR_COLORS[0] }, ref) {
  const mark = Math.round(size * 0.22);
  return (
    <QRCodeSVG
      ref={ref}
      value={qrValue(url)}
      size={size}
      level={logo ? "H" : "M"}
      marginSize={0}
      bgColor="#ffffff"
      fgColor={color}
      title={title}
      imageSettings={logo ? { src: MARK, height: mark, width: mark, excavate: true } : undefined}
    />
  );
});
