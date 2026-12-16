import { readFileSync } from "node:fs";
import { readPolicy } from "./policy.mjs";

const readAcceptance = (name) =>
  JSON.parse(
    readFileSync(new URL(`../../docs/engineering/acceptance/${name}`, import.meta.url), "utf8")
  );

export const defaultTicketId = "DL-E2E-01";

export function readContract(ticketId = defaultTicketId) {
  const catalog = readAcceptance("journeys.json");
  const contract = readAcceptance(`${ticketId}.json`);
  return { catalog, contract, tier: validateContract(contract, catalog) };
}

export function validateContract(ticket, journeys) {
  const policy = readPolicy();
  if (Object.hasOwn(ticket, "tier")) {
    throw new Error("Ticket contract must not override tier; resolve tier from journeys.json.");
  }
  const tier = journeys?.[ticket.journey]?.tier;
  if (!Number.isInteger(tier) || tier < 1) {
    throw new Error(`Journey "${ticket.journey}" must declare an integer tier >= 1 in journeys.json.`);
  }

  const ids = (ticket.scenarios ?? []).map((s) => s.id);
  if (
    ids.length !== 2 ||
    new Set(ids).size !== 2 ||
    !ids.includes("happy-path") ||
    !ids.includes("bad-path")
  ) {
    throw new Error("Contract must define distinct happy-path and bad-path scenarios.");
  }

  for (const scenario of ticket.scenarios) {
    const expectedOutcome = scenario.id === "happy-path" ? "success" : "rejected_protected";
    if (
      !scenario.criterion ||
      !scenario.precondition ||
      !scenario.action ||
      !scenario.expected ||
      scenario.expected_outcome !== expectedOutcome ||
      !Array.isArray(scenario.required_artifacts) ||
      !policy.artifacts.every((a) => scenario.required_artifacts.includes(a)) ||
      !scenario.required_artifacts.every((a) => policy.artifacts.includes(a))
    ) {
      throw new Error(`Incomplete or mismatched scenario contract: ${scenario.id}`);
    }
  }

  if (ticket.ticket !== policy.ticket || ticket.platform !== policy.platform) {
    throw new Error("Contract ticket/platform does not match .github/desktop-e2e.json.");
  }

  return tier;
}

export function acceptanceStatus(report, headSha, run, paths, resolved = readContract()) {
  const { contract, tier } = resolved;
  if (
    report?.schema_version !== 1 ||
    report.ticket !== contract.ticket ||
    report.journey !== contract.journey ||
    report.tier !== tier ||
    report.head_sha !== headSha ||
    report.dirty !== false ||
    String(report.ci_run_id) !== String(run.id) ||
    String(report.ci_run_attempt) !== String(run.run_attempt) ||
    !Array.isArray(report.cases) ||
    report.cases.length !== contract.scenarios.length
  ) {
    return "pending";
  }

  const statuses = contract.scenarios.map((scenario) => {
    const result = report.cases.find((c) => c.id === scenario.id);
    if (result?.status === "failed") return "failed";
    const prefix = `scenarios/${scenario.id}/`;
    if (
      result?.status !== "passed" ||
      result.observed !== scenario.expected_outcome ||
      !scenario.required_artifacts.every((file) => paths.includes(prefix + file))
    ) {
      return "pending";
    }
    return "passed";
  });

  if (statuses.includes("failed")) return "failed";
  const rootFilesOk = ["index.html", "divergence.json", "contract.json", "journeys.json"].every(
    (file) => paths.includes(file)
  );
  return report.status === "passed" && statuses.every((s) => s === "passed") && rootFilesOk
    ? "passed"
    : "pending";
}
