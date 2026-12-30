import { readFileSync, writeFileSync } from "node:fs";
import { Resvg } from "@resvg/resvg-js";

// The small mark keeps the lightning and the gaps between layers readable in the Windows tray.
const readMark = (name) => readFileSync(new URL("../public/" + name, import.meta.url));
const large = readMark("logo.svg");
const small = readMark("logo-small.svg");
function render(size) {
  const svg = new Resvg(size <= 32 ? small : large, {
    fitTo: { mode: "width", value: size },
  });
  return svg.render().asPng();
}

// ICO directory followed by one lossless PNG per size. The 256px entry uses zero for both dimensions.
const sizes = [16, 20, 24, 32, 40, 48, 64, 96, 128, 256];
const directory = Buffer.alloc(6 + 16 * sizes.length);
directory.writeUInt16LE(1, 2);
directory.writeUInt16LE(sizes.length, 4);
let offset = directory.length;
const images = sizes.map((size, index) => {
  const png = render(size);
  const entry = 6 + index * 16;
  directory[entry] = directory[entry + 1] = size % 256;
  directory.writeUInt16LE(1, entry + 4);
  directory.writeUInt16LE(32, entry + 6);
  directory.writeUInt32LE(png.length, entry + 8);
  directory.writeUInt32LE(offset, entry + 12);
  offset += png.length;
  return png;
});

const build = new URL("../../build/", import.meta.url);
writeFileSync(new URL("appicon.png", build), render(1024));
writeFileSync(new URL("windows/icon.ico", build), Buffer.concat([directory, ...images]));
