# Fairy C

[English](README.md) | [한국어](README.ko.md) | [Español](README.es.md) | [中文](README.zh.md) | **Français** | [हिन्दी](README.hi.md)

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/brand/fairyc-logo-horizontal-dark-v2.png">
    <img src="assets/brand/fairyc-logo-horizontal-v1.png" alt="Fairy C — une fée chat tenant un médaillon C turquoise" width="540">
  </picture>
</p>

Fairy C (`.fy`) est un langage de programmation système natif expérimental conçu pour produire de petits exécutables et bibliothèques nécessitant un contrôle prévisible de la propriété mémoire et du coût des appels C, sans ramasse-miettes ni runtime lourd. Le compilateur `fairyc` actuel est un prototype Stage 0 écrit en Go qui abaisse les programmes vérifiés vers C11 et génère des binaires natifs avec la chaîne d'outils C du système.

[Documentation](docs-site/src/content/docs/en/index.md) ·
[Référence du langage](docs/development/source-of-truth-language-and-backend.md) ·
[Contrat CLI](docs/cli/stable-cli-contract-v0.md) ·
[Versions](https://github.com/0disoft/fairyc/releases)

## En un coup d'œil

- **Propriété explicite des ressources** : les types `resource` embarquent des blocs `drop { ... }` exécutés automatiquement lorsqu'une valeur active sort de portée, sans dépendre de paires manuelles `free()`.
- **Vérification d'emprunts à la compilation** : accordez un accès en lecture seule (`view T`) ou mutable exclusif (`edit T`) sans conflits de mutation ni références pendantes.
- **Arithmétique vérifiée et erreurs explicites** : les débordements d'entiers, divisions par zéro et accès hors limites déclenchent un trap au lieu d'envelopper silencieusement, et `result[T, E]` impose un traitement explicite ou une propagation via `try`.
- **Étiquettes de capacités explicites** : les fonctions déclarent leurs effets de bord tels que `@effects(console)` ou `@effects(filesystem)` dans leur signature.
- **Frontière ABI C maîtrisée** : appelez des API C existantes avec `extern C`, ou exportez des fonctions Fairy C en bibliothèque statique et en-tête C via `fairyc build-lib`.
- Les [opérations mémoire natives](docs/language/0005-surface-syntax-v0.md#native-memory-operations) couvrent les pointeurs bruts, SIMD et l’assembleur en ligne sous Linux x86-64. En code `unsafe`, vous garantissez les limites et la durée de vie des pointeurs bruts. Les contrôles de propriété et d’emprunt restent actifs.

Le compilateur Go Stage 0 prend en charge C11 et un backend natif LLVM pour des cibles Linux sélectionnées. Utilisez `fairyc capabilities --matrix --json` pour consulter la prise en charge des vecteurs fixes.

[Fairy C · fairyc-language/22 · SDK 2.2.0](docs/language/0021-language-sdk.md)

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
Téléchargez la [version v2.102.0 et ses fichiers SHA-256](docs/ops/release.md#published-linux-and-windows-amd64-release) pour Linux GNU AMD64 ou Windows AMD64. Vérifiez l'archive avant extraction, conservez les fichiers de licence avec les exécutables et exécutez `fairyc --release-version` pour confirmer la version installée.
<!-- published-release:end -->

Les binaires précompilés `fairyc` et `fairyc-lsp` ne nécessitent ni Go ni Bun à l'exécution :

- **Windows (amd64)** : installez [C++ Build Tools](https://learn.microsoft.com/en-us/cpp/overview/acquire-msvc) (charge de travail *Développement Desktop en C++*) pour la compilation et les tests natifs. WSL2 n'est pas requis.
- **Linux (GNU amd64)** : installez GCC (recommandé) ou Clang pour les compilations natives (voir l'[exemple Task Manager CLI](examples/task_manager_cli/README.md)).
- **Depuis les sources** : voir [Compiler le compilateur sous Windows](DEVELOPMENT.md#building-the-windows-compiler-binary) ou [Contribuer](CONTRIBUTING.md).

Exécutez `fairyc doctor` pour vérifier la détection de la chaîne d'outils C hôte, ou suivez le [guide de test d'installation](docs/ops/release.md#local-installation-smoke). La vérification du code source (`fairyc check`) fonctionne même sans chaîne d'outils C installée.

### Créer, vérifier, tester et exécuter

`fairyc new` crée un paquet de démarrage (`fairy.toml`, `src/main.fy`, `tests/main.fy`, `README.md`, `.gitignore`) sans écraser les répertoires existants :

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

Pour un projet en langage 20, commencez par `fairyc migrate --plan`. Exécutez toujours `fairyc lock` avant `check --locked`. Voir le [guide de migration vers le langage 21](docs/adr/0577-language-21-ownership-and-explicit-locks.md). Exécutez `fairyc test --list --json` pour inspecter les identifiants de test, ou `--native` pour compiler et exécuter chaque test en tant que binaire natif isolé.

Utilisez `fairyc doctor --workspace --json` pour inspecter les sources, la chaîne d'outils, le cache et l'état hors ligne. Les [compilations vérifiées](docs/adr/0586-reviewed-build-evidence.md) enregistrent les entrées natives sans modifier le verrou des sources approuvé.

## Commandes CLI

| Commande | Rôle |
| --- | --- |
| `fairyc new <name> --uid <uid> [--template <console\|v1\|v2\|win32>]` | Crée un nouveau paquet de démarrage console (`v2` / langage 22 par défaut, `v1` pour le langage 21) ou bureau Win32 |
| `fairyc check [--locked]` | Vérifie la syntaxe, les types, les emprunts et les effets sans modifier `fairy.lock` |
| `fairyc check --locked --cache` | [Réutilise le MIR vérifié entre modifications de paquets et de modules](docs/adr/0581-module-and-nominal-mir-reuse.md) |
| `fairyc prepare [--release \| --all] [--dry-run] [--json]` | [Prépare les verrous natifs de compilation et d'exécution](docs/cli/command-contract.md#workspace-preparation) sous Linux AMD64 GCC et Windows AMD64 MSVC |
| `fairyc lock [--native]` | Enregistre les sources et les entrées natives facultatives dans `fairy.lock` |
| `fairyc package-bundle export --v2` / `verify` / `import` / `build` | [Vérifie les signataires scopés, réutilise les paquets correspondants et enregistre les preuves de compilation](docs/adr/0585-signed-package-bundles-v2.md) |
| `fairyc package-bundle export` / `import` | [Transfère hors ligne les enregistrements signés du cache de paquets](docs/adr/0579-package-reuse-and-signed-bundles.md) |
| `fairyc bind <header.h> --review \| --suggest-contracts \| --compare-header <base.h>` | Inspecte les en-têtes C, vérifie les liaisons ABI par cible, compare les mises à jour d'en-têtes et suggère des contrats de handles |
| `fairyc ffi-check <module> --header <header>` | [Vérifie les déclarations d'adaptateurs C](docs/adr/0582-ffi-contract-and-header-checks.md) et les rapports de propriété |
| `fairyc ffi-wrap <module> [--check <header>]` | Génère ou vérifie les assistants de propriété C11 |
| `fairyc ownership-diff --templates <before> <after>` | Compare les [signatures génériques et origines de retour](docs/adr/0584-generic-reuse-and-contract-review.md) |
| `fairyc ownership-diff <before> <after>` | Compare les [contrats publics de propriété](docs/adr/0578-dependent-resources-and-ownership-review.md) entre deux espaces de travail |
| `fairyc fmt --check [--workspace \| <file.fy>]` / `fairyc fix --preview` | Vérifie le formatage ou prévisualise les corrections automatiques |
| `fairyc migrate --plan` | Prévisualise la migration depuis d'anciennes révisions du langage |
| `fairyc build [--release] [--locked]` | Compile un exécutable natif sous `build/` (réutilise les objets inchangés sous Linux AMD64 GCC et les images vérifiées sous Windows AMD64 MSVC) |
| `fairyc build --plan \| --locked --cache --explain-cache[=v2] --timings` | Planifie les compilations et affiche sur stderr la réutilisation d'images, les décisions MIR et les appels natifs |
| `fairyc run [--release] [--locked] [-- <args...>]` | Compile et exécute un binaire natif temporaire en transmettant stdin et le code de sortie |
| `fairyc test [--native] [--release] [--locked]` | Exécute les tests dans l'interpréteur sémantique ou comme binaires natifs isolés |
| `fairyc build-lib --output <zip> --export <mod::fn=sym>` | Compile une archive de bibliothèque statique et un en-tête généré pour appelants C |
| `fairyc package [--locked] [--json]` | Compile et vérifie un ZIP portable non signé pour applications de bureau Windows |
| `fairyc inspect` / `fairyc layout` / `fairyc emit` / `fairyc profile` | Inspecte le code généré, les rapports d'optimisation, les dispositions struct/SoA, IR/assembleur et les profils PGO |
| `fairyc language --json` / `fairyc examples --list \| --topic <name>` | Consulte hors ligne les métadonnées du langage et les exemples autonomes |
| `fairyc capabilities --matrix --json` | Interroge la prise en charge des backends et des vecteurs fixes |
| `fairyc explain <code>` / `fairyc explain ownership <file.fy>:<line>` | Affiche l'aide de diagnostic ou trace les chemins de propriété |
| `fairyc doctor` / `fairyc targets` | Inspecte la chaîne d'outils C hôte et la prise en charge des cibles |

*Les sous-commandes `fairyc experimental ...` sont des outils instables réservés au développement du compilateur. L'alias court `fyc` est réservé pour un usage ultérieur (`fc` n'est pas utilisé).*

## Interopérabilité C et applications de bureau Windows

- **Nettoyage des ressources** : essayez [SQLite](examples/sqlite_resource/README.md), [zlib](examples/zlib_resource/README.md) et [libpng](examples/libpng_resource/README.md) avec appels réussis, échecs d'acquisition, retours anticipés et vérification de propriété multi-ressources (`bind --suggest-contracts` et `ffi-check --ownership-report --strict`).
- **Durées de vie dépendantes** : [suivez les alias partagés, fermez les ressources enfants de façon anticipée et inspectez la propriété dans l'éditeur](docs/adr/0583-dependent-cleanup-and-editor-ownership.md).
- **Interopérabilité C** : importez des fonctions C externes et des callbacks synchrones bornés à l'appel sans capture via `extern C` (voir l'[exemple d'interopérabilité par callback C](examples/c_interop_callback/README.md)), ou exportez des ABI scalaires et de structures pour appelants C avec [`fairyc build-lib`](docs/cli/command-contract.md#stable-c-static-library-build) sur Windows amd64 et Linux GNU amd64 (voir les [vérifications de consommateur C installé](VALIDATION.md#local-release-candidate-checks)).
- Suivez une connexion et une requête à travers sept chemins dans le [parcours de propriété SQLite](examples/sqlite_resource/README.md).
- [Tracez la propriété SQLite pendant une analyse de fichiers](examples/sqlite_index/README.md#trace-ownership-during-a-real-scan) et reproduisez deux diagnostics de propriété à la compilation.
- **Applications de bureau Windows** : générez un modèle Win32 autonome avec `fairyc new my-tool --uid example.my-tool --template win32`, puis compilez et vérifiez un ZIP portable avec `cd my-tool`, `fairyc lock`, `fairyc check --locked` et `fairyc package --json` (Windows x64 avec MSVC et le SDK Windows). Voir l'[outillage de bureau Win32](tools/win32_app/README.md), l'[exemple GUI Win32 minimal](examples/win32_minimal/README.md) et les [modules de tâches asynchrones Win32](modules/win32_jobs/README.md).

## Empreinte de compilation

Dans l'[instantané Fairy seul du `2026-11-03`](docs/benchmarks/fairy-20261103/README.md) (`many-modules`, 16 modules, Windows/amd64 `dev`, compilateur et chaîne d'outils C exclus), les sorties de compilation conservées plus le cache atteignaient **140,5 KiB** (`143 837` octets) après 20 modifications séquentielles des sources. Voir la [méthodologie des benchmarks](docs/benchmarks/README.md) et le [benchmark CLI de recherche de fichiers](docs/benchmarks/file-search/README.md) pour les comparaisons entre langages et limites de mesure.

## État et documentation

L'[aperçu de développement Apple Silicon](docs/abi/apple-silicon-preview.md) utilise une cible macOS ARM64 dédiée et une vérification d'installation distincte.

Ce dépôt héberge le compilateur prototype Stage 0 en Go et les contrats du langage, et non un compilateur auto-hébergé ou prêt pour la production.

| Sujet | Document |
| --- | --- |
| Architecture et règles du langage | [ARCHITECTURE.md](ARCHITECTURE.md) · [Langage et backend](docs/development/source-of-truth-language-and-backend.md) |
| Documentation et index des sources de vérité | [docs/README.md](docs/README.md) · [Sources de vérité](docs/development/source-of-truth.md) |
| Contrat CLI et validation | [Contrat CLI stable](docs/cli/stable-cli-contract-v0.md) · [VALIDATION.md](VALIDATION.md) |
| Avancement par phase et exemples du prototype | [État des phases](docs/development/phase-status.md) · [État d'implémentation](docs/development/implementation-status.md) · [Utilisation du prototype](docs/development/prototype-usage.md) |
| Contribuer | [CONTRIBUTING.md](CONTRIBUTING.md) |

## Signalement de bogues et sécurité

Signalez les bogues et retours dans [GitHub Issues](https://github.com/0disoft/fairyc/issues) en incluant `fairyc --release-version` (ou le hash du commit), la version de l'OS et de la chaîne d'outils C, un extrait minimal reproductible, le comportement attendu vs observé et les diagnostics du compilateur.

Ne publiez pas d'identifiants, de code confidentiel ni de détails de vulnérabilité dans des tickets publics ; signalez les failles de sécurité directement au mainteneur.

## Licence

[Apache-2.0 WITH LLVM-exception](LICENSING.md) ([LICENSE](LICENSE) · [LICENSE-LLVM-EXCEPTION](LICENSE-LLVM-EXCEPTION)) pour les composants appartenant au projet (les paquets d'éditeur sous `editors/` utilisent `Apache-2.0`). Voir [LICENSING.md](LICENSING.md), [NOTICE](NOTICE) et [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) pour le périmètre et les notices tierces.
