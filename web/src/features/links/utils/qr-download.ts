/** Saves the QR code's <svg> as a file, as SVG or as a PNG drawn from it. */
export async function downloadQr(svg: SVGSVGElement, name: string, format: "svg" | "png") {
  const xml = new XMLSerializer().serializeToString(svg);
  const svgUrl = URL.createObjectURL(new Blob([xml], { type: "image/svg+xml" }));
  try {
    if (format === "svg") return save(svgUrl, `${name}.svg`);

    const img = new Image();
    img.src = svgUrl;
    await img.decode();
    const size = 1024; // big enough to print
    const canvas = document.createElement("canvas");
    canvas.width = canvas.height = size;
    const ctx = canvas.getContext("2d");
    if (!ctx) return;
    ctx.fillStyle = "#ffffff";
    ctx.fillRect(0, 0, size, size);
    ctx.drawImage(img, 0, 0, size, size);
    const png = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, "image/png"));
    if (png) {
      const pngUrl = URL.createObjectURL(png);
      save(pngUrl, `${name}.png`);
      URL.revokeObjectURL(pngUrl);
    }
  } finally {
    URL.revokeObjectURL(svgUrl);
  }
}

function save(url: string, filename: string) {
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  a.click();
}
