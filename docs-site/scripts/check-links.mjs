import { readdirSync } from 'node:fs';
import { join, relative, sep } from 'node:path';
import { site } from '../src/config/site.mjs';

const dist = join(import.meta.dir, '..', 'dist');
const base = new URL(site.base.replace(/\/$/, '') + '/', site.url);
const files = new Set(readdirSync(dist, { recursive: true, withFileTypes: true })
	.filter((entry) => entry.isFile())
	.map((entry) => relative(dist, join(entry.parentPath, entry.name)).split(sep).join('/')));
const pages = new Map();
const references = [];

for (const file of files) {
	if (!file.endsWith('.html')) continue;
	const ids = new Set();
	pages.set(file, ids);
	const page = new URL(file, base);
	if (page.pathname.endsWith('/index.html')) page.pathname = page.pathname.slice(0, -'index.html'.length);
	const parser = new HTMLRewriter().on('[id]', {
		element(el) { ids.add(el.getAttribute('id')); },
	});
	for (const attr of ['href', 'src']) {
		parser.on(`[${attr}]`, {
			element(el) {
				const target = new URL(el.getAttribute(attr), page);
				if (target.origin === base.origin) references.push({ file, target });
			},
		});
	}
	await parser.transform(new Response(Bun.file(join(dist, file)))).text();
}

const failures = new Set();
let anchors = 0;
for (const { file, target } of references) {
	const fail = (reason) => failures.add(`${file} -> ${target.pathname}${target.hash} (${reason})`);
	if (!target.pathname.startsWith(base.pathname)) {
		fail('outside site base');
		continue;
	}
	let path = decodeURIComponent(target.pathname.slice(base.pathname.length));
	if (!path || path.endsWith('/')) path += 'index.html';
	else if (files.has(path + '/index.html')) path += '/index.html';
	if (!files.has(path)) {
		fail('missing file');
	} else if (target.hash && pages.has(path)) {
		anchors++;
		if (!pages.get(path).has(decodeURIComponent(target.hash.slice(1)))) fail('missing anchor');
	}
}

if (!pages.size || !references.length) throw new Error('No built pages or local references found');
if (failures.size) {
	for (const failure of failures) console.error(failure);
	process.exitCode = 1;
} else {
	console.log(`links ok (${pages.size} pages, ${references.length} local references, ${anchors} anchors)`);
}
