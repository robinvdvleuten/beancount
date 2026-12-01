import * as fs from "node:fs";
import * as path from "node:path";
import { type Plugin, defineConfig } from "vite";
import tailwindcss from "@tailwindcss/vite";
import solid from "vite-plugin-solid";
import solidSvg from "vite-plugin-solid-svg";
import type { Metadata } from "./src/types";

const metadataDevValue = {
  version: "dev",
  commitSHA: "local",
  readOnly: false,
  watching: false,
  title: "Beancount",
} satisfies Metadata;

// In production the Go server fills in index.html's metadata on each
// request; the dev server, which serves index.html itself, fills in these.
function devMetadataPlugin(): Plugin {
  return {
    name: "dev-metadata",
    apply: "serve",
    transformIndexHtml: (html) => html.replace("{{ .Metadata }}", JSON.stringify(metadataDevValue)),
  };
}

const outDir = path.resolve(__dirname, "../web/dist");

// Writes back the .gitignore the build empties out of the output directory,
// which keeps the directory, and nothing in it, in git so the Go embed
// compiles before a build.
function keepOutDirPlugin(): Plugin {
  return {
    name: "keep-out-dir",
    apply: "build",
    writeBundle() {
      fs.writeFileSync(path.join(outDir, ".gitignore"), "*\n!.gitignore\n");
    },
  };
}

export default defineConfig({
  plugins: [solid(), solidSvg(), tailwindcss(), devMetadataPlugin(), keepOutDirPlugin()],

  server: {
    proxy: {
      "/api": "http://localhost:8080",
    },
  },

  build: {
    outDir,
    // Each build replaces the last, so the binary embeds only its bundles.
    emptyOutDir: true,
  },
});
