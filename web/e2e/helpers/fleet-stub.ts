import type { Page, Route } from "@playwright/test";

// All e2e users share one organization, so a test asserting an empty fleet stubs it itself.
export async function stubEmptyFleet(page: Page): Promise<void> {
  const answer = (body: string) => (route: Route) =>
    route.fulfill({ status: 200, contentType: "application/json", body });
  const noDevices = answer(JSON.stringify({ items: [], total: 0, scope_total: 0 }));

  await page.route("**/api/v1/sites", answer("[]"));
  await page.route("**/api/v1/devices", noDevices);
  await page.route("**/api/v1/devices?**", noDevices);
}
