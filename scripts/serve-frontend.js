// Servidor estático deliberadamente pequeno para o modo real do frontend.
// Não aceita caminhos fora de frontend/ e não requer dependências externas.
import { createReadStream, existsSync, statSync } from "node:fs";
import { createServer } from "node:http";
import { dirname, extname, join, normalize } from "node:path";
import { fileURLToPath } from "node:url";

const root = normalize(join(dirname(fileURLToPath(import.meta.url)), "..", "frontend"));
const types = {
  ".html": "text/html; charset=utf-8",
  ".js": "text/javascript; charset=utf-8",
  ".css": "text/css; charset=utf-8",
};

createServer((req, res) => {
  const path = new URL(req.url || "/", "http://localhost").pathname;
  const relative = path === "/" ? "index.html" : decodeURIComponent(path).replace(/^[/\\]+/, "");
  const file = normalize(join(root, relative));
  if (!file.startsWith(root) || !existsSync(file) || !statSync(file).isFile()) {
    res.writeHead(404, { "Content-Type": "text/plain; charset=utf-8" });
    res.end("Não encontrado");
    return;
  }
  const headers = { "Content-Type": types[extname(file)] || "application/octet-stream" };
  headers["Cache-Control"] = "no-store";
  res.writeHead(200, headers);
  createReadStream(file).pipe(res);
}).listen(8080, () => console.log("Frontend real em http://localhost:8080"));
