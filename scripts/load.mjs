#!/usr/bin/env node
// A raw JSON-RPC client for the local Hewn server: load bursts, and single
// calls the MCP Inspector can't send (docs/stress-test-2026-10-24.md,
// .claude/skills/agent-qa).
//
//   node scripts/load.mjs [burst ...]             the bursts named, in order
//                                                 (default: read write import sustained)
//   node scripts/load.mjs call <tool> ['<json>']  one tools/call, arguments sent as given
//
// Each burst prints n, p50, p95 and max per tool and per outcome. An outcome
// is ok, an error code (invalid_input, conflict, busy, …), a JSON-RPC error
// (rpc -32602), an HTTP status (http 502), or a fetch error (a dropped
// connection, an abort).
//
//   read       200 concurrent get_next_session, then 200 concurrent get_program
//   write      50 concurrent record_workout one-offs
//   import     10 concurrent imports of the 30-week program (about 37 KB, no Demo column)
//   mixed      20 imports racing 40 recaps against session 1 and 40 reads
//   abort      an import aborted after 3 ms, and whether it landed
//   sustained  HEWN_LOAD_WORKERS (60) workers for HEWN_LOAD_SECONDS (15) s; of every
//              five calls one record_workout, one preview_write, three reads
//
// Before the first burst, an account with no active program gets the 30-week
// program, so reads have a session and recaps a movement.
//
// call: a string value "@file:<path>" anywhere in the arguments becomes that
// file's contents, so an argument can be larger than argv allows. The
// arguments need not be an object. Prints the HTTP status and time, then the
// structuredContent (exit 0), TOOL ERROR and the text (exit 1), or what came
// back instead of a result (exit 2).
//
// Every call is the dev account's, and the server limits an account to 60
// calls at once and 10 a second (decision 0051), so at the defaults most of
// a burst is rate_limited. For load numbers, start the server with
// HEWN_RATE_BURST and HEWN_RATE_PER_SECOND raised (say 1000000).
//
// Every write is real: point it at a scratch database. The URL must be a
// loopback address. Environment: HEWN_QA_URL (default
// http://127.0.0.1:8080/mcp), HEWN_QA_ERA (legacy or modern; default legacy),
// HEWN_LOAD_SECONDS, HEWN_LOAD_WORKERS. The token comes from build/dev/token
// and is never printed.
//
// As a module, for a probe of your own (a raw body, other headers):
//   import { rpc, call, outcome } from "./scripts/load.mjs";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

const root = fileURLToPath(new URL("..", import.meta.url));
const url = new URL(process.env.HEWN_QA_URL || "http://127.0.0.1:8080/mcp");
const era = process.env.HEWN_QA_ERA || "legacy";

let token;
function bearer() {
	token ??= fs.readFileSync(path.join(root, "build/dev/token"), "utf8").trim();
	return token;
}
const mask = (s) => (token ? String(s).split(token).join("<token>") : String(s));

let nextId = 1;

// rpc sends one JSON-RPC request and returns {status, text, json, ms}, or
// {status: 0, error, ms} when no HTTP response came back. raw replaces the
// body. In the modern era it adds the 2026-07-28 headers and _meta.
export async function rpc(method, params, { raw, headers = {}, auth = true, signal } = {}) {
	const h = { "Content-Type": "application/json", Accept: "application/json, text/event-stream", ...headers };
	if (auth) h.Authorization = `Bearer ${bearer()}`;
	if (era === "modern" && raw === undefined) {
		h["Mcp-Method"] ??= method;
		h["Mcp-Protocol-Version"] ??= "2026-07-28";
		if (method === "tools/call") h["Mcp-Name"] ??= String(params?.name);
		if (method === "resources/read") h["Mcp-Name"] ??= String(params?.uri);
		params = {
			...params,
			_meta: {
				"io.modelcontextprotocol/protocolVersion": "2026-07-28",
				"io.modelcontextprotocol/clientCapabilities": {},
				"io.modelcontextprotocol/clientInfo": { name: "hewn-load", version: "0" },
				...params?._meta,
			},
		};
	}
	const body = raw ?? JSON.stringify({ jsonrpc: "2.0", id: nextId++, method, params });
	const t0 = performance.now();
	try {
		const res = await fetch(url, { method: "POST", headers: h, body, signal });
		const text = await res.text();
		const ms = performance.now() - t0;
		const sse = text.match(/^data: (.*)$/m);
		let json = null;
		try {
			json = JSON.parse(sse ? sse[1] : text);
		} catch {}
		return { status: res.status, text: mask(text), json, ms };
	} catch (e) {
		const why = e.name === "AbortError" ? "aborted" : `${e.message}${e.cause ? `: ${e.cause.code ?? e.cause.message}` : ""}`;
		return { status: 0, error: mask(why), ms: performance.now() - t0 };
	}
}

export const call = (tool, args, opts) => rpc("tools/call", { name: tool, arguments: args }, opts);

// outcome names what came back: {kind, text}.
export function outcome(r) {
	if (r.status === 0) return { kind: "fetch error", text: r.error };
	if (r.status !== 200) return { kind: `http ${r.status}`, text: r.text };
	if (r.json?.error) return { kind: `rpc ${r.json.error.code}`, text: r.json.error.message };
	const res = r.json?.result;
	if (!res) return { kind: "no result", text: r.text };
	if (!res.isError) return { kind: "ok", text: "" };
	const text = (res.content ?? []).map((c) => c.text ?? "").join("\n");
	return { kind: /^([a-z_]+):/.exec(text)?.[1] ?? "tool error", text };
}

const timed = (tool, args, opts) => call(tool, args, opts).then((r) => ({ tool, r }));
const many = (n, f) => Promise.all(Array.from({ length: n }, (_, i) => f(i)));
const nearestRank = (sorted, p) => sorted[Math.max(0, Math.ceil(sorted.length * p) - 1)];
const ms = (v) => `${v.toFixed(0)}ms`;
const oneLine = (s) => String(s).replace(/\s+/g, " ").trim();

function report(label, results) {
	console.log(`== ${label}`);
	const groups = new Map();
	for (const { tool, r } of results) {
		const o = outcome(r);
		const key = `${tool} ${o.kind}`;
		if (!groups.has(key)) groups.set(key, { tool, kind: o.kind, ms: [], sample: o.text });
		groups.get(key).ms.push(r.ms);
	}
	const rows = [...groups.values()].sort((a, b) => a.tool.localeCompare(b.tool) || (a.kind === "ok" ? -1 : b.kind === "ok" ? 1 : a.kind.localeCompare(b.kind)));
	for (const g of rows) {
		g.ms.sort((a, b) => a - b);
		console.log(`   ${g.tool.padEnd(22)} ${g.kind.padEnd(14)} n=${String(g.ms.length).padEnd(5)} p50=${ms(nearestRank(g.ms, 0.5)).padEnd(8)} p95=${ms(nearestRank(g.ms, 0.95)).padEnd(8)} max=${ms(g.ms.at(-1))}`);
		if (g.kind !== "ok") console.log(`      e.g. ${oneLine(g.sample).slice(0, 160)}`);
	}
}

// The reference program as docs/qa-script.md step 0.3 builds it: the 30
// week files without their Demo column.
function referenceProgram() {
	const dir = path.join(root, "testdata/programs/30-training-weeks");
	const weeks = fs.readdirSync(dir).filter((f) => /^week-\d+\.md$/.test(f)).sort();
	const doc = `# 30 Training Weeks\n\n${weeks.map((f) => fs.readFileSync(path.join(dir, f), "utf8")).join("\n")}`;
	return doc.replace(/^(\|[^|\n]*\|[^|\n]*\|[^|\n]*\|).*$/gm, "$1");
}

const oneOff = (i) => ({ gym: "Home", notes: `load ${i}`, performances: [{ status: "added", movement: { name: "Pull Up" }, sets: [{ value: 5, load: 0 }] }] });
const rotation = (i) =>
	`# Rotation ${i}\n\n## Day 1 — Push\n\n| Exercise | Sets × Reps |\n|---|---|\n| Flat BB Bench Press | 3 × 7–8 |\n\n` +
	`## Day 2 — Pull\n\n| Exercise | Sets × Reps |\n|---|---|\n| Pull Up | 3 × 6 |\n`;
const activeTitle = async () => (await call("get_program", {})).json?.result?.structuredContent?.program?.title ?? null;

const bursts = {
	async read() {
		report("read: 200 concurrent get_next_session", await many(200, () => timed("get_next_session", {})));
		report("read: 200 concurrent get_program", await many(200, () => timed("get_program", {})));
	},
	async write() {
		report("write: 50 concurrent record_workout one-offs", await many(50, (i) => timed("record_workout", oneOff(`w${i}`))));
	},
	async import() {
		const doc = referenceProgram();
		report(`import: 10 concurrent imports of the 30-week program (${(Buffer.byteLength(doc) / 1000).toFixed(0)} KB)`, await many(10, () => timed("import_program", { markdown: doc })));
	},
	async mixed() {
		const doc = referenceProgram();
		const recap = { session: { ordinal: 1 }, gym: "Home", performances: [{ slot: 1, status: "done", sets: [{ value: 8, load: 60 }] }] };
		const jobs = [
			...Array.from({ length: 20 }, (_, i) => timed("import_program", { markdown: i % 2 ? rotation(i) : doc })),
			...Array.from({ length: 40 }, () => timed("record_workout", recap)),
			...Array.from({ length: 40 }, () => timed("get_next_session", {})),
		];
		report("mixed: 20 imports (the 30-week program and a 2-day rotation) racing 40 slot-1-only recaps against session 1, and 40 reads", await Promise.all(jobs));
	},
	async abort() {
		const title = `Aborted import ${Date.now()}`;
		const ac = new AbortController();
		const pending = call("import_program", { markdown: referenceProgram(), title }, { signal: ac.signal });
		setTimeout(() => ac.abort(), 3);
		const r = await pending;
		await new Promise((done) => setTimeout(done, 500));
		const active = await activeTitle();
		console.log(`== abort: an import aborted after 3 ms; the client saw ${outcome(r).kind}; it ${active === title ? "landed" : "did not land"} (active: "${active}")`);
	},
	async sustained() {
		const seconds = Number(process.env.HEWN_LOAD_SECONDS || 15);
		const workers = Number(process.env.HEWN_LOAD_WORKERS || 60);
		const end = Date.now() + seconds * 1000;
		const results = [];
		await many(workers, async (w) => {
			for (let i = 0; Date.now() < end; i++) {
				const job =
					i % 5 === 0 ? timed("record_workout", oneOff(`s${w}-${i}`))
					: i % 5 === 1 ? timed("preview_write", { tool: "record_workout", arguments: oneOff(`p${w}-${i}`) })
					: timed(i % 2 ? "get_next_session" : "list_recent_workouts", {});
				results.push(await job);
			}
		});
		report(`sustained: ${workers} workers for ${seconds} s, ${(results.length / seconds).toFixed(0)} requests a second`, results);
	},
};

const expand = (v) =>
	typeof v === "string" && v.startsWith("@file:") ? fs.readFileSync(v.slice(6), "utf8")
	: Array.isArray(v) ? v.map(expand)
	: v && typeof v === "object" ? Object.fromEntries(Object.entries(v).map(([k, w]) => [k, expand(w)]))
	: v;

async function single(tool, given) {
	let args;
	try {
		args = expand(JSON.parse(given));
	} catch (e) {
		console.error(`load: ${e.message}`);
		return 2;
	}
	const r = await call(tool, args);
	const o = outcome(r);
	console.log(r.status ? `HTTP ${r.status}, ${r.ms.toFixed(0)} ms` : `no HTTP response, ${r.ms.toFixed(0)} ms`);
	if (o.kind === "ok") {
		console.log(JSON.stringify(r.json.result.structuredContent ?? r.json.result.content, null, 1));
		return 0;
	}
	if (r.json?.result?.isError) {
		console.log(`TOOL ERROR\n${o.text}`);
		return 1;
	}
	console.log(`NO RESULT (${o.kind}): ${oneLine(o.text).slice(0, 500)}`);
	return 2;
}

async function main(argv) {
	const usage = `usage: node scripts/load.mjs [${Object.keys(bursts).join("|")} ...] | call <tool> ['<json>']`;
	if (!["127.0.0.1", "localhost", "[::1]"].includes(url.hostname)) {
		console.error(`load: ${url.origin} is not a loopback address; this client is for a local server`);
		return 2;
	}
	try {
		bearer();
	} catch {
		console.error("load: no build/dev/token; run make run-dev");
		return 2;
	}
	if (argv[0] === "call") {
		if (!argv[1]) {
			console.error(usage);
			return 2;
		}
		return single(argv[1], argv[2] ?? "{}");
	}
	const names = argv.length ? argv : ["read", "write", "import", "sustained"];
	const unknown = names.filter((n) => !Object.hasOwn(bursts, n));
	if (unknown.length) {
		console.error(`load: no burst ${unknown.join(", ")}\n${usage}`);
		return 2;
	}
	if ((await activeTitle()) === null) {
		const r = await call("import_program", { markdown: referenceProgram() });
		console.log(`setup: no active program, so the 30-week program was imported: ${outcome(r).kind}`);
	}
	for (const n of names) await bursts[n]();
	return 0;
}

if (process.argv[1] && pathToFileURL(fs.realpathSync(process.argv[1])).href === import.meta.url) {
	process.exitCode = await main(process.argv.slice(2));
}
