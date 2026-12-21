// Type-check from this example after extracting the bound archive.
import {loadChecked, type Frame} from "./build/bound/fairyc.mjs";

const session = await loadChecked();
const version: 2 = session.version;
const first: Frame = session.init(Int32Array.of(10, 20, 8, 8));
const next = session.tickBatch(Int32Array.of(-3, 0), first);
if (next) {
    const positions = session.applyPositions(Int32Array.of(7, 20), next);
    if (positions) console.log(version, positions.copyTo(new Int32Array(4)));
}
const {pages, maxPages} = session.stats();
if (pages < maxPages) session.grow(1);
session.shutdown();
