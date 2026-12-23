import { QRCodeSVG } from "qrcode.react";
import { forwardRef } from "react";

/** A real, scannable QR code for a short URL. */
export const LinkQr = forwardRef<SVGSVGElement, { url: string; size?: number; title?: string }>(function LinkQr(
  { url, size = 176, title },
  ref,
) {
  return (
    <QRCodeSVG
      ref={ref}
      value={url}
      size={size}
      level="M"
      marginSize={0}
      bgColor="#ffffff"
      fgColor="#0d110f"
      title={title}
    />
  );
});
