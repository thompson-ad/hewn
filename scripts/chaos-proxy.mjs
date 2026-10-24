#!/usr/bin/env node
// A chaos proxy in front of the local Hewn server, for agent QA under
// failure (docs/qa-script.md part 9, .claude/skills/agent-qa).
//
//   node scripts/chaos-proxy.mjs
//   HEWN_QA_URL=http://127.0.0.1:8090/mcp scripts/qa-tool.sh get_profile
//   echo drop-after:record_workout > build/dev/chaos-mode
//
// It listens on CHAOS_LISTEN (default 127.0.0.1:8090) and forwards to
// CHAOS_UPSTREAM (default http://127.0.0.1:8080, the server make run-dev
// starts). The mode is the content of the file CHAOS_FLAG (default
// build/dev/chaos-mode), read on every request, so it changes while the
// proxy runs:
//
//   pass               forward everything; also when the file is missing or empty
//   drop-after:<tool>  forward the next tools/call of <tool> and let the server
//                      answer it (a write commits), then close the client's
//                      connection with no response. The file is reset to pass,
//                      so it drops one call.
//   down               answer every request 502, as a gateway with no upstream
//
// Requests go upstream with their headers as sent, so the caller's
// Authorization header passes through; the proxy never reads the token.
// It logs one line per request (time, mode, status, the JSON-RPC method and
// tool name) and never logs a header or a body.
import fs from "node:fs";
import http from "node:http";
import { fileURLToPath } from "node:url";

const flag = process.env.CHAOS_FLAG || fileURLToPath(new URL("../build/dev/chaos-mode", import.meta.url));
const upstream = new URL(process.env.CHAOS_UPSTREAM || "http://127.0.0.1:8080");
const [host, port] = (process.env.CHAOS_LISTEN || "127.0.0.1:8090").split(/:(?=\d+$)/);

function mode() {
	try {
		return fs.readFileSync(flag, "utf8").trim() || "pass";
	} catch {
		return "pass";
	}
}

const log = (...words) => console.log(new Date().toISOString(), ...words);

http
	.createServer((req, res) => {
		const chunks = [];
		req.on("data", (c) => chunks.push(c));
		req.on("end", () => {
			const body = Buffer.concat(chunks);
			let what = `${req.method} ${req.url}`;
			let tool = "";
			try {
				const msg = JSON.parse(body.toString("utf8"));
				what = msg?.method ?? what;
				if (msg?.method === "tools/call") tool = String(msg.params?.name ?? "");
			} catch {}
			const m = mode();
			if (m === "down") {
				log("down", 502, what, tool);
				res.writeHead(502, { "Content-Type": "text/plain" }).end("Bad Gateway");
				return;
			}
			const drop = m.startsWith("drop-after:") && tool !== "" && m.slice("drop-after:".length) === tool;
			if (m !== "pass" && !m.startsWith("drop-after:")) log(`unknown mode "${m}" in ${flag}; forwarding`);
			const up = http.request(
				{ host: upstream.hostname, port: upstream.port || 80, path: req.url, method: req.method, headers: req.headers },
				(ur) => {
					if (drop) {
						ur.resume();
						ur.on("end", () => {
							fs.writeFileSync(flag, "pass\n");
							log(m, ur.statusCode, what, tool, "DROPPED after the server answered; mode reset to pass");
							req.socket.destroy();
						});
						return;
					}
					log(m, ur.statusCode, what, tool);
					res.writeHead(ur.statusCode, ur.headers);
					ur.pipe(res);
				},
			);
			up.on("error", (e) => {
				log(m, 502, what, tool, `upstream: ${e.code ?? e.message}`);
				if (!res.headersSent) res.writeHead(502, { "Content-Type": "text/plain" });
				res.end("Bad Gateway");
			});
			up.end(body);
		});
	})
	.on("error", (e) => {
		console.error(`chaos-proxy: ${e.message}`);
		process.exit(1);
	})
	.listen(Number(port), host, () => log(`chaos proxy on http://${host}:${port} → ${upstream.origin}; mode file ${flag}`));
