// E2E for Issue #683: playwright-core connectOverCDP -> pages -> goto -> title/evaluate.
// Usage: node playwright_e2e.js <baseURL with /cdp/<token> prefix> <fixtureURL>
const { chromium } = require('playwright-core');

(async () => {
  const endpoint = process.argv[2];
  const fixtureURL = process.argv[3];
  if (!endpoint || !fixtureURL) {
    console.error('usage: node playwright_e2e.js <baseURL with /cdp/<token> prefix> <fixtureURL>');
    process.exit(2);
  }

  try {
    const browser = await chromium.connectOverCDP(endpoint);
    const context = browser.contexts()[0];
    const page = context.pages()[0] ?? (await context.newPage());

    await page.goto(fixtureURL, { waitUntil: 'load', timeout: 20000 });

    const title = await page.title();
    const heading = await page.evaluate(() => document.querySelector('#h').textContent);
    const bodyText = await page.evaluate(() => document.body.innerText);

    console.log('title=' + title);
    console.log('heading=' + heading);
    console.log('bodyText-has-fixture=' + bodyText.includes('fixture-text-652'));

    if (title !== 'Asagao Fixture 652' || heading !== 'Hello CDP' || !bodyText.includes('fixture-text-652')) {
      console.log('PLAYWRIGHT E2E FAIL');
      process.exit(1);
    }

    await browser.close();
    console.log('PLAYWRIGHT E2E PASS');
    process.exit(0);
  } catch (e) {
    console.log('PLAYWRIGHT E2E FAIL: ' + (e && e.message ? e.message : e));
    process.exit(1);
  }
})();
