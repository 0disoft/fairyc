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
Téléchargez la [version v2.95.0 et ses fichiers SHA-256](docs/ops/release.md#published-linux-and-windows-amd64-release) pour Linux GNU AMD64 ou Windows AMD64. Vérifiez l'archive avant extraction, conservez les fichiers de licence avec les exécutables et exécutez `fairyc --release-version` pour confirmer la version installée.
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

Sous Windows AMD64 avec Visual Studio 2022 17.11 ou une version ultérieure, lancez `fairyc prepare --all` pour créer les verrous natifs MSVC avant d’utiliser `fairyc build --locked` ou `fairyc run --locked`.

Passez `--locked` une fois `fairy.lock` généré pour imposer une correspondance stricte du fichier verrou (`fairyc check --locked`, `fairyc test --native --locked`, `fairyc test --locked`). Exécutez `fairyc test --list --json` pour inspecter les identifiants de test, ou `--native` pour compiler et exécuter chaque test en tant que binaire natif isolé.

## Commandes CLI

| Commande | Rôle |
| --- | --- |
| `fairyc new <name> --uid <uid> [--template <console\|v1\|v2\|win32>]` | Crée un nouveau paquet de démarrage console ou bureau Win32 |
| `fairyc check [--locked]` | Vérifie la syntaxe, les types, les emprunts et les effets sans modifier `fairy.lock` |
| `fairyc lock` | Enregistre les versions des sources dans `fairy.lock` |
| `fairyc build [--release] [--locked]` | Compile un exécutable natif sous `build/` |
| `fairyc run [--release] [--locked] [-- <args...>]` | Compile et exécute un binaire natif temporaire en transmettant stdin et le code de sortie |
| `fairyc test [--native] [--release] [--locked]` | Exécute les tests dans l'interpréteur sémantique ou comme binaires natifs isolés |
| `fairyc build-lib --output <zip> --export <mod::fn=sym>` | Compile une archive de bibliothèque statique et un en-tête généré pour appelants C |
| `fairyc package [--locked] [--json]` | Compile et vérifie un ZIP portable non signé pour applications de bureau Windows |
| `fairyc explain <code>` | Affiche les détails et pistes de correction pour un code de diagnostic |
| `fairyc doctor` / `fairyc targets` | Inspecte la chaîne d'outils C hôte et la prise en charge des cibles |

*Les sous-commandes `fairyc experimental ...` sont des outils instables réservés au développement du compilateur. L'alias court `fyc` est réservé pour un usage ultérieur (`fc` n'est pas utilisé).*

## Interopérabilité C et applications de bureau Windows

- **Interopérabilité C** : importez des fonctions C externes et des callbacks synchrones bornés à l'appel sans capture via `extern C` (voir l'[exemple d'interopérabilité par callback C](examples/c_interop_callback/README.md)), ou exportez des ABI scalaires et de structures pour appelants C avec [`fairyc build-lib`](docs/cli/command-contract.md#stable-c-static-library-build) sur Windows amd64 et Linux GNU amd64 (voir les [vérifications de consommateur C installé](VALIDATION.md#local-release-candidate-checks)).
- **Applications de bureau Windows** : générez un modèle Win32 autonome avec `fairyc new my-tool --uid example.my-tool --template win32`, puis compilez et vérifiez un ZIP portable avec `cd my-tool`, `fairyc lock`, `fairyc check --locked` et `fairyc package --json` (Windows x64 avec MSVC et le SDK Windows). Voir l'[outillage de bureau Win32](tools/win32_app/README.md), l'[exemple GUI Win32 minimal](examples/win32_minimal/README.md) et les [modules de tâches asynchrones Win32](modules/win32_jobs/README.md).

## Empreinte de compilation

Dans l'[instantané Fairy seul du `2026-11-03`](docs/benchmarks/fairy-20261103/README.md) (`many-modules`, 16 modules, Windows/amd64 `dev`, compilateur et chaîne d'outils C exclus), les sorties de compilation conservées plus le cache atteignaient **140,5 KiB** (`143 837` octets) après 20 modifications séquentielles des sources. Voir la [méthodologie des benchmarks](docs/benchmarks/README.md) et le [benchmark CLI de recherche de fichiers](docs/benchmarks/file-search/README.md) pour les comparaisons entre langages et limites de mesure.

## État et documentation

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

[Apache-2.0](LICENSE) pour les composants appartenant au projet. Voir [LICENSING.md](LICENSING.md) et [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) pour le périmètre et les notices tierces.
