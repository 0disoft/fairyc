import {execFileSync} from "node:child_process";

export function verifyArchive(archive, objects, profile) {
    const list = (tool,args) => execFileSync(tool,[...args,archive],{encoding:"utf8"})
        .trim().split(/\r?\n/).filter(Boolean);
    const members = list("emar",["t"]);
    if (JSON.stringify(members) !== JSON.stringify(objects)) throw Error("unexpected archive members");
    const expected = [...profile.exports, ...profile.privateDefinitions,
        ...profile.emission.cImports.map(f=>f.symbol)].sort();
    const symbols = list("emnm",["--defined-only","-g","-j"])
        .filter(line=>!objects.some(obj=>line===obj+":")).sort();
    if (JSON.stringify(symbols) !== JSON.stringify(expected))
        throw Error("archive definitions differ from reviewed profile: " + symbols.join(", "));
}
