// Serves the web build of a mobile app for the tests, with the API behind the same origin:
// node e2e/serve-app.mjs <folder> <port>
import { createReadStream } from "node:fs";
import { stat } from "node:fs/promises";
import { createServer, request as forward } from "node:http";
import path from "node:path";

const [folder, port] = process.argv.slice(2);
const root = path.resolve(folder);
const types = {
  ".html": "text/html",
  ".js": "text/javascript",
  ".css": "text/css",
  ".json": "application/json",
  ".ttf": "font/ttf",
  ".png": "image/png",
  ".ico": "image/x-icon",
};

createServer(async (request, response) => {
  const { pathname } = new URL(request.url, "http://localhost");
  if (pathname.startsWith("/api/")) {
    const { method, headers, url } = request;
    const call = forward(
      { host: "127.0.0.1", port: 8080, path: url, method, headers },
      (answer) => {
        response.writeHead(answer.statusCode, answer.headers);
        answer.pipe(response);
      },
    );
    call.on("error", () => response.writeHead(502).end());
    request.pipe(call);
    return;
  }
  let file = path.join(root, path.normalize(decodeURIComponent(pathname)));
  const found = file.startsWith(root) && (await stat(file).catch(() => undefined))?.isFile();
  // The app finds its own way for every address that is not a file.
  if (!found) file = path.join(root, "index.html");
  response.setHeader("Content-Type", types[path.extname(file)] ?? "application/octet-stream");
  createReadStream(file).pipe(response);
}).listen(Number(port), "127.0.0.1", () => console.log(`Serving ${folder} on ${port}`));
