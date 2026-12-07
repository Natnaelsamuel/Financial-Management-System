import { spawnSync } from "node:child_process";
import { resolve } from "node:path";

export default function startStack() {
  const root = resolve(__dirname, "../..");
  const project = `financial-management-web-e2e-${process.pid}`;
  const compose = [
    "compose",
    "-p",
    project,
    "--project-directory",
    root,
    "-f",
    "deploy/docker-compose.yml",
  ];
  const env = {
    ...process.env,
    COMPOSE_IGNORE_ORPHANS: "true",
    POSTGRES_DB: "financial_management_e2e",
    POSTGRES_PASSWORD: "e2e-postgres",
    FIN_OWNER_PASSWORD: "e2e-owner",
    FIN_APP_PASSWORD: "e2e-app",
    POSTGRES_PORT: "15433",
    API_PORT: "18180",
    MAILPIT_SMTP_PORT: "11125",
    MAILPIT_WEB_PORT: "18125",
    WEB_PUBLIC_URL: "http://127.0.0.1:3100",
    SELF_SIGNUP_ENABLED: "true",
    COMPANY_APPROVAL_REQUIRED: "true",
  };
  const run = (args: string[]) =>
    spawnSync("docker", [...compose, ...args], {
      cwd: root,
      env,
      stdio: "inherit",
      timeout: 240_000,
    });
  const stop = () => {
    const result = run(["down", "--volumes", "--rmi", "local"]);
    if (result.error || result.status !== 0)
      throw result.error ?? new Error("Could not stop the browser test stack");
  };
  const started = run([
    "up",
    "--build",
    "--wait",
    "--wait-timeout",
    "120",
    "api",
    "mailpit",
  ]);
  if (started.error || started.status !== 0) {
    stop();
    throw started.error ?? new Error("Could not start the browser test stack");
  }
  return stop;
}
