import { execFileSync, spawn } from "node:child_process";
import { randomUUID } from "node:crypto";
import { readFileSync, rmSync } from "node:fs";
import { createServer } from "node:http";
import { resolve } from "node:path";
import { expect, test } from "@playwright/test";
import { sshProof } from "../apps/web/src/lib/ssh-proof";

import { startDurableMcpService } from "./durable-mcp-service";
import { createWorkflowHarness, root } from "./workflow-harness";

const {
  admin,
  cleanupDocker,
  command,
  dockerMode,
  environment,
  origin,
  readLogs,
  postgresMode,
  restartOrRestore,
  start,
  stop,
  temporary,
} = createWorkflowHarness();
let stopDurableMcpService: (() => Promise<void>) | undefined;

test.beforeAll(start);
test.afterAll(async () => {
  try {
    await stopDurableMcpService?.();
    await stop();
  } finally {
    cleanupDocker();
    rmSync(temporary, { recursive: true, force: true });
  }
});
test("owner enrollment, memory, MCP and restart preserve the real workflow", async ({
  page,
}) => {
  test.setTimeout(240_000);
  if (postgresMode)
    await expect(
      (await fetch(`${origin}/ready`)).json(),
    ).resolves.toMatchObject({
      database: "postgres",
    });
  page.on("pageerror", (error) =>
    console.error("Browser exception:", error.message),
  );
  const cdp = await page.context().newCDPSession(page);
  await cdp.send("WebAuthn.enable");
  await cdp.send("WebAuthn.addVirtualAuthenticator", {
    options: {
      protocol: "ctap2",
      transport: "internal",
      hasResidentKey: true,
      hasUserVerification: true,
      isUserVerified: true,
      automaticPresenceSimulation: true,
    },
  });
  const output = admin("setup");
  const token = output.trim().split("\n").at(-1) ?? "";
  await page.goto(origin);
  await page
    .locator("pl-input")
    .filter({ hasText: "Setup or recovery token" })
    .locator("input")
    .fill(token);
  await page
    .getByRole("button", { name: "Register passkey", exact: true })
    .click();
  await expect(
    page.getByRole("heading", { name: "Project memory", exact: true }),
  ).toBeVisible();
  const markerId = randomUUID();
  const marker = `synthetic private search ${markerId} + /`;
  // The dashboard applies URL filters on load, so the private page query
  // also issues the private records query.
  const searched = page.waitForResponse(
    (response) =>
      new URL(response.url()).pathname === "/api/v1/records" &&
      new URL(response.url()).searchParams.get("q") === marker &&
      new URL(response.url()).searchParams.get("tag") === marker,
  );
  await page.goto(
    `${origin}/?q=${encodeURIComponent(marker)}&tag=${encodeURIComponent(marker)}`,
  );
  await expect(
    page.getByRole("heading", { name: "Project memory", exact: true }),
  ).toBeVisible();
  expect((await searched).status()).toBe(200);
  await expect(
    page.getByRole("textbox", { name: "Search your memory", exact: true }),
  ).toHaveValue(marker);
  const statuses = await page.evaluate(
    async ({ marker, markerId }) => {
      const response = await fetch(
        `/api/v1/records?q=${encodeURIComponent(marker)}&branch=${encodeURIComponent(marker)}`,
      );
      const denied = await fetch(
        `/api/v1/records?q=${encodeURIComponent(marker)}`,
        { headers: { authorization: `Bearer synthetic-header-${markerId}` } },
      );
      return [response.status, denied.status];
    },
    { marker, markerId },
  );
  expect(statuses).toEqual([200, 401]);
  await expect.poll(readLogs).not.toContain(markerId);
  await expect
    .poll(() =>
      readLogs()
        .split("\n")
        .some((line) => {
          try {
            const entry = JSON.parse(line);
            return (
              entry.method === "GET" &&
              entry.path === "/api/v1/records" &&
              entry.status === 200 &&
              typeof entry.durationMs === "number"
            );
          } catch {
            return false;
          }
        }),
    )
    .toBe(true);
  expect(readLogs()).not.toContain(marker);
  expect(readLogs()).not.toContain(encodeURIComponent(marker));
  // Leave the URL-scoped private filters before continuing the workflow.
  await page.goto(origin);
  await page.getByRole("button", { name: "Projects", exact: true }).click();
  await page
    .getByRole("textbox", { name: "Project name", exact: true })
    .fill("Scratchpad");
  await page
    .getByRole("button", { name: "Create project", exact: true })
    .click();
  await expect(
    page.getByRole("heading", { name: "Scratchpad", exact: true }),
  ).toBeVisible();
  await page.getByText("Project settings", { exact: true }).click();
  await page
    .getByRole("checkbox", { name: "Allow repository mirroring", exact: true })
    .check();
  await page
    .getByRole("checkbox", {
      name: "Include in cross-project analysis",
      exact: true,
    })
    .uncheck();
  await page
    .getByRole("group", { name: "Record types to mirror", exact: true })
    .getByRole("checkbox", { name: "Finding", exact: true })
    .check();
  await page
    .getByRole("group", { name: "Enabled capture types", exact: true })
    .getByRole("checkbox", { name: "Question & answer", exact: true })
    .uncheck();
  const settingsSaved = page.waitForResponse(
    (response) =>
      response.request().method() === "PATCH" &&
      response.url().endsWith("/settings"),
  );
  await page
    .getByRole("button", { name: "Save project settings", exact: true })
    .click();
  expect((await settingsSaved).ok()).toBe(true);
  await page.reload();
  await page.getByRole("button", { name: "Projects", exact: true }).click();
  await page.getByText("Project settings", { exact: true }).click();
  await expect(
    page.getByRole("checkbox", {
      name: "Allow repository mirroring",
      exact: true,
    }),
  ).toBeChecked();
  await expect(
    page.getByRole("checkbox", {
      name: "Include in cross-project analysis",
      exact: true,
    }),
  ).not.toBeChecked();
  await expect(
    page
      .getByRole("group", { name: "Record types to mirror", exact: true })
      .getByRole("checkbox", { name: "Finding", exact: true }),
  ).toBeChecked();
  await expect(
    page
      .getByRole("group", { name: "Enabled capture types", exact: true })
      .getByRole("checkbox", { name: "Question & answer", exact: true }),
  ).not.toBeChecked();
  await page.getByRole("dialog").press("Escape");
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(
    page.getByRole("button", { name: "Project settings", exact: true }),
  ).toBeFocused();
  await page.getByRole("button", { name: "Edit project", exact: true }).click();
  await expect(
    page
      .locator("pl-dialog")
      .getByRole("textbox", { name: "Project display name", exact: true }),
  ).toHaveValue("Scratchpad");
  await page
    .locator("pl-dialog")
    .getByRole("textbox", { name: "Project display name", exact: true })
    .fill("Unsaved name");
  await page
    .locator("pl-dialog")
    .getByRole("button", { name: "Close", exact: true })
    .click();
  await page.getByRole("button", { name: "Edit project", exact: true }).click();
  await expect(
    page
      .locator("pl-dialog")
      .getByRole("textbox", { name: "Project display name", exact: true }),
  ).toHaveValue("Scratchpad");
  await page.setViewportSize({ width: 390, height: 844 });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await page.getByRole("dialog").press("Escape");
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.getByRole("button", { name: "Memory", exact: true }).click();
  await page.getByRole("button", { name: "New record", exact: true }).click();
  await expect(page.locator('pl-dialog pl-option[value="qa"]')).toHaveCount(0);
  await expect(page.getByRole("dialog")).toBeVisible();
  await page.getByRole("combobox", { name: "Type", exact: true }).click();
  await page.getByRole("option", { name: "Decision", exact: true }).click();
  await page
    .getByRole("textbox", { name: "Title", exact: true })
    .fill("Start with SQLite");
  await page
    .getByRole("textbox", { name: "Decision", exact: true })
    .fill("Use SQLite for the first self-hosted installation.");
  await page
    .getByRole("textbox", { name: "Rationale", exact: false })
    .fill("Keep installation and backup simple.");
  await page.getByRole("button", { name: "Save record", exact: true }).click();
  await page
    .getByRole("region", { name: "Records" })
    .getByRole("button", { name: /Start with SQLite/ })
    .click();
  await expect(
    page.getByRole("heading", { name: "Start with SQLite", exact: true }),
  ).toBeVisible();
  await page.screenshot({
    path: "test-results/dashboard-desktop.png",
    fullPage: true,
  });
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(
    page.getByRole("heading", { name: "Start with SQLite", exact: true }),
  ).toBeVisible();
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await page.getByRole("button", { name: "More navigation options" }).click();
  await expect(
    page.getByRole("button", { name: "Sign out", exact: true }),
  ).toBeVisible();
  await page
    .getByRole("button", { name: "Done, hide additional navigation" })
    .click();
  await expect(
    page.getByRole("button", { name: "Sign out", exact: true }),
  ).toBeHidden();
  await page.screenshot({
    path: "test-results/dashboard-mobile.png",
    fullPage: true,
  });
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.getByText("Edit display title", { exact: true }).click();
  await page
    .getByRole("textbox", { name: "Display title", exact: true })
    .fill("SQLite keeps setup simple");
  await page
    .getByRole("textbox", { name: "Tags, separated by commas", exact: true })
    .fill("storage");
  await page.getByRole("button", { name: "Save title", exact: true }).click();
  await expect(
    page.getByRole("heading", {
      name: "SQLite keeps setup simple",
      exact: true,
    }),
  ).toBeVisible();
  await page
    .getByRole("button", { name: "Back to results", exact: true })
    .click();
  await page.getByText("More filters", { exact: true }).click();
  await page
    .getByRole("textbox", { name: "Tag", exact: true })
    .fill("nonexistent-tag");
  await page
    .getByRole("button", { name: "Apply filters", exact: true })
    .click();
  await expect(
    page.getByText("No matching records.", { exact: true }),
  ).toBeVisible();
  await page.getByRole("textbox", { name: "Tag", exact: true }).fill("storage");
  await page
    .getByRole("button", { name: "Apply filters", exact: true })
    .click();
  await expect(
    page
      .getByRole("region", { name: "Records" })
      .getByRole("button", { name: /SQLite keeps setup simple/ }),
  ).toBeVisible();
  await page.getByRole("textbox", { name: "Tag", exact: true }).fill("");
  await page
    .getByRole("button", { name: "Apply filters", exact: true })
    .click();
  await expect(
    page
      .getByRole("region", { name: "Records" })
      .getByRole("button", { name: /SQLite keeps setup simple/ }),
  ).toBeVisible();
  await page
    .getByRole("region", { name: "Records" })
    .getByRole("button", { name: /SQLite keeps setup simple/ })
    .click();
  await page.getByText("Add evidence", { exact: true }).click();
  await page
    .getByRole("textbox", { name: "Reference", exact: true })
    .fill("https://example.com/decision-evidence");
  await page
    .getByRole("textbox", { name: "Description", exact: true })
    .fill("Reviewed storage tradeoff");
  await page
    .getByRole("button", { name: "Save evidence", exact: true })
    .click();
  await expect(
    page.getByText("https://example.com/decision-evidence", { exact: true }),
  ).toBeVisible();
  await page.getByText(/Audit trail \(/).click();
  await expect(page.getByText(/Record.curated/)).toBeVisible();
  await page.getByRole("button", { name: "New record", exact: true }).click();
  await page.getByRole("combobox", { name: "Type", exact: true }).click();
  await page.getByRole("option", { name: "Decision", exact: true }).click();
  await page
    .getByRole("textbox", { name: "Title", exact: true })
    .fill("Keep SQLite after review");
  await page
    .getByRole("textbox", { name: "Decision", exact: true })
    .fill("The initial storage choice remains appropriate.");
  await page.getByRole("button", { name: "Save record", exact: true }).click();
  await page
    .getByRole("region", { name: "Records" })
    .getByRole("button", { name: /Keep SQLite after review/ })
    .click();
  await page.getByText("Link another record", { exact: true }).click();
  await page
    .getByRole("textbox", { name: "Find related record", exact: true })
    .fill("SQLite");
  await page.getByRole("button", { name: "Find records", exact: true }).click();
  await page
    .getByRole("combobox", { name: "Related record", exact: true })
    .click();
  await page
    .getByRole("option", { name: "Start with SQLite", exact: true })
    .click();
  await page
    .getByRole("combobox", { name: "Relationship type", exact: true })
    .click();
  await page.getByRole("option", { name: "Refines", exact: true }).click();
  await page
    .getByRole("textbox", { name: "Relationship note", exact: true })
    .fill("Review confirmed the original rationale.");
  await page
    .getByRole("button", { name: "Add relationship", exact: true })
    .click();
  await expect(
    page.getByText("Review confirmed the original rationale.", { exact: true }),
  ).toBeVisible();
  await page
    .getByRole("button", { name: "Open related record", exact: true })
    .click();
  await expect(
    page.getByRole("heading", {
      name: "SQLite keeps setup simple",
      exact: true,
    }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Settings", exact: true }).click();
  await page
    .getByRole("button", { name: "Import & export", exact: true })
    .click();
  await page
    .getByRole("combobox", { name: "Import into project", exact: true })
    .click();
  await page.getByRole("option", { name: "Scratchpad", exact: true }).click();
  await page
    .locator("pl-file-input")
    .filter({ hasText: "Import JSONL decision log" })
    .locator("input[type=file]")
    .setInputFiles({
      name: "synthetic-paused-project.jsonl",
      mimeType: "application/x-ndjson",
      buffer: readFileSync(
        resolve(root, "tests/fixtures/synthetic-paused-project.jsonl"),
      ),
    });
  await expect(
    page.getByRole("status").filter({ hasText: "Imported" }),
  ).toContainText("Imported 1");
  await page.getByRole("button", { name: "Projects", exact: true }).click();
  await page
    .getByRole("button", { name: "Show project context", exact: true })
    .click();
  await expect(
    page.getByRole("button", {
      name: "Paused for hardware validation",
      exact: true,
    }),
  ).toBeVisible();
  await page
    .getByRole("button", {
      name: "Paused for hardware validation",
      exact: true,
    })
    .click();
  await expect(
    page.getByRole("heading", {
      name: "Paused for hardware validation",
      exact: true,
    }),
  ).toBeVisible();
  await expect(
    page
      .locator("section")
      .filter({
        has: page.getByRole("heading", { name: "Reason", exact: true }),
      })
      .getByText("Awaiting a test device", { exact: true }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Projects", exact: true }).click();
  await page
    .getByRole("textbox", { name: "Project name", exact: true })
    .fill("UX second project");
  await page
    .getByRole("button", { name: "Create project", exact: true })
    .click();
  const second = page.locator("article").filter({
    has: page.getByRole("heading", {
      name: "UX second project",
      exact: true,
    }),
  });
  await second
    .getByRole("button", { name: "Open memory", exact: true })
    .click();
  await expect(
    page.locator("pl-select").filter({
      has: page.locator('[slot="label"]', { hasText: /^Project$/ }),
    }),
  ).not.toHaveJSProperty("value", " ");
  const projectScope = await page
    .locator("pl-select")
    .filter({ has: page.locator('[slot="label"]', { hasText: /^Project$/ }) })
    .evaluate((control) => (control as HTMLElement & { value: string }).value);
  await expect(page).toHaveURL(/projectId=/);
  await page.reload();
  await expect(
    page.locator("pl-select").filter({
      has: page.locator('[slot="label"]', { hasText: /^Project$/ }),
    }),
  ).toHaveJSProperty("value", projectScope);
  await page.getByRole("button", { name: "New record", exact: true }).click();
  await expect(
    page
      .locator("pl-dialog")
      .locator("pl-select")
      .filter({
        has: page.locator('[slot="label"]', { hasText: /^Project$/ }),
      }),
  ).toHaveJSProperty("value", projectScope);
  await expect
    .poll(() =>
      page.evaluate(() =>
        document.querySelector("pl-dialog")?.contains(document.activeElement),
      ),
    )
    .toBe(true);
  await page.keyboard.press("Shift+Tab");
  await expect
    .poll(() =>
      page.evaluate(() =>
        document.querySelector("pl-dialog")?.contains(document.activeElement),
      ),
    )
    .toBe(true);
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(
    page.getByRole("button", { name: "New record", exact: true }),
  ).toBeFocused();
  const longRecord = await page.evaluate(async (projectId) => {
    for (let index = 0; index < 31; index++) {
      const response = await fetch("/api/v1/records", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          projectId,
          record: {
            type: "finding",
            title: `UX fixture ${index}`,
            authority: "observed",
            payload: {
              finding:
                "## Readable heading\n\n- First point\n- Second point\n\n| Check | Result |\n| --- | --- |\n| Reading | Works |",
              limitations: ["One limitation", "Another limitation"],
            },
          },
        }),
      });
      if (!response.ok) throw new Error("Could not seed UX fixture");
    }
    return true;
  }, projectScope);
  expect(longRecord).toBe(true);
  await page.reload();
  await page.setViewportSize({ width: 390, height: 844 });
  await page
    .getByRole("region", { name: "Records" })
    .getByRole("button", { name: /UX fixture 30/ })
    .click();
  await expect(page).toHaveURL(/recordId=/);
  await expect(
    page.getByRole("heading", { name: "UX fixture 30", exact: true }),
  ).toBeInViewport();
  await expect(
    page.getByRole("heading", { name: "Readable heading", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("cell", { name: "Works", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("listitem").filter({ hasText: "One limitation" }),
  ).toBeVisible();
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  const recordUrl = page.url();
  await page.reload();
  await expect(
    page.getByRole("heading", { name: "UX fixture 30", exact: true }),
  ).toBeInViewport();
  await page
    .getByRole("button", { name: "Back to results", exact: true })
    .click();
  await expect(
    page.locator("pl-select").filter({
      has: page.locator('[slot="label"]', { hasText: /^Project$/ }),
    }),
  ).toHaveJSProperty("value", projectScope);
  await page.goBack();
  await expect(page).toHaveURL(recordUrl);
  await expect(
    page.getByRole("heading", { name: "UX fixture 30", exact: true }),
  ).toBeInViewport();
  await page.goForward();
  await page
    .getByRole("textbox", { name: "Search your memory", exact: true })
    .fill("zzzz-no-match");
  await page.getByRole("button", { name: "Search", exact: true }).click();
  await expect(
    page.getByText("No matching records.", { exact: true }),
  ).toBeVisible();
  await page
    .getByRole("button", { name: "Clear filters", exact: true })
    .click();
  await expect(
    page.locator("pl-select").filter({
      has: page.locator('[slot="label"]', { hasText: /^Project$/ }),
    }),
  ).toHaveJSProperty("value", " ");
  await expect(
    page.getByRole("textbox", { name: "Search your memory", exact: true }),
  ).toHaveValue("");
  await page.setViewportSize({ width: 1440, height: 1000 });

  const key = resolve(temporary, "identity");
  command("ssh-keygen", ["-q", "-t", "ed25519", "-N", "", "-f", key]);
  await page.getByRole("button", { name: "Settings", exact: true }).click();
  await page
    .getByRole("button", { name: "Access & keys", exact: true })
    .click();
  await page
    .getByRole("textbox", { name: "Public key", exact: true })
    .fill(readFileSync(`${key}.pub`, "utf8"));
  const challengeResponse = page.waitForResponse((r) =>
    r.url().endsWith("/auth/credentials/challenge"),
  );
  await page
    .getByRole("button", { name: "Create enrollment challenge", exact: true })
    .click();
  const challenge = await (await challengeResponse).json();
  const signature = execFileSync(
    "ssh-keygen",
    ["-Y", "sign", "-f", key, "-n", challenge.namespace],
    {
      input: sshProof(
        challenge,
        readFileSync(`${key}.pub`, "utf8"),
        origin,
        "ssh_enroll",
      ),
      encoding: "utf8",
    },
  );
  await page
    .getByRole("textbox", { name: "Armored SSH signature", exact: true })
    .fill(signature);
  await page
    .getByRole("button", { name: "Verify and enroll key", exact: true })
    .click();
  await expect(
    page.getByText("SSH key enrolled.", { exact: true }),
  ).toBeVisible();
  const projectDirectory = resolve(temporary, "repo");
  command("git", ["init", projectDirectory]);
  command(
    "git",
    [
      "remote",
      "add",
      "origin",
      "https://github.com/example/scratchpad-e2e.git",
    ],
    projectDirectory,
  );
  command(
    "git",
    [
      "-c",
      "user.name=Acceptance",
      "-c",
      "user.email=acceptance@example.com",
      "commit",
      "--allow-empty",
      "-m",
      "Disposable workflow baseline",
    ],
    projectDirectory,
  );
  const suppliedBinary = process.env.SCRATCHPAD_E2E_MCP_BINARY;
  const binary = suppliedBinary
    ? resolve(root, suppliedBinary)
    : resolve(temporary, "scratchpad-mcp");
  if (!suppliedBinary) {
    command(
      "go",
      ["build", "-o", binary, "./cmd/scratchpad-mcp"],
      resolve(root, "mcp"),
    );
  }
  const binaryVersion = command(binary, ["--version"]).trim();
  expect(binaryVersion).toMatch(/^scratchpad-mcp \S+$/);
  if (suppliedBinary) {
    console.log(
      `Validating supplied MCP executable: ${binary} (${binaryVersion})`,
    );
  }
  const args = [
    "run",
    "./integration",
    "-url",
    origin,
    "-public-key",
    `${key}.pub`,
    "-signing-key",
    key,
    "-workspace",
    projectDirectory,
    "-binary",
    binary,
    "-service-socket",
    "",
    "-state",
    resolve(temporary, "state.json"),
  ];
  const durableService = await startDurableMcpService({
    environment,
    origin,
    publicKey: `${key}.pub`,
    signingKey: key,
    workspace: projectDirectory,
    binary,
    statePath: resolve(temporary, "state.json"),
    temporary,
  });
  stopDurableMcpService = durableService.stop;
  args[args.indexOf("-service-socket") + 1] = durableService.socketPath;
  command("go", [...args, "-phase", "capture"], resolve(root, "mcp"));
  const restrictedProject = await page.evaluate(async () => {
    const resolved = await fetch("/api/v1/projects/resolve", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        context: {
          git: {
            remote: "https://github.com/example/scratchpad-e2e-restricted.git",
          },
        },
      }),
    });
    if (!resolved.ok) throw new Error("Could not resolve restricted fixture");
    const { project } = await resolved.json();
    const classified = await fetch(`/api/v1/projects/${project.id}`, {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        kind: "external",
        expectedVersion: project.version,
      }),
    });
    if (!classified.ok)
      throw new Error("Could not classify restricted fixture");
    const data = await classified.json();
    if (
      data.project.kind !== "external" ||
      data.project.settings.repoMirroring.enabled
    )
      throw new Error("Restricted fixture did not disable mirroring");
    return String(project.id);
  });
  command(
    "go",
    [...args, "-phase", "projects", "-restricted-project", restrictedProject],
    resolve(root, "mcp"),
  );
  await restartOrRestore();
  command("go", [...args, "-phase", "verify"], resolve(root, "mcp"));
  command(
    "go",
    [...args, "-phase", "verify-projects", "-mirror"],
    resolve(root, "mcp"),
  );
  await page.reload();
  await expect(
    page.getByRole("heading", { name: "Settings", exact: true }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Memory", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "Project memory", exact: true }),
  ).toBeVisible();
  // The restored copy must retain more than raw captures: browser sessions,
  // curated metadata, revisions, evidence, relationships, imports and settings.
  await page.getByRole("button", { name: "Memory", exact: true }).click();
  await page
    .getByRole("textbox", { name: "Search your memory", exact: true })
    .fill("SQLite");
  await page.getByRole("button", { name: "Search", exact: true }).click();
  await page
    .getByRole("region", { name: "Records" })
    .getByRole("button", { name: /SQLite keeps setup simple/ })
    .click();
  await expect(
    page.getByRole("heading", {
      name: "SQLite keeps setup simple",
      exact: true,
    }),
  ).toBeVisible();
  await expect(
    page.getByText("https://example.com/decision-evidence", { exact: true }),
  ).toBeVisible();
  await page.getByText(/Audit trail \(/).click();
  await expect(page.getByText(/Record.curated/)).toBeVisible();
  await page.getByRole("button", { name: "Projects", exact: true }).click();
  const restoredProject = page.locator("article").filter({
    has: page.getByRole("heading", { name: "Scratchpad", exact: true }),
  });
  await restoredProject.getByText("Project settings", { exact: true }).click();
  await expect(
    restoredProject.getByRole("checkbox", {
      name: "Allow repository mirroring",
      exact: true,
    }),
  ).toBeChecked();
  await expect(
    restoredProject.getByRole("checkbox", {
      name: "Include in cross-project analysis",
      exact: true,
    }),
  ).not.toBeChecked();
  await expect(
    restoredProject
      .getByRole("group", { name: "Record types to mirror", exact: true })
      .getByRole("checkbox", { name: "Finding", exact: true }),
  ).toBeChecked();
  await restoredProject
    .locator("pl-dialog")
    .getByRole("button", { name: "Close", exact: true })
    .click();
  await restoredProject
    .getByRole("button", { name: "Show project context", exact: true })
    .click();
  await expect(
    restoredProject.getByRole("button", {
      name: "Paused for hardware validation",
      exact: true,
    }),
  ).toBeVisible();
  await restoredProject
    .getByRole("button", {
      name: "Paused for hardware validation",
      exact: true,
    })
    .click();
  await expect(
    page
      .locator("section")
      .filter({
        has: page.getByRole("heading", { name: "Reason", exact: true }),
      })
      .getByText("Awaiting a test device", { exact: true }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Sign out", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "Welcome back.", exact: true }),
  ).toBeVisible();
  await page
    .getByRole("button", { name: "Sign in with passkey", exact: true })
    .click();
  await expect(
    page.getByRole("button", { name: "Sign out", exact: true }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Memory", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "Project memory", exact: true }),
  ).toBeVisible();
  // A synthetic provider exercises authenticated production MCP routing; real Qwen quality is tested separately.
  const provider = createServer(async (req, res) => {
    const chunks: Buffer[] = [];
    for await (const chunk of req) chunks.push(Buffer.from(chunk));
    const body = JSON.parse(Buffer.concat(chunks).toString());
    res.setHeader("Content-Type", "application/json");
    if (req.url?.endsWith("/embeddings")) {
      res.end(
        JSON.stringify({
          data: (body.input as string[]).map((_, index) => ({
            index,
            embedding: [1, 0.5, 0.25],
          })),
        }),
      );
      return;
    }
    const input = JSON.parse(body.messages.at(-1).content);
    const requestedKinds =
      body.response_format?.json_schema?.schema?.properties?.artifacts?.items
        ?.properties?.kind?.enum;
    const isExport =
      requestedKinds?.length === 1 && requestedKinds[0] === "export";
    const output = {
      artifacts: [
        {
          kind: isExport ? "export" : "summary",
          title: "Synthetic MCP derived output",
          content: {
            text: "Synthetic cited output",
            ...(isExport
              ? { markdown: "# Synthetic handoff\n\nPrivate fixture document." }
              : {}),
          },
          sourceRecordIds: input.records.map(
            (record: { id: string }) => record.id,
          ),
        },
      ],
    };
    res.end(
      JSON.stringify({
        choices: [{ message: { content: JSON.stringify(output) } }],
      }),
    );
  });
  await new Promise<void>((done) => provider.listen(0, "0.0.0.0", done));
  try {
    const address = provider.address();
    if (!address || typeof address === "string")
      throw new Error("Fixture provider did not listen");
    const providerUrl = `http://${dockerMode ? "host.docker.internal" : "127.0.0.1"}:${address.port}/v1`;
    const state = JSON.parse(
      readFileSync(resolve(temporary, "state.json"), "utf8"),
    );
    const localProjectId = state.captures[0].projectId as string;
    const otherProjectId = await page.evaluate(
      async ({ baseUrl, localId }) => {
        const api = async (path: string, method = "GET", body?: unknown) => {
          const response = await fetch(`/api/v1${path}`, {
            method,
            headers: { "Content-Type": "application/json" },
            body: body === undefined ? undefined : JSON.stringify(body),
          });
          const data = await response.json();
          if (!response.ok) throw new Error(JSON.stringify(data));
          return data;
        };
        await api("/ai/settings", "PATCH", {
          enabled: true,
          baseUrl,
          model: "synthetic-chat",
          embeddingModel: "synthetic-embedding",
          embeddingDimensions: 3,
          scheduleMinutes: 0,
          expectedVersion: 0,
        });
        const { project: local } = await api(`/projects/${localId}`);
        await api(`/projects/${localId}/settings`, "PATCH", {
          settings: {
            ...local.settings,
            aiProcessing: true,
            crossProjectAnalysis: true,
          },
          expectedVersion: local.version,
        });
        const { project: other } = await api(
          "/projects/resolve-explicit",
          "POST",
          { name: "Synthetic permitted MCP project" },
        );
        await api(`/projects/${other.id}/settings`, "PATCH", {
          settings: {
            ...other.settings,
            aiProcessing: true,
            crossProjectAnalysis: true,
          },
          expectedVersion: other.version,
        });
        await api("/records", "POST", {
          projectId: other.id,
          record: {
            type: "finding",
            title: "Private durable memory fixture",
            authority: "observed",
            confidence: "high",
            payload: {
              finding:
                "Synthetic cross-project source for MCP consent validation",
            },
          },
        });
        return other.id as string;
      },
      { baseUrl: providerUrl, localId: localProjectId },
    );
    await new Promise<void>((done, reject) => {
      const child = spawn(
        "go",
        [
          "run",
          "./ai-integration",
          "-url",
          origin,
          "-public-key",
          `${key}.pub`,
          "-signing-key",
          key,
          "-workspace",
          projectDirectory,
          "-binary",
          binary,
          "-other-project",
          otherProjectId,
          "-denied-project",
          restrictedProject,
        ],
        {
          cwd: resolve(root, "mcp"),
          env: {
            ...environment,
            SCRATCHPAD_SERVICE_SOCKET: durableService.socketPath,
          },
          stdio: ["ignore", "pipe", "pipe"],
        },
      );
      let output = "";
      child.stdout.on("data", (data) => {
        output += data;
      });
      child.stderr.on("data", (data) => {
        output += data;
      });
      const timeout = setTimeout(() => {
        child.kill("SIGKILL");
        reject(new Error(`AI MCP integration timed out: ${output}`));
      }, 120000);
      child.on("error", (error) => {
        clearTimeout(timeout);
        reject(error);
      });
      child.on("exit", (code) => {
        clearTimeout(timeout);
        if (code === 0) done();
        else reject(new Error(`AI MCP integration exited ${code}: ${output}`));
      });
    });
  } finally {
    await new Promise<void>((done, reject) =>
      provider.close((error) => (error ? reject(error) : done())),
    );
  }
});
