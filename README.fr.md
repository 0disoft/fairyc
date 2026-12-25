# Fairy C

[English](README.md) | [한국어](README.ko.md) | [Español](README.es.md) | [中文](README.zh.md) | **Français** | [हिन्दी](README.hi.md)

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/brand/fairyc-logo-horizontal-dark-v2.png">
    <img src="assets/brand/fairyc-logo-horizontal-v1.png" alt="Fairy C — une fée chat tenant un médaillon C turquoise" width="540">
  </picture>
</p>

Fairy C (`.fy`) est un langage de programmation système natif expérimental conçu pour produire de petits exécutables et bibliothèques nécessitant un contrôle prévisible de la propriété mémoire et du coût des appels C, sans ramasse-miettes ni runtime lourd. Le compilateur `fairyc` publié (`v4.38.0`) est un prototype Stage 0 écrit en Go qui abaisse les programmes vérifiés vers C11 et génère des binaires natifs avec la chaîne d'outils C du système.

**v4.38.0 couvre uniquement le compilateur et le serveur LSP.** La vérification indépendante par un opérateur est incomplète. La [revue de transition de Brownie](VALIDATION.md#brownie-transition-review) reste en attente.

[Documentation](docs-site/src/content/docs/en/index.md) ·
[Référence du langage](docs/development/source-of-truth-language-and-backend.md) ·
[Contrat CLI](docs/cli/stable-cli-contract-v0.md) ·
[Versions](https://github.com/0disoft/fairyc/releases)

> [!WARNING]
> Il n'est pas recommandé d'utiliser Fairy C pour des projets critiques avant `v7.7.0`.
> À la sortie de `v7.0.0`, toutes les versions précédentes et leurs dépendances aval seront supprimées.

## Objectifs de conception

Fairy C vise à rester pratique pour la programmation système avec les priorités suivantes (voir [Product Brief](docs/product/00-product-brief.md)) :

- **Binaires petits et prévisibles** : sans ramasse-miettes ni runtime lourd obligatoire ; l'allocation et la libération (`resource`/`drop`) restent explicites dans le code.
- **Boucle édition-vérification-compilation rapide** : accélérer l'itération grâce à `fairyc check` et à la réutilisation vérifiée du MIR, des objets/images natifs et des liens Wasm.
- **Artefacts de compilation bornés** : éviter l'accumulation de gros dossiers intermédiaires comme `target/` en Rust afin de garder des sorties et des caches compacts (voir [Empreinte de compilation](#empreinte-de-compilation)).
- **Adapté à l'embarqué et au bas niveau** : disposition mémoire prévisible, interopérabilité `extern C` directe, cibles bare-metal comme `riscv64-none-elf` et profils de bibliothèque `wasm32` pour les environnements contraints.
- **Contrôles de sûreté cohérents** : ne jamais désactiver silencieusement les traps de dépassement d'entier ou de bornes en mode release.

*(Ce sont des objectifs de conception. La couverture réelle de Stage 0 et les limites de mesure figurent dans [Empreinte de compilation](#empreinte-de-compilation) et [État et documentation](#état-et-documentation).)*

## En un coup d'œil

- **Propriété explicite des ressources** : les types `resource` embarquent des blocs `drop { ... }` exécutés automatiquement lorsqu'une valeur active sort de portée, sans dépendre de paires manuelles `free()`.
- **Vérification d'emprunts à la compilation** : accordez un accès en lecture seule (`view T`) ou mutable exclusif (`edit T`) sans conflits de mutation ni références pendantes.
- **Arithmétique vérifiée et erreurs explicites** : les débordements d'entiers, divisions par zéro et accès hors limites déclenchent un trap au lieu d'envelopper silencieusement, et `result[T, E]` impose un traitement explicite ou une propagation via `try`. L'arithmétique `f32` (binary32) et les conversions vérifiées sont aussi prises en charge (`v3.12`–`v3.14`).
- **Étiquettes de capacités explicites** : les fonctions déclarent leurs effets de bord tels que `@effects(console)` ou `@effects(filesystem)` dans leur signature.
- **Frontières ABI C vérifiées** : appelez des API C existantes avec les contrats de propriété `extern C` (`@ffi_release`, `borrow`, `consume`, `retain`, `out owned`), ou exportez des fonctions Fairy C en bibliothèque statique et en-tête C via `fairyc build-lib`.
- Les [opérations mémoire natives](docs/language/0005-surface-syntax-v0.md#native-memory-operations) couvrent les pointeurs bruts, SIMD et l’assembleur en ligne sous Linux x86-64. En code `unsafe`, vous garantissez les limites et la durée de vie des pointeurs bruts. Les contrôles de propriété et d’emprunt restent actifs.

Le compilateur Go Stage 0 prend en charge C11, un backend natif LLVM pour des cibles Linux sélectionnées et une cible expérimentale de bibliothèque WebAssembly pour navigateur `wasm32-unknown-emscripten` (`v3.5`–`v4.38`, incluant `Frames v2` et la parité navigateur en langage 24). Utilisez `fairyc capabilities --matrix --json` pour consulter la prise en charge des vecteurs fixes.

[Fairy C · fairyc-language/23 · SDK 2.2.0](docs/language/0030-public-boundaries.md) · [contrats d'exécution langage 24](docs/language/0031-execution-contracts.md) (optionnel) · [`std.scratch`](docs/language/0032-fixed-scratch.md) · [`std.engine`](docs/language/0033-engine-math.md) ([référence langage 22](docs/language/0021-language-sdk.md))

```fairyc
use std.bytes
use std.io

@effects(console)
greet() -> i32 fails bytes.BufferError {
    var buf := try bytes.with_capacity(64)
    _: usize = try bytes.append(edit buf, b"Hello, Fairy C!\n")
    data := bytes.view(view buf)
    written := io.write_bytes(data) catch err {
        return 1
    }
    return 0
}

@effects(console)
main() -> i32 {
    code := greet() catch err {
        return 1
    }
    return code
}
```

*(Note : `buf` est une ressource `bytes.Buffer` et est automatiquement libérée au retour de `greet()`.)*

<a id="human-quickstart"></a>
## Démarrage rapide

### Installation

<!-- published-release:start -->
Téléchargez la [version v4.38.0 et ses fichiers SHA-256](docs/ops/release.md#published-linux-and-windows-amd64-release) pour Linux GNU AMD64 ou Windows AMD64. Vérifiez l'archive avant extraction, conservez les fichiers de licence avec les exécutables et exécutez `fairyc --release-version` pour confirmer la version installée.
<!-- published-release:end -->

Les binaires précompilés `fairyc` et `fairyc-lsp` ne nécessitent ni Go ni Bun à l'exécution :

- **Windows (amd64)** : installez [C++ Build Tools](https://learn.microsoft.com/en-us/cpp/overview/acquire-msvc) (charge de travail *Développement Desktop en C++*) pour la compilation et les tests natifs. WSL2 n'est pas requis.
- **Linux (GNU amd64)** : installez GCC (recommandé) ou Clang pour les compilations natives (voir l'[exemple Task Manager CLI](examples/task_manager_cli/README.md)).
- **Depuis les sources (`v4.38.0`)** : voir [Compiler le compilateur sous Windows](DEVELOPMENT.md#building-the-windows-compiler-binary) ou [Contribuer](CONTRIBUTING.md).

Exécutez `fairyc doctor` pour vérifier la détection de la chaîne d'outils C hôte, ou suivez le [guide de test d'installation](docs/ops/release.md#local-installation-smoke). La vérification du code source (`fairyc check`) fonctionne même sans chaîne d'outils C installée.

### Créer, vérifier, tester et exécuter

`fairyc new` crée un paquet de démarrage (`fairy.toml`, `src/main.fy`, `tests/main.fy`, `README.md`, `.gitignore`) avec `v3` (`fairyc-language/23`) par défaut sans écraser les répertoires existants :

```text
fairyc new hello-fairy --uid example.hello-fairy
cd hello-fairy
fairyc check
fairyc lock
fairyc check --locked
fairyc test --locked
fairyc run
```

Sous Windows AMD64 (Visual Studio 2022 17.11 ou version ultérieure) et Linux AMD64 GCC, lancez `fairyc prepare --all` pour créer les [verrous natifs de compilation et d'exécution](docs/cli/command-contract.md#stable-build-policy) avant d'utiliser `fairyc build --locked` ou `fairyc run --locked` (ajoutez `--dry-run --json` pour prévisualiser les changements sans écrire le verrou).

Pour un projet en langage 20, commencez par `fairyc migrate --plan`. Pour un projet en langage 22, exécutez `fairyc migrate --from 2 --to 3 --check --json` afin d'inspecter les différences de contrat vérifiées avant `--write`. Pour activer les [contrats d'exécution langage 24](docs/language/0031-execution-contracts.md), passez `--template v4` à `fairyc new`, ou exécutez `fairyc migrate --from 3 --to 4 --check --json` (et vérifiez les ajouts de coûts publics avec `--plan-effects --json` avant `--write --accept-effects <sha256>`). Exécutez toujours `fairyc lock` avant `check --locked`. Voir le [guide de migration vers le langage 21](docs/adr/0577-language-21-ownership-and-explicit-locks.md) et les [frontières publiques du langage 23](docs/language/0030-public-boundaries.md). Exécutez `fairyc test --list --json` pour inspecter les identifiants de test, ou `--native` pour compiler et exécuter chaque test en tant que binaire natif isolé.

Utilisez `fairyc doctor --workspace --json` pour inspecter les sources, la chaîne d'outils, le cache et l'état hors ligne. Les [compilations vérifiées](docs/adr/0586-reviewed-build-evidence.md) enregistrent les entrées natives sans modifier le verrou des sources approuvé.

## Commandes CLI

| Commande | Rôle |
| --- | --- |
| `fairyc new <name> --uid <uid> [--template <console\|v1\|v2\|v3\|v4\|win32>]` | Crée un paquet de démarrage console (`v3` / langage 23 par défaut, `v4` optionnel pour le langage 24, `v2` pour le langage 22, `v1` pour le langage 21) ou bureau Win32 |
| `fairyc check [--locked]` | Vérifie la syntaxe, les types, les emprunts et les effets sans modifier `fairy.lock` |
| `fairyc check --locked --cache` | [Réutilise le MIR vérifié entre modifications de paquets et de modules](docs/adr/0581-module-and-nominal-mir-reuse.md) |
| `fairyc effects --json [--trace]` | Inspecte les coûts des [contrats d'exécution langage 24](docs/language/0031-execution-contracts.md) (`alloc`, `wait`, `device`, `submit`) et les traces `E7103` |
| `fairyc prepare [--host-library] [--release \| --all] [--dry-run] [--json]` | [Prépare les verrous natifs de compilation, d'exécution ou de bibliothèque hôte Linux](docs/cli/command-contract.md#workspace-preparation) sous Linux AMD64 GCC et Windows AMD64 MSVC |
| `fairyc lock [--native]` | Enregistre les sources et les entrées natives facultatives dans `fairy.lock` |
| `fairyc package-bundle export --v2 [--mixed-modules]` / `verify` / `import` / `build` | [Vérifie les signataires scopés, réutilise les paquets ou modules indépendants optionnels et enregistre les preuves](docs/adr/0585-signed-package-bundles-v2.md) |
| `fairyc package-bundle export` / `import` | [Transfère hors ligne les enregistrements signés du cache de paquets](docs/adr/0579-package-reuse-and-signed-bundles.md) |
| `fairyc bind <header.h> --review \| --suggest-contracts \| --compare-header <base.h>` | Inspecte les en-têtes C, vérifie les liaisons ABI par cible, compare les mises à jour d'en-têtes et suggère des contrats de handles |
| `fairyc ffi-check <module> --header <header>` | [Vérifie les déclarations d'adaptateurs C](docs/adr/0582-ffi-contract-and-header-checks.md) et les rapports de propriété |
| `fairyc ffi-wrap <module> [--results [--review <report.json>]] [--check <header>]` | Génère ou vérifie les assistants de propriété C11 et les résultats de handles conscients des échecs |
| `fairyc ownership-diff --contracts <dir> [candidate]` / `--callers` | Examine les contrats de propriété `v7` du langage 23 et la compatibilité par appelant |
| `fairyc ownership-diff --templates <before> <after>` | Compare les [signatures génériques et origines de retour](docs/adr/0584-generic-reuse-and-contract-review.md) |
| `fairyc ownership-diff <before> <after>` | Compare les [contrats publics de propriété](docs/adr/0578-dependent-resources-and-ownership-review.md) entre deux espaces de travail |
| `fairyc fmt --check [--workspace \| <file.fy>]` / `fairyc fix --preview` | Vérifie le formatage ou prévisualise les corrections automatiques |
| `fairyc migrate --from 3 --to 4 --check [--json] \| --plan-effects --json \| --write [--accept-effects <sha256>]` | Prévisualise et applique les migrations vérifiées vers le langage 24 (prend aussi en charge `--from 2 --to 3` et `--plan`) |
| `fairyc build [--release] [--locked]` | Compile un exécutable natif sous `build/` (réutilise les objets inchangés sous Linux AMD64 GCC et les images vérifiées sous Windows AMD64 MSVC) |
| `fairyc build --plan \| --locked --cache --explain-cache[=v2] --timings` | Planifie les compilations et affiche sur stderr la réutilisation d'images, les décisions MIR et les appels natifs |
| `fairyc run [--release] [--locked] [-- <args...>]` | Compile et exécute un binaire natif temporaire en transmettant stdin et le code de sortie |
| `fairyc test [--native] [--release] [--locked]` | Exécute les tests dans l'interpréteur sémantique ou comme binaires natifs isolés |
| `fairyc build-lib --output <zip> --export <mod::fn=sym>` | Compile une archive de bibliothèque statique et un en-tête généré pour appelants C (ou `--host-library --locked [--release] --output <build/library.so>` pour les bibliothèques hôtes Linux GNU AMD64) |
| `fairyc package [--locked] [--json]` | Compile et vérifie un ZIP portable non signé pour applications de bureau Windows |
| `fairyc inspect [--reuse-loads \| --explain-dispatch]` / `layout` / `emit` / `profile` | Inspecte le code généré, les seuils de dispatch, les rapports d'optimisation, les dispositions struct/SoA, IR/assembleur et les profils PGO |
| `fairyc language --json` / `fairyc examples --list \| --topic <name>` | Consulte hors ligne les métadonnées du langage et les exemples autonomes |
| `fairyc capabilities --matrix --json` / `--frame-contract --json` | Interroge la prise en charge des backends, vecteurs fixes et contrats de trames navigateur |
| `fairyc explain <code>` / `fairyc explain ownership <file.fy>:<line>` | Affiche l'aide de diagnostic ou trace les chemins de propriété |
| `fairyc doctor` / `fairyc targets` | Inspecte la chaîne d'outils C hôte et la prise en charge des cibles |
| `fairyc experimental build-lib --target wasm32-unknown-emscripten --cc emcc [--bindings] [--diagnostics-json] [--cache]` | [Compile des bibliothèques Wasm expérimentales pour navigateur](docs/abi/wasm32-emscripten.md) (avec `--plan --frame-contract --frame-buffer-v2`), déclarations TypeScript et cache d'édition de liens |

*Les sous-commandes `fairyc experimental ...` sont des outils instables réservés au développement du compilateur. L'alias court `fyc` est réservé pour un usage ultérieur (`fc` n'est pas utilisé).*

## Interopérabilité C, WebAssembly et applications de bureau Windows

- **Nettoyage des ressources** : essayez [SQLite](examples/sqlite_resource/README.md) (avec `results/` conscient des échecs), [zlib](examples/zlib_resource/README.md) et [libpng](examples/libpng_resource/README.md) avec appels réussis, échecs d'acquisition, retours anticipés et vérification de propriété multi-ressources (`bind --suggest-contracts` et `ffi-check --ownership-report --strict`).
- **Durées de vie dépendantes** : [suivez les alias partagés, fermez les ressources enfants de façon anticipée et inspectez la propriété dans l'éditeur](docs/adr/0583-dependent-cleanup-and-editor-ownership.md) (avec superpositions de propriété de l'appelant dans `v3.25`).
- **Interopérabilité C** : importez des fonctions C externes et des callbacks synchrones bornés à l'appel sans capture via `extern C` (voir l'[exemple d'interopérabilité par callback C](examples/c_interop_callback/README.md)), ou exportez des ABI scalaires et de structures pour appelants C avec [`fairyc build-lib`](docs/cli/command-contract.md#stable-c-static-library-build) sur Windows amd64 et Linux GNU amd64 (voir les [vérifications de consommateur C installé](VALIDATION.md#local-release-candidate-checks)).
- Suivez une connexion et une requête à travers sept chemins dans le [parcours de propriété SQLite](examples/sqlite_resource/README.md).
- [Tracez la propriété SQLite pendant une analyse de fichiers](examples/sqlite_index/README.md#trace-ownership-during-a-real-scan) et reproduisez deux diagnostics de propriété à la compilation.
- **WebAssembly navigateur et `f32` (`v3.5`–`v4.38`, expérimental)** : explorez le [profil `wasm32-unknown-emscripten`](docs/abi/wasm32-emscripten.md), l'[arithmétique `f32`](docs/adr/0605-f32-arithmetic.md), les liaisons JS/TypeScript vérifiées (`--bindings`), `Frames v2` (`--frame-buffer-v2`, [notes v3.40](docs/ops/v3.40.0-notes.md)), le cache d'édition de liens Wasm (`--cache`) et les exemples Brownie Wasm [engine](examples/brownie_engine/README.md), [cells](examples/brownie_cells/README.md) et [runtime](examples/brownie_runtime/README.md).
- **Applications de bureau Windows** : générez un modèle Win32 autonome avec `fairyc new my-tool --uid example.my-tool --template win32`, puis compilez et vérifiez un ZIP portable avec `cd my-tool`, `fairyc lock`, `fairyc check --locked` et `fairyc package --json` (Windows x64 avec MSVC et le SDK Windows). Voir l'[outillage de bureau Win32](tools/win32_app/README.md), l'[exemple GUI Win32 minimal](examples/win32_minimal/README.md) et les [modules de tâches asynchrones Win32](modules/win32_jobs/README.md).

## Empreinte de compilation

Dans l'[instantané Fairy seul du `v3.29.0 · 2026-12-22`](docs/benchmarks/fairy-20261222/README.md) (`many-modules`, 16 modules, Ubuntu/amd64 `dev`, compilateur et chaîne d'outils C exclus), les sorties de compilation conservées plus le cache atteignaient **486,4 KiB** (`498 119` octets) après 20 modifications séquentielles des sources. Voir la [méthodologie des benchmarks](docs/benchmarks/README.md) et le [benchmark CLI de recherche de fichiers](docs/benchmarks/file-search/README.md) pour les comparaisons entre langages et limites de mesure.

## État et documentation

**[v4.38.0 · Notes de version](docs/ops/v4.38.0-notes.md)** — [`riscv64-none-elf`](examples/rv64_board/README.md) · [`x86_64-none-elf`](examples/x86_64_board/README.md). Seuls des objets ELF expérimentaux sont générés. La carte nécessite un code de démarrage et un script de liaison.

L'[aperçu de développement Apple Silicon](docs/abi/apple-silicon-preview.md) utilise une cible macOS ARM64 dédiée et une vérification d'installation distincte.

Ce dépôt héberge le compilateur prototype Stage 0 en Go et les contrats du langage, et non un compilateur auto-hébergé ou prêt pour la production.

| Sujet | Document |
| --- | --- |
| Architecture et règles du langage | [ARCHITECTURE.md](ARCHITECTURE.md) · [Langage et backend](docs/development/source-of-truth-language-and-backend.md) · [Langage 23](docs/language/0030-public-boundaries.md) · [Langage 24](docs/language/0031-execution-contracts.md) |
| Documentation et index des sources de vérité | [docs/README.md](docs/README.md) · [Sources de vérité](docs/development/source-of-truth.md) |
| Contrat CLI et validation | [Contrat CLI stable](docs/cli/stable-cli-contract-v0.md) · [VALIDATION.md](VALIDATION.md) |
| Avancement par phase et exemples du prototype | [État des phases](docs/development/phase-status.md) · [État d'implémentation](docs/development/implementation-status.md) · [Utilisation du prototype](docs/development/prototype-usage.md) |
| Contribuer | [CONTRIBUTING.md](CONTRIBUTING.md) |

## Signalement de bogues et sécurité

Signalez les bogues et retours dans [GitHub Issues](https://github.com/0disoft/fairyc/issues) en incluant `fairyc --release-version` (ou le hash du commit), la version de l'OS et de la chaîne d'outils C, un extrait minimal reproductible, le comportement attendu vs observé et les diagnostics du compilateur.

Ne publiez pas d'identifiants, de code confidentiel ni de détails de vulnérabilité dans des tickets publics ; signalez les failles de sécurité directement au mainteneur.

## Licence

[Apache-2.0 WITH LLVM-exception](LICENSING.md) ([LICENSE](LICENSE) · [LICENSE-LLVM-EXCEPTION](LICENSE-LLVM-EXCEPTION)) pour les composants appartenant au projet (les paquets d'éditeur sous `editors/` utilisent `Apache-2.0`). Voir [LICENSING.md](LICENSING.md), [NOTICE](NOTICE) et [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) pour le périmètre et les notices tierces.
