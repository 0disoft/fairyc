import {createServer} from "node:http";
import {readFile} from "node:fs/promises";

const types = new Map([
    ["/", "text/html; charset=utf-8"], ["/fairyc.wasm", "application/wasm"],
    ["/sprite.wgsl", "text/plain"], ["/fairyc.mjs", "text/javascript"],
    ["/renderer.mjs", "text/javascript"], ["/verify.mjs", "text/javascript"]
]);
createServer(async ({url}, response) => {
    if (!types.has(url)) return response.writeHead(404).end();
    try {
        const name = url === "/" ? "/index.html" : url;
        const bytes = await readFile(new URL("./build/site" + name, import.meta.url));
        response.writeHead(200, {"Content-Type": types.get(url), "Cache-Control": "no-store"}).end(bytes);
    } catch {
        response.writeHead(404).end("Run build.sh first");
    }
}).listen(8080, "127.0.0.1", () => console.log("http://127.0.0.1:8080/"));
