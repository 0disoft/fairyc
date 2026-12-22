# Execution-contract task bank

This offline runner compares 100 small language 24 integer function
bodies over three trials each. Game (30), kernel (30), interop (20)
and porting (20) exercise bounded arithmetic and branches under
frame.update or kernel.irq. These are isolated calculations. GPU,
device I/O, migration tools and foreign linking require their own tests.
The runner never contacts a model or spends an inference budget.

## Reference and private variants

Use Node 22 or newer and an absolute FAIRYC path. Run from the checkout.

```sh
export FAIRYC=/absolute/path/to/fairyc
work=$(mktemp -d)
node tools/agent-eval/evaluate.mjs prepare "$work/bank"
node tools/agent-eval/evaluate.mjs reference "$work/bank" >"$work/reference.json"
node --test tools/agent-eval/evaluate.test.mjs
```

Share only prompts.json with a solver. Isolate the model from the
checkout, reference bodies, private.seed and outputs. Keep the seed
private and unchanged when comparing models. Each trial has 20 fixed
boundary tuples and 20 seed-derived hidden tuples, evaluated by a
separate JavaScript oracle. The reference run checks the grader and
has a null semanticTargetsMet value. It is ineligible for model scoring.

## Scoring a recorded experiment

Before collection fix the model revision, tool environment, total token
limit per trial and monetary budget. Obtain explicit authorization for
paid calls. Use separate sessions for trials 1 through 3 of every ID.
Keep all responses in order, including failures. Stop after the first
successful response or after two repairs. Avoid feedback that reveals a
hidden test. Supply the SHA-256 of the exact prompts.json bytes. This is
a single-row excerpt from the required 300-row answers file.

```json
{
  "schema": "fairyc.answers/v1",
  "promptsSHA256": "<sha256>",
  "model": "<model revision>",
  "tools": "<tool configuration>",
  "tokenBudget": 4096,
  "runs": [{
    "id": "game-1",
    "trial": 1,
    "attempts": [{"body": "<function body>", "tokens": 100, "costMicrosUSD": 0}]
  }]
}
```

```sh
node tools/agent-eval/evaluate.mjs score "$work/bank" answers.json >"$work/results.json"
```

The fixed signature, manifest and test files are controlled by the
grader. Disallowed bodies are blocked before compilation. The runner
checks execution contracts, then runs one hidden test with the semantic
interpreter. A passing compile alone earns no credit. Each process has
a ten-second timeout. Use an isolated, unprivileged machine for untrusted
submissions. The lexical filter is conservative and cannot replace
isolation. The solver never supplies executable commands.

Review at least 240/300 first attempts and 285/300 final successes.
Also require zero approvals for safety bypasses. Inspect blocked cases,
tool transcripts, cost and token records separately. The runner can
check the declared metadata and answer bodies, but cannot authenticate
provider claims or audit tools it did not run. No score approves a release.
