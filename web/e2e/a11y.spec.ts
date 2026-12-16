import { test, expect } from '@playwright/test';
import { disableTours } from './helpers';

test.beforeEach(async ({ page }) => { await disableTours(page); });
import AxeBuilder from '@axe-core/playwright';

const routes = [
  '/', '/welcome', '/login', '/signup', '/setup', '/public', '/display', '/mat',
  '/official', '/brackets', '/tables', '/pools', '/control', '/data', '/audit',
  '/settings', '/license', '/guides', '/details', '/simulate', '/ceremony', '/builder', '/ui', '/view',
  '/operations', '/overlay', '/event', '/notifications', '/admin', '/club', '/permissions',
  '/docs', '/docs/guide', '/docs/faq', '/docs/development', '/docs/ci', '/docs/hosting', '/docs/api', '/docs/api-guide',
];

for (const route of routes) {
  test(`accessibility scan: ${route}`, async ({ page }) => {
    await page.goto(route);
    // Most routes populate in onMount; scan the populated state, not the
    // skeleton that happens to be on screen first. networkidle never settles
    // while the SSE stream is open, so wait a bounded moment instead.
    await page.waitForLoadState('load').catch(() => {});
    await page.waitForTimeout(800);
    const results = await new AxeBuilder({ page })
      .withTags(['wcag2a', 'wcag2aa'])
      .analyze();
    const serious = results.violations.filter(
      (violation) => violation.impact === 'serious' || violation.impact === 'critical',
    );
    expect(
      serious.map((violation) => `${violation.id}: ${violation.nodes.map((n) => {
        const data = n.any?.[0]?.data as { fgColor?: string; bgColor?: string; contrastRatio?: number } | undefined;
        const detail = data?.fgColor ? ` [${data.fgColor} on ${data.bgColor} = ${data.contrastRatio}]` : '';
        return `${n.target.join(' ')}${detail}`;
      }).join('; ')}`),
      `serious a11y violations on ${route}`,
    ).toEqual([]);
  });
}
