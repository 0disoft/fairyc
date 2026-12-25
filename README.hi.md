# Fairy C

[English](README.md) | [한국어](README.ko.md) | [Español](README.es.md) | [中文](README.zh.md) | [Français](README.fr.md) | **हिन्दी**

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/brand/fairyc-logo-horizontal-dark-v2.png">
    <img src="assets/brand/fairyc-logo-horizontal-v1.png" alt="Fairy C — फ़िरोज़ी C पदक पकड़े हुए एक बिल्ली परी" width="540">
  </picture>
</p>

Fairy C (`.fy`) छोटे नेटिव एग्ज़िक्यूटेबल्स और लाइब्रेरीज़ के लिए एक प्रयोगात्मक नेटिव सिस्टम्स प्रोग्रामिंग भाषा है, जहाँ गार्बेज कलेक्टर या भारी रनटाइम के बिना पूर्वानुमेय मेमोरी ओनरशिप और C कॉल लागत का नियंत्रण आवश्यक होता है। प्रकाशित `fairyc` कंपाइलर (`v4.38.0`) Go में लिखा गया Stage 0 प्रोटोटाइप है जो सत्यापित प्रोग्रामों को C11 में बदलता है और आपके सिस्टम C टूलचेन से नेटिव बाइनरी बनाता है।

**v4.38.0 केवल कंपाइलर और LSP को कवर करता है।** स्वतंत्र ऑपरेटर सत्यापन अधूरा है। [Brownie ट्रांज़िशन समीक्षा](VALIDATION.md#brownie-transition-review) अभी होल्ड पर है।

[दस्तावेज़](docs-site/src/content/docs/en/index.md) ·
[भाषा संदर्भ](docs/development/source-of-truth-language-and-backend.md) ·
[CLI अनुबंध](docs/cli/stable-cli-contract-v0.md) ·
[रिलीज़](https://github.com/0disoft/fairyc/releases)

> [!WARNING]
> `v7.7.0` आने से पहले Fairy C का उपयोग महत्वपूर्ण प्रोजेक्ट्स में करने की सलाह नहीं दी जाती है।
> `v7.0.0` रिलीज़ होने पर पहले की सभी रिलीज़ और डाउनस्ट्रीम निर्भरताएँ हटा दी जाएँगी।

## डिज़ाइन लक्ष्य

Fairy C व्यावहारिक सिस्टम्स प्रोग्रामिंग के लिए इन प्राथमिकताओं का लक्ष्य रखता है ([उत्पाद संक्षेप](docs/product/00-product-brief.md) देखें):

- **छोटी और पूर्वानुमेय बाइनरी**: बिना गार्बेज कलेक्टर या भारी अनिवार्य रनटाइम के; मेमोरी आवंटन और सफ़ाई (`resource`/`drop`) कोड में स्पष्ट रहती है।
- **तेज़ एडिट-चेक-बिल्ड चक्र**: `fairyc check` और MIR, नेटिव ऑब्जेक्ट/इमेज तथा Wasm लिंक के सत्यापित पुनः उपयोग से दोहराव का समय कम रखना।
- **सीमित बिल्ड उत्पाद (artifacts)**: Rust के `target/` जैसे बड़े मध्यवर्ती फ़ोल्डरों के संचय से बचकर बिल्ड आउटपुट और कैश को छोटा व प्रबंधनीय रखना ([बिल्ड फ़ुटप्रिंट](#बिल्ड-फ़ुटप्रिंट) देखें)।
- **एम्बेडेड और लो-लेवल अनुकूल**: पूर्वानुमेय मेमोरी लेआउट, सीधा `extern C` इंटरऑप, `riscv64-none-elf` जैसे बेयर-मेटल टारगेट और सीमित संसाधन वाले वातावरण के लिए ब्राउज़र `wasm32` लाइब्रेरी प्रोफ़ाइल।
- **एकसमान सुरक्षा जाँच**: रिलीज़ बिल्ड में भी इंटीजर ओवरफ़्लो या बाउंड्स ट्रैप को चुपचाप बंद नहीं किया जाता।

*(ये डिज़ाइन लक्ष्य हैं। वर्तमान Stage 0 कवरेज और मापन सीमाओं के लिए [बिल्ड फ़ुटप्रिंट](#बिल्ड-फ़ुटप्रिंट) और [स्थिति और दस्तावेज़](#स्थिति-और-दस्तावेज़) देखें।)*

## एक नज़र में

- **स्पष्ट संसाधन स्वामित्व (Resource Ownership)**: `resource` प्रकारों में `drop { ... }` ब्लॉक होते हैं जो मान के स्कोप से बाहर निकलने पर स्वतः चलते हैं, जिससे मैनुअल `free()` जोड़ों पर निर्भर नहीं रहना पड़ता।
- **कंपाइल-टाइम बॉरो जाँच**: बिना म्यूटेशन टकराव या डैंगलिंग रेफ़रेंस के रीड-ओनली (`view T`) या एक्सक्लूसिव म्यूटेबल (`edit T`) एक्सेस उधार दें।
- **जाँचा हुआ अंकगणित और स्पष्ट त्रुटियाँ**: इंटीजर ओवरफ़्लो, शून्य से विभाजन और सीमा से बाहर एक्सेस चुपचाप रैप होने के बजाय ट्रैप करते हैं, तथा `result[T, E]` के लिए स्पष्ट हैंडलिंग या `try` प्रोपैगेशन आवश्यक है। Binary32 (`f32`) अंकगणित और जाँचे गए रूपांतरण भी समर्थित हैं (`v3.12`–`v3.14`)।
- **स्पष्ट क्षमता टैग**: फ़ंक्शन अपने सिग्नेचर में `@effects(console)` या `@effects(filesystem)` जैसे साइड इफ़ेक्ट घोषित करते हैं।
- **जाँची हुई C ABI सीमाएँ**: `extern C` स्वामित्व अनुबंधों (`@ffi_release`, `borrow`, `consume`, `retain`, `out owned`) से मौजूदा C API को कॉल करें, या `fairyc build-lib` से Fairy C फ़ंक्शन को स्टैटिक लाइब्रेरी और C हेडर के रूप में एक्सपोर्ट करें।
- [नेटिव मेमोरी ऑपरेशन](docs/language/0005-surface-syntax-v0.md#native-memory-operations) में रॉ पॉइंटर, SIMD और Linux x86-64 पर इनलाइन असेंबली के उदाहरण हैं। `unsafe` में भी स्वामित्व और उधार की जाँच जारी रहती है। रॉ पॉइंटर की सीमा और जीवनकाल सुनिश्चित करना आपकी ज़िम्मेदारी है।

Go Stage 0 कंपाइलर C11, चुनिंदा Linux टारगेट्स के लिए LLVM नेटिव बैकएंड और प्रयोगात्मक `wasm32-unknown-emscripten` ब्राउज़र लाइब्रेरी टारगेट (`v3.5`–`v4.38`, `Frames v2` और भाषा 24 ब्राउज़र समानता सहित) का समर्थन करता है। फिक्स्ड वेक्टर समर्थन के लिए `fairyc capabilities --matrix --json` चलाएँ।

[Fairy C · fairyc-language/23 · SDK 2.2.0](docs/language/0030-public-boundaries.md) · वैकल्पिक [भाषा 24 निष्पादन अनुबंध](docs/language/0031-execution-contracts.md) · [`std.scratch`](docs/language/0032-fixed-scratch.md) · [`std.engine`](docs/language/0033-engine-math.md) ([भाषा 22 संदर्भ](docs/language/0021-language-sdk.md))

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

*(नोट: `buf` एक `bytes.Buffer` संसाधन है और `greet()` से रिटर्न होते ही स्वतः साफ हो जाता है।)*

<a id="human-quickstart"></a>
## त्वरित शुरुआत

### इंस्टॉलेशन

<!-- published-release:start -->
Linux GNU AMD64 या Windows AMD64 के लिए [v4.38.0 रिलीज़ और SHA-256 साइडकार फ़ाइलें](docs/ops/release.md#published-linux-and-windows-amd64-release) डाउनलोड करें। निकालने से पहले आर्काइव सत्यापित करें, लाइसेंस फ़ाइलों को एग्ज़िक्यूटेबल्स के साथ रखें, और इंस्टॉल किए गए संस्करण की पुष्टि के लिए `fairyc --release-version` चलाएँ।
<!-- published-release:end -->

प्रीबिल्ट `fairyc` और `fairyc-lsp` बाइनरी को रनटाइम पर Go या Bun की आवश्यकता नहीं होती:

- **Windows (amd64)**: नेटिव कंपाइलेशन और टेस्टिंग के लिए [C++ Build Tools](https://learn.microsoft.com/en-us/cpp/overview/acquire-msvc) (*Desktop development with C++* वर्कलोड) इंस्टॉल करें। WSL2 की आवश्यकता नहीं है।
- **Linux (GNU amd64)**: नेटिव बिल्ड के लिए GCC (अनुशंसित) या Clang इंस्टॉल करें ([Task Manager CLI उदाहरण](examples/task_manager_cli/README.md) देखें)।
- **सोर्स से बिल्ड (`v4.38.0`)**: [Windows कंपाइलर बिल्ड गाइड](DEVELOPMENT.md#building-the-windows-compiler-binary) या [योगदान गाइड](CONTRIBUTING.md) देखें।

होस्ट C टूलचेन की खोज जाँचने के लिए `fairyc doctor` चलाएँ, या [इंस्टॉलेशन स्मोक गाइड](docs/ops/release.md#local-installation-smoke) का पालन करें। सोर्स जाँच (`fairyc check`) बिना C टूलचेन इंस्टॉल किए भी चलती है।

### बनाएँ, जाँचें, टेस्ट करें और चलाएँ

`fairyc new` मौजूदा डायरेक्टरी को ओवरराइट किए बिना डिफ़ॉल्ट `v3` (`fairyc-language/23`) स्टार्टर पैकेज (`fairy.toml`, `src/main.fy`, `tests/main.fy`, `README.md`, `.gitignore`) बनाता है:

```text
fairyc new hello-fairy --uid example.hello-fairy
cd hello-fairy
fairyc check
fairyc lock
fairyc check --locked
fairyc test --locked
fairyc run
```

Windows AMD64 (Visual Studio 2022 17.11 या उसके बाद) और Linux AMD64 GCC पर `fairyc build --locked` या `fairyc run --locked` से पहले `fairyc prepare --all` चलाकर [नेटिव बिल्ड और रन लॉक](docs/cli/command-contract.md#stable-build-policy) बनाएँ (लॉक लिखे बिना बदलाव देखने के लिए `--dry-run --json` जोड़ें)।

भाषा 20 प्रोजेक्ट के लिए `fairyc migrate --plan` से शुरुआत करें। भाषा 22 प्रोजेक्ट के लिए `--write` से पहले `fairyc migrate --from 2 --to 3 --check --json` चलाकर सत्यापित अनुबंध अंतर देखें। वैकल्पिक [भाषा 24 निष्पादन अनुबंध](docs/language/0031-execution-contracts.md) चुनने के लिए `fairyc new` में `--template v4` पास करें, या `fairyc migrate --from 3 --to 4 --check --json` चलाएँ (सार्वजनिक लागत परिवर्धन को `--write --accept-effects <sha256>` से पहले `--plan-effects --json` में जाँचें)। `check --locked` से पहले हमेशा `fairyc lock` चलाएँ। [भाषा 21 माइग्रेशन गाइड](docs/adr/0577-language-21-ownership-and-explicit-locks.md) और [भाषा 23 सार्वजनिक सीमाएँ](docs/language/0030-public-boundaries.md) देखें। टेस्ट पहचान देखने के लिए `fairyc test --list --json` चलाएँ, या प्रत्येक टेस्ट को अलग नेटिव बाइनरी के रूप में कंपाइल और चलाने के लिए `--native` उपयोग करें।

सोर्स, टूलचेन, कैश और ऑफ़लाइन तैयारी जाँचने के लिए `fairyc doctor --workspace --json` चलाएँ। [रिव्यूड बिल्ड्स](docs/adr/0586-reviewed-build-evidence.md) स्वीकृत सोर्स लॉक बदले बिना नेटिव इनपुट दर्ज करते हैं।

## CLI कमांड्स

| कमांड | उद्देश्य |
| --- | --- |
| `fairyc new <name> --uid <uid> [--template <console\|v1\|v2\|v3\|v4\|win32>]` | कंसोल (डिफ़ॉल्ट `v3` / भाषा 23, वैकल्पिक `v4` भाषा 24 के लिए, भाषा 22 के लिए `v2`, भाषा 21 के लिए `v1`) या Win32 डेस्कटॉप स्टार्टर बनाएँ |
| `fairyc check [--locked]` | `fairy.lock` बदले बिना सिंटैक्स, टाइप, बॉरो और इफ़ेक्ट की जाँच करें |
| `fairyc check --locked --cache` | [पैकेज और मॉड्यूल संपादनों में सत्यापित MIR पुनः उपयोग करें](docs/adr/0581-module-and-nominal-mir-reuse.md) |
| `fairyc effects --json [--trace]` | [भाषा 24 निष्पादन अनुबंध](docs/language/0031-execution-contracts.md) लागत (`alloc`, `wait`, `device`, `submit`) और `E7103` ट्रेस देखें |
| `fairyc prepare [--host-library] [--release \| --all] [--dry-run] [--json]` | [Linux AMD64 GCC और Windows AMD64 MSVC पर नेटिव बिल्ड, रन या Linux होस्ट-लाइब्रेरी लॉक तैयार करें](docs/cli/command-contract.md#workspace-preparation) |
| `fairyc lock [--native]` | सोर्स और वैकल्पिक नेटिव इनपुट `fairy.lock` में दर्ज करें |
| `fairyc package-bundle export --v2 [--mixed-modules]` / `verify` / `import` / `build` | [स्कोप्ड साइनर जाँचें, मिलते-जुलते पैकेज या वैकल्पिक स्वतंत्र मॉड्यूल पुनः उपयोग करें और प्रमाण दर्ज करें](docs/adr/0585-signed-package-bundles-v2.md) |
| `fairyc package-bundle export` / `import` | [हस्ताक्षरित पैकेज कैश रिकॉर्ड ऑफ़लाइन स्थानांतरित करें](docs/adr/0579-package-reuse-and-signed-bundles.md) |
| `fairyc bind <header.h> --review \| --suggest-contracts \| --compare-header <base.h>` | C हेडर जाँचें, टारगेट-अवेयर ABI बाइंडिंग सत्यापित करें, हेडर अंतर देखें और हैंडल अनुबंध सुझाएँ |
| `fairyc ffi-check <module> --header <header>` | [C अडैप्टर घोषणाएँ](docs/adr/0582-ffi-contract-and-header-checks.md) और स्वामित्व रिपोर्ट जाँचें |
| `fairyc ffi-wrap <module> [--results [--review <report.json>]] [--check <header>]` | C11 स्वामित्व हेल्पर और विफलता-सचेत हैंडल परिणाम बनाएँ या जाँचें |
| `fairyc ownership-diff --contracts <dir> [candidate]` / `--callers` | भाषा 23 `v7` स्वामित्व अनुबंध और प्रति-कॉलर संगतता जाँचें |
| `fairyc ownership-diff --templates <before> <after>` | [जेनेरिक सिग्नेचर और रिटर्न ओरिजिन की तुलना करें](docs/adr/0584-generic-reuse-and-contract-review.md) |
| `fairyc ownership-diff <before> <after>` | दो वर्कस्पेस के बीच [सार्वजनिक स्वामित्व अनुबंधों की तुलना करें](docs/adr/0578-dependent-resources-and-ownership-review.md) |
| `fairyc fmt --check [--workspace \| <file.fy>]` / `fairyc fix --preview` | फ़ॉर्मैटिंग जाँचें या स्वचालित सुधारों का पूर्वावलोकन देखें |
| `fairyc migrate --from 3 --to 4 --check [--json] \| --plan-effects --json \| --write [--accept-effects <sha256>]` | समीक्षित भाषा 24 माइग्रेशन का पूर्वावलोकन और अनुप्रयोग करें (`--from 2 --to 3` और `--plan` भी समर्थित) |
| `fairyc build [--release] [--locked]` | `build/` के अंतर्गत नेटिव एग्ज़िक्यूटेबल कंपाइल करें (Linux AMD64 GCC पर ऑब्जेक्ट और Windows AMD64 MSVC पर सत्यापित इमेज पुनः उपयोग) |
| `fairyc build --plan \| --locked --cache --explain-cache[=v2] --timings` | बिल्ड योजना बनाएँ और इमेज पुनः उपयोग, MIR निर्णय तथा नेटिव कॉल stderr पर दिखाएँ |
| `fairyc run [--release] [--locked] [-- <args...>]` | अस्थायी नेटिव बाइनरी बिल्ड कर चलाएँ और stdin तथा एग्ज़िट कोड फॉरवर्ड करें |
| `fairyc test [--native] [--release] [--locked]` | सिमैंटिक इंटरप्रेटर में या अलग नेटिव बाइनरी के रूप में टेस्ट चलाएँ |
| `fairyc build-lib --output <zip> --export <mod::fn=sym>` | C कॉलर के लिए स्टैटिक लाइब्रेरी आर्काइव और जनरेटेड हेडर बनाएँ (Linux GNU AMD64 होस्ट लाइब्रेरी के लिए `--host-library --locked [--release] --output <build/library.so>`) |
| `fairyc package [--locked] [--json]` | Windows डेस्कटॉप ऐप्स के लिए अनसाइंड पोर्टेबल ZIP बिल्ड और सत्यापित करें |
| `fairyc inspect [--reuse-loads \| --explain-dispatch]` / `layout` / `emit` / `profile` | जनरेटेड कोड, डिस्पैच थ्रेशोल्ड, ऑप्टिमाइज़ेशन रिपोर्ट, struct/SoA लेआउट, IR/asm और PGO प्रोफ़ाइल जाँचें |
| `fairyc language --json` / `fairyc examples --list \| --topic <name>` | अंतर्निहित भाषा मेटाडेटा और उदाहरण ऑफ़लाइन देखें |
| `fairyc capabilities --matrix --json` / `--frame-contract --json` | बैकएंड, फिक्स्ड वेक्टर और ब्राउज़र फ़्रेम अनुबंध समर्थन देखें |
| `fairyc explain <code>` / `fairyc explain ownership <file.fy>:<line>` | डायग्नोस्टिक कोड सुधार मार्गदर्शन देखें या स्वामित्व पथ ट्रेस करें |
| `fairyc doctor` / `fairyc targets` | होस्ट C टूलचेन सेटअप और टारगेट सपोर्ट की जाँच करें |
| `fairyc experimental build-lib --target wasm32-unknown-emscripten --cc emcc [--bindings] [--diagnostics-json] [--cache]` | TypeScript घोषणाओं, लिंक कैश और `--plan --frame-contract --frame-buffer-v2` के साथ [प्रयोगात्मक ब्राउज़र Wasm लाइब्रेरी](docs/abi/wasm32-emscripten.md) बनाएँ |

*`fairyc experimental ...` सबकमांड्स अस्थिर कंपाइलर-डेवलपमेंट टूल हैं। शॉर्ट एलियास `fyc` भविष्य के लिए आरक्षित है (`fc` उपयोग नहीं किया जाता)।*

## C इंटरऑपरेबिलिटी, ब्राउज़र WebAssembly और Windows डेस्कटॉप ऐप्स

- **संसाधन क्लीनअप**: सफल कॉल, विफल अधिग्रहण, प्रारंभिक रिटर्न और बहु-संसाधन स्वामित्व सत्यापन (`bind --suggest-contracts` और `ffi-check --ownership-report --strict`) के साथ [SQLite](examples/sqlite_resource/README.md) (विफलता-सचेत `results/` सहित), [zlib](examples/zlib_resource/README.md) और [libpng](examples/libpng_resource/README.md) आज़माएँ।
- **आश्रित जीवनकाल**: [साझा उपनाम ट्रैक करें, चाइल्ड संसाधन पहले बंद करें और एडिटर में स्वामित्व जाँचें](docs/adr/0583-dependent-cleanup-and-editor-ownership.md) (`v3.25` कॉलर स्वामित्व ओवरले सहित)।
- **C इंटरऑपरेबिलिटी**: `extern C` के साथ बाहरी C फ़ंक्शन और सिंक्रोनस, कॉल-बाउंडेड, नॉन-कैप्चरिंग कॉलबैक इम्पोर्ट करें ([C कॉलबैक इंटरऑप उदाहरण](examples/c_interop_callback/README.md) देखें), या Windows amd64 और Linux GNU amd64 पर [`fairyc build-lib`](docs/cli/command-contract.md#stable-c-static-library-build) से C कॉलर के लिए स्केलर और रिकॉर्ड ABI एक्सपोर्ट करें ([इंस्टॉल्ड C कंज़्यूमर जाँच](VALIDATION.md#local-release-candidate-checks) देखें)।
- [SQLite स्वामित्व वॉकथ्रू](examples/sqlite_resource/README.md) में सात पथों के दौरान कनेक्शन और स्टेटमेंट क्लीनअप देखें।
- [फ़ाइल स्कैन के दौरान SQLite स्वामित्व ट्रेस करें](examples/sqlite_index/README.md#trace-ownership-during-a-real-scan) और दो कंपाइल-टाइम स्वामित्व डायग्नोस्टिक्स पुनः उत्पन्न करें।
- **ब्राउज़र WebAssembly और `f32` (`v3.5`–`v4.38`, प्रयोगात्मक)**: [`wasm32-unknown-emscripten` प्रोफ़ाइल](docs/abi/wasm32-emscripten.md), [`f32` अंकगणित](docs/adr/0605-f32-arithmetic.md), जाँची हुई JS/TypeScript बाइंडिंग (`--bindings`), `Frames v2` (`--frame-buffer-v2`, [v3.40 नोट्स](docs/ops/v3.40.0-notes.md)), सत्यापित Wasm लिंक कैश (`--cache`) और Brownie Wasm [इंजन](examples/brownie_engine/README.md), [सेल्स](examples/brownie_cells/README.md) व [रनटाइम](examples/brownie_runtime/README.md) उदाहरण देखें।
- **Windows डेस्कटॉप ऐप्स**: `fairyc new my-tool --uid example.my-tool --template win32` से स्टैंडअलोन Win32 स्टार्टर बनाएँ, फिर `cd my-tool`, `fairyc lock`, `fairyc check --locked` और `fairyc package --json` से पोर्टेबल ZIP बिल्ड और सत्यापित करें (Windows x64, MSVC और Windows SDK आवश्यक)। [Win32 डेस्कटॉप टूलिंग](tools/win32_app/README.md), [मिनिमल Win32 GUI उदाहरण](examples/win32_minimal/README.md) और [Win32 असिंक जॉब मॉड्यूल](modules/win32_jobs/README.md) देखें।

## बिल्ड फ़ुटप्रिंट

[केवल Fairy `v3.29.0 · 2026-12-22` स्नैपशॉट](docs/benchmarks/fairy-20261222/README.md) (`many-modules`, 16 मॉड्यूल, Ubuntu/amd64 `dev`, कंपाइलर और C टूलचेन को छोड़कर) में, लगातार 20 सोर्स संपादनों के बाद बचे हुए बिल्ड आउटपुट और कैश का कुल आकार **486.4 KiB** (`498,119` बाइट्स) था। क्रॉस-लैंग्वेज तुलना और मापन सीमाओं के लिए [बेंचमार्क पद्धति](docs/benchmarks/README.md) और [फ़ाइल-सर्च CLI बेंचमार्क](docs/benchmarks/file-search/README.md) देखें।

## स्थिति और दस्तावेज़

**[v4.38.0 · रिलीज़ नोट्स](docs/ops/v4.38.0-notes.md)** — [`riscv64-none-elf`](examples/rv64_board/README.md) · [`x86_64-none-elf`](examples/x86_64_board/README.md). केवल प्रायोगिक ELF ऑब्जेक्ट बनते हैं। बोर्ड के लिए स्टार्टअप कोड और लिंकर स्क्रिप्ट ज़रूरी हैं।

[Apple Silicon विकास पूर्वावलोकन](docs/abi/apple-silicon-preview.md) एक अलग macOS ARM64 टारगेट और इंस्टॉलेशन जाँच का उपयोग करता है।

यह रिपॉज़िटरी सेल्फ़-होस्टेड या प्रोडक्शन कंपाइलर के बजाय Stage 0 Go प्रोटोटाइप कंपाइलर और भाषा अनुबंध होस्ट करती है।

| विषय | दस्तावेज़ |
| --- | --- |
| आर्किटेक्चर और भाषा नियम | [ARCHITECTURE.md](ARCHITECTURE.md) · [भाषा और बैकएंड](docs/development/source-of-truth-language-and-backend.md) · [भाषा 23](docs/language/0030-public-boundaries.md) · [भाषा 24](docs/language/0031-execution-contracts.md) |
| दस्तावेज़ और सोर्स-ऑफ़-ट्रुथ इंडेक्स | [docs/README.md](docs/README.md) · [सोर्स ऑफ़ ट्रुथ](docs/development/source-of-truth.md) |
| CLI अनुबंध और सत्यापन | [स्थिर CLI अनुबंध](docs/cli/stable-cli-contract-v0.md) · [VALIDATION.md](VALIDATION.md) |
| चरण प्रगति और प्रोटोटाइप उदाहरण | [चरण स्थिति](docs/development/phase-status.md) · [इम्प्लीमेंटेशन स्थिति](docs/development/implementation-status.md) · [प्रोटोटाइप उपयोग](docs/development/prototype-usage.md) |
| योगदान | [CONTRIBUTING.md](CONTRIBUTING.md) |

## बग रिपोर्टिंग और सुरक्षा

बग रिपोर्ट और फ़ीडबैक [GitHub Issues](https://github.com/0disoft/fairyc/issues) में दर्ज करें, जिसमें आपका `fairyc --release-version` (या कमिट हैश), OS और C टूलचेन संस्करण, न्यूनतम पुनरुत्पादनीय स्निपेट, अपेक्षित बनाम वास्तविक व्यवहार और कंपाइलर डायग्नोस्टिक्स शामिल हों।

सार्वजनिक इश्यूज़ में क्रेडेंशियल, गोपनीय सोर्स कोड या सुरक्षा कमज़ोरी का विवरण न डालें; सुरक्षा मुद्दों की रिपोर्ट सीधे मेंटेनर को करें।

## लाइसेंस

प्रोजेक्ट के स्वामित्व वाले घटकों के लिए [Apache-2.0 WITH LLVM-exception](LICENSING.md) ([LICENSE](LICENSE) · [LICENSE-LLVM-EXCEPTION](LICENSE-LLVM-EXCEPTION)) (`editors/` के अंतर्गत एडिटर पैकेज `Apache-2.0` का उपयोग करते हैं)। दायरे और तृतीय-पक्ष सूचनाओं के लिए [LICENSING.md](LICENSING.md), [NOTICE](NOTICE) और [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) देखें।
