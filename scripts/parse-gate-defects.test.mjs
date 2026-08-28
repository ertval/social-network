import assert from "node:assert";
import { spawnSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";

function run(input, args = []) {
  const r = spawnSync("node", ["scripts/parse-gate-defects.mjs", ...args], { input, encoding: "utf8" });
  return { stdout: r.stdout, stderr: r.stderr, status: r.status };
}
function runFile(content, args = []) {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), "gate-"));
  const f = path.join(tmp, "in.txt");
  fs.writeFileSync(f, content);
  const r = spawnSync("node", ["scripts/parse-gate-defects.mjs", f, ...args], { encoding: "utf8" });
  fs.rmSync(tmp, { recursive: true, force: true });
  return r.stdout;
}

// 1. JSON PASS -> no failing
{
  const out = run(JSON.stringify({ gates: [{ gate: "boundaries", status: "PASS", message: "ok" }] }), ["--stdin"]).stdout;
  assert.match(out, /No failing gates/, "PASS case should note no failing");
  console.log("PASS 1: JSON PASS no failing");
}
// 2. JSON FAIL with location extraction
{
  const out = run(JSON.stringify({ gates: [{ gate: "boundaries", status: "FAIL", message: "checked: D5 | why: no import | status: FAIL - forbidden at internal/user/service.go:42" }] }), ["--stdin"]).stdout;
  assert.match(out, /Failure Type\*\*: StandardsViolation/, "should map boundaries -> StandardsViolation");
  assert.match(out, /internal\/user\/service\.go:42/, "should extract location");
  assert.match(out, /make gates --gate=boundaries/, "reproduction");
  console.log("PASS 2: JSON FAIL location + mapping");
}
// 3. fallback prose FAIL
{
  const out = run("some line FAIL at internal/foo.go:10\n", ["--stdin"]).stdout;
  assert.match(out, /GateViolation|Failure Type/, "fallback should be GateViolation");
  assert.match(out, /internal\/foo\.go:10/, "fallback location");
  console.log("PASS 3: fallback prose FAIL");
}
// 4. empty -> generic
{
  const out = run("all good no fail here\n", ["--stdin"]).stdout;
  assert.match(out, /GateViolation|no parsable/, "empty should emit generic");
  console.log("PASS 4: empty generic");
}
// 5. file mode
{
  const out = runFile(JSON.stringify({ gates: [{ gate: "security", status: "FAIL", message: "checked: security | why: x | status: FAIL - at internal/auth.go:99" }] }));
  assert.match(out, /SecurityDefect/, "security -> SecurityDefect");
  console.log("PASS 5: file mode security");
}
// 6. schema validation: location regex
{
  const schema = JSON.parse(fs.readFileSync(".agents/defect-schema.json", "utf8"));
  const re = new RegExp(schema.properties.location.pattern);
  assert.ok(re.test("internal/foo.go:10"), "schema location 10");
  assert.ok(re.test("internal/foo.go:10-25"), "schema location range");
  assert.ok(!re.test("bad location"), "schema rejects bad");
  assert.deepStrictEqual(schema.properties.failure_type.enum, ["StandardsViolation","SpecOmission","SecurityDefect","ConcurrencyRisk","GateViolation"]);
  console.log("PASS 6: schema regex + enum");
}
console.log("ALL 6 contract tests PASS");
